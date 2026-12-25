# Builds a stripped Windows binary into .\dist
#   DeskSafe.exe  the app (its own window, no console)
# -NoChecks leaves out vet and the tests, which CI runs in jobs of their own.
param([string]$Version = (git describe --tags --always --dirty 2>$null), [switch]$NoChecks)
if (-not $Version) { $Version = "dev" }

$ErrorActionPreference = "Stop"
New-Item -ItemType Directory -Force -Path dist | Out-Null

if (-not $NoChecks) {
    go vet ./...
    if ($LASTEXITCODE) { exit $LASTEXITCODE }
    go test ./...
    if ($LASTEXITCODE) { exit $LASTEXITCODE }
}

$ld = "-s -w -X main.version=$Version"
go build -trimpath -ldflags "$ld -H windowsgui" -o dist\DeskSafe.exe .\cmd\desksafe
if ($LASTEXITCODE) { exit $LASTEXITCODE }

# Licence texts go with the exe (GPL-3.0, and AGPL-3.0/LGPL-3.0 for the
# embedded Ghostscript, libde265 and mpg123; THIRD_PARTY_LICENSES lists them).
New-Item -ItemType Directory -Force -Path dist\licenses | Out-Null
Copy-Item LICENSE, THIRD_PARTY_LICENSES dist\licenses\
Copy-Item third_party\ghostscript\LICENSE dist\licenses\Ghostscript-AGPL-3.0.txt
Copy-Item third_party\libde265\COPYING.LESSER dist\licenses\libde265-LGPL-3.0.txt
Copy-Item third_party\libflac\COPYING dist\licenses\libFLAC-BSD-3-Clause.txt
Copy-Item third_party\mpg123\COPYING dist\licenses\mpg123-LGPL-2.1.txt
Copy-Item third_party\glyphlist\LICENSE dist\licenses\AdobeGlyphList-BSD-3-Clause.txt
# The texts of the Go modules, as built
go run ./cmd/licences dist\licenses\Go-modules.txt
if ($LASTEXITCODE) { exit $LASTEXITCODE }

Get-ChildItem dist\*.exe | Select-Object Name, @{n="MB";e={[math]::Round($_.Length/1MB,1)}}
