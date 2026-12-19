$ws = "C:\Users\Administrator\Documents\deepseek-harness\default-workspace\chronos"
$gh = "$env:USERPROFILE\.local\bin\gh.exe"
$repo = "polear234/chronospp"
$utf8 = New-Object Text.UTF8Encoding $false
Push-Location $ws

$base = (& $gh api "repos/$repo/commits/master" 2>&1) | ConvertFrom-Json
$baseSha = $base.sha
Write-Output "remote master: $baseSha"

$status = & git status --porcelain 2>&1
$paths = @()
foreach ($line in $status) {
    if ($line -match '^(..)\s+(.+)$') {
        $paths += $Matches[2].Trim()
    }
}
Write-Output "changed files: $($paths.Count)"

$treeItems = @()
$i = 0
foreach ($path in $paths) {
    $full = Join-Path $ws $path
    if (-not (Test-Path $full)) { Write-Output "MISSING: $path"; Pop-Location; exit 1 }
    $i = $i + 1
    $bytes = [IO.File]::ReadAllBytes($full)
    $b64 = [Convert]::ToBase64String($bytes)
    $body = @{ content = $b64; encoding = "base64" } | ConvertTo-Json -Compress
    $tmp = "$env:TEMP\blob_aot_$i.json"
    [IO.File]::WriteAllText($tmp, $body, $utf8)
    $sha = (& $gh api "repos/$repo/git/blobs" --method POST --input $tmp --jq '.sha' 2>&1) -join ''
    Remove-Item $tmp -Force -EA SilentlyContinue
    if ($sha -notmatch '^[0-9a-f]{40}$') { Write-Output "blob FAILED $path"; Pop-Location; exit 1 }
    $treeItems += [PSCustomObject]@{ path = $path; mode = "100644"; type = "blob"; sha = $sha }
    Write-Output "  $path -> $($sha.Substring(0,7))"
}

$treePayload = @{ base_tree = $base.commit.tree.sha; tree = $treeItems } | ConvertTo-Json -Depth 6 -Compress
[IO.File]::WriteAllText("$env:TEMP\tree_aot.json", $treePayload, $utf8)
$newTree = (& $gh api "repos/$repo/git/trees" --method POST --input "$env:TEMP\tree_aot.json" --jq '.sha' 2>&1) -join ''
Write-Output "new tree: $newTree"
if ($newTree -notmatch '^[0-9a-f]{40}$') { Pop-Location; exit 1 }

$msgRaw = [IO.File]::ReadAllText((Join-Path $ws ".commitmsg_aot.txt"), [Text.Encoding]::UTF8)
$msg = $msgRaw.TrimEnd("`r","`n")
$cp = @{ message = $msg; tree = $newTree; parents = @($baseSha) } | ConvertTo-Json -Depth 4 -Compress
[IO.File]::WriteAllText("$env:TEMP\commit_aot.json", $cp, $utf8)
$commit = (& $gh api "repos/$repo/git/commits" --method POST --input "$env:TEMP\commit_aot.json" --jq '.sha' 2>&1) -join ''
Write-Output "new commit: $commit"
if ($commit -notmatch '^[0-9a-f]{40}$') { Pop-Location; exit 1 }

[IO.File]::WriteAllText("$env:TEMP\ref_aot.json", ('{"sha":"' + $commit + '","force":false}'), $utf8)
$upd = (& $gh api "repos/$repo/git/refs/heads/master" --method PATCH --input "$env:TEMP\ref_aot.json" --jq '.object.sha' 2>&1) -join ''
Write-Output "master now: $upd"
Pop-Location
