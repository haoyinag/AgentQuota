$ErrorActionPreference = "Stop"

$goBin = "go"
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    $portable = "$env:LOCALAPPDATA\Programs\Go\bin\go.exe"
    if (Test-Path $portable) {
        $goBin = $portable
    } else {
        throw "Go toolchain not found in PATH or $portable"
    }
}

New-Item -ItemType Directory -Force -Path "dist" | Out-Null
& $goBin test ./...
& $goBin build -ldflags "-H=windowsgui -s -w" -o "dist\agent-quota-tray.exe" ".\cmd\agent-quota-tray"
Write-Host "Built dist\agent-quota-tray.exe successfully."
