# Build the Windows WebView2 host for Chronospp.
# Usage: powershell -NoProfile -ExecutionPolicy Bypass -File nativeui\windows\build.ps1
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $MyInvocation.MyCommand.Path
$csc = "C:\Windows\Microsoft.NET\Framework64\v4.0.30319\csc.exe"
if (-not (Test-Path -LiteralPath $csc)) {
    throw "csc.exe not found at $csc"
}
$core = Join-Path $root "lib\Microsoft.Web.WebView2.Core.dll"
$winforms = Join-Path $root "lib\Microsoft.Web.WebView2.WinForms.dll"
$loader = Join-Path $root "lib\WebView2Loader.dll"
foreach ($file in @($core, $winforms, $loader)) {
    if (-not (Test-Path -LiteralPath $file)) {
        throw "missing WebView2 file: $file"
    }
}
$outDir = Join-Path $root "bin"
New-Item -ItemType Directory -Force -Path $outDir | Out-Null
$outExe = Join-Path $outDir "chronos-webview.exe"
$source = Join-Path $root "ChronosWebView.cs"
& $csc -nologo -target:winexe -out:$outExe `
    -r:System.dll -r:System.Core.dll -r:System.Drawing.dll -r:System.Windows.Forms.dll `
    -r:$core -r:$winforms $source
if ($LASTEXITCODE -ne 0) {
    throw "csc failed with exit code $LASTEXITCODE"
}
Copy-Item -LiteralPath $core -Destination $outDir -Force
Copy-Item -LiteralPath $winforms -Destination $outDir -Force
Copy-Item -LiteralPath $loader -Destination $outDir -Force
Write-Host "built $outExe"
