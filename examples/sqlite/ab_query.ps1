$ws = "C:\Users\Administrator\Documents\deepseek-harness\default-workspace\chronos"
$chpp = "$ws\chpp.exe"
$bench = "$env:TEMP\bench_multi.exe"
$src = "$ws\examples\sqlite\todo_sqlite.chpp"
# 必须显式按 UTF-8 读：Get-Content -Raw 会按系统 ANSI(GBK) 解，中文全变乱码
$base = [IO.File]::ReadAllText($src, [Text.Encoding]::UTF8)

$variantA = $base -replace 'sqlite\.queryJson\(db, "SELECT id, title, done FROM todos ORDER BY id"\)', 'sqlite.query(db, "SELECT id, title, done FROM todos ORDER BY id")'

if ($variantA -eq $base) { Write-Output "replace failed: A == B"; exit 1 }

# 变体文件必须放在 examples/sqlite 目录下，否则 import "sqlite" 解析不到
$fileA = "$ws\examples\sqlite\_ab_query.chpp"
$fileB = "$ws\examples\sqlite\_ab_queryjson.chpp"
[IO.File]::WriteAllText($fileA, $variantA, (New-Object Text.UTF8Encoding $false))
[IO.File]::WriteAllText($fileB, $base, (New-Object Text.UTF8Encoding $false))
Write-Output "A(query)=$($variantA.Length)  B(queryJson)=$($base.Length)"

$resA = New-Object System.Collections.ArrayList
$resB = New-Object System.Collections.ArrayList

for ($i = 0; $i -lt 5; $i++) {
    foreach ($pair in @(@('A', $fileA, $resA), @('B', $fileB, $resB))) {
        $tag = $pair[0]; $f = $pair[1]; $acc = $pair[2]
        $wd = "$env:TEMP\ab_wd"
        if (Test-Path $wd) { Remove-Item $wd -Recurse -Force -EA SilentlyContinue }
        New-Item -ItemType Directory -Path $wd -Force | Out-Null
        $env:PORT = "18096"
        $p = Start-Process -FilePath $chpp -ArgumentList "run","`"$f`"" -PassThru -NoNewWindow `
             -WorkingDirectory $wd -RedirectStandardOutput "$wd\o.log" -RedirectStandardError "$wd\e.log" -EA SilentlyContinue
        Start-Sleep -Seconds 4
        if ($p.HasExited) {
            Write-Output "  $tag start failed"
            continue
        }
        for ($k = 0; $k -lt 100; $k++) {
            try { Invoke-RestMethod -Uri "http://127.0.0.1:18096/api/todos" -Method Post -Body "{`"title`":`"t$k`"}" -ContentType 'application/json' -TimeoutSec 3 | Out-Null } catch {}
        }
        $out = & $bench 16 3000 18096 2>&1
        $q = ($out | Select-String -Pattern '^QPS: (.+)').Matches.Groups[1].Value
        if ($q) { [void]$acc.Add([double]$q) }
        Stop-Process -Id $p.Id -Force -EA SilentlyContinue
        Start-Sleep -Milliseconds 800
    }
    Write-Output ("  round {0}: A={1}  B={2}" -f ($i+1), ($resA -join ','), ($resB -join ','))
}

$sA = $resA | Sort-Object
$sB = $resB | Sort-Object
$mA = 0; $mB = 0
if ($sA.Count -gt 0) { $mA = $sA[[int][Math]::Floor($sA.Count / 2)] }
if ($sB.Count -gt 0) { $mB = $sB[[int][Math]::Floor($sB.Count / 2)] }

Write-Output ''
Write-Output "A query     median: $mA   all: $($resA -join ', ')"
Write-Output "B queryJson median: $mB   all: $($resB -join ', ')"
if ($mA -gt 0) { Write-Output "speedup: $([Math]::Round($mB / $mA, 2))x" }
