# Builds a stripped Windows binary into .\dist
#   DeskSafe.exe  the app (local web interface, no console window)
param([string]$Version = (git describe --tags --always --dirty 2>$null))
if (-not $Version) { $Version = "dev" }

$ErrorActionPreference = "Stop"
New-Item -ItemType Directory -Force -Path dist | Out-Null

go vet ./...
if ($LASTEXITCODE) { exit $LASTEXITCODE }
go test ./...
if ($LASTEXITCODE) { exit $LASTEXITCODE }

$ld = "-s -w -X main.version=$Version"
go build -trimpath -ldflags "$ld -H windowsgui" -o dist\DeskSafe.exe .\cmd\desksafe
if ($LASTEXITCODE) { exit $LASTEXITCODE }

Get-ChildItem dist\*.exe | Select-Object Name, @{n="MB";e={[math]::Round($_.Length/1MB,1)}}
