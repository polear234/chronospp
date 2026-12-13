$ws = "C:\Users\Administrator\Documents\deepseek-harness\default-workspace\chronos"
$go = "$env:USERPROFILE\.local\go-sdk\bin\go.exe"
$chpp = "$ws\chpp.exe"
$srvScript = "$ws\examples\sqlite\todo_sqlite.chpp"

# 编压测工具
Push-Location $ws
& $go build -o "$env:TEMP\bench_multi.exe" "$ws\examples\sqlite\bench_multi.go" 2>&1 | Select-Object -First 5
Pop-Location
if (-not (Test-Path "$env:TEMP\bench_multi.exe")) { Write-Output "bench tool build failed"; exit 1 }

$results = @()

foreach ($procs in @(1, 2, 4)) {
    $ports = @()
    $jobs = @()
    $dirs = @()

    for ($i = 0; $i -lt $procs; $i++) {
        $port = 18081 + $i
        $ports += $port
        # 每个进程独立工作目录，DB 用相对路径 todo.db 自然隔离
        $wd = "$env:TEMP\bench_$procs`_$i"
        if (Test-Path $wd) { Remove-Item $wd -Recurse -Force -EA SilentlyContinue }
        New-Item -ItemType Directory -Path $wd -Force | Out-Null
        $dirs += $wd

        # 种子：100 行（在各自目录里跑，服务启动时也会建表）
        $env:PORT = "$port"
        $p = Start-Process -FilePath $chpp -ArgumentList "run","`"$srvScript`"" -PassThru -NoNewWindow `
             -WorkingDirectory $wd `
             -RedirectStandardOutput "$wd\out.log" -RedirectStandardError "$wd\err.log" -EA SilentlyContinue
        $jobs += $p
    }

    Start-Sleep -Seconds 6

    $alive = ($jobs | Where-Object { -not $_.HasExited }).Count
    if ($alive -lt $procs) {
        Write-Output "[$procs procs] only $alive alive"
        Get-Content "$($dirs[0])\err.log" -EA SilentlyContinue | Select-Object -First 5
        $jobs | ForEach-Object { Stop-Process -Id $_.Id -Force -EA SilentlyContinue }
        continue
    }

    # 灌 100 行，制造真实结果集
    foreach ($port in $ports) {
        for ($k = 0; $k -lt 100; $k++) {
            try {
                $body = "{`"title`":`"task $k`"}"
                Invoke-RestMethod -Uri "http://127.0.0.1:$port/api/todos" -Method Post -Body $body `
                    -ContentType 'application/json' -TimeoutSec 3 | Out-Null
            } catch {}
        }
    }

    $argList = @("20", "4000") + ($ports | ForEach-Object { "$_" })
    $out = & "$env:TEMP\bench_multi.exe" @argList 2>&1
    $qps = ($out | Select-String -Pattern '^QPS: (.+)').Matches.Groups[1].Value
    $p50 = ($out | Select-String -Pattern 'P50: ([\d.]+)').Matches.Groups[1].Value
    $p99 = ($out | Select-String -Pattern 'P99: ([\d.]+)').Matches.Groups[1].Value
    $results += [PSCustomObject]@{ Procs = $procs; QPS = [double]$qps; P50 = [double]$p50; P99 = [double]$p99 }

    $jobs | ForEach-Object { Stop-Process -Id $_.Id -Force -EA SilentlyContinue }
    Start-Sleep -Seconds 2
}

Write-Output ''
Write-Output '=== multicore scaling (4 physical cores) ==='
if ($results.Count -eq 0) {
    Write-Output '  no successful runs'
} else {
    $results | Format-Table -AutoSize
    $base = $results[0].QPS
    $results | ForEach-Object {
        "  $($_.Procs) procs: $($_.QPS) QPS   vs 1 proc: $([Math]::Round($_.QPS / $base, 2))x"
    }
}
