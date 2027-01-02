# Gives every PDF of a folder to Archive, Compress, Edit pages and Merge and compares the results with the original,
# as other programs see them: Windows' PDF reader, pdftotext and veraPDF (docs/GUIDE-test.md section 1).
# It only reads the files of the folder. What it makes goes to a temporary folder, which it deletes, and nothing
# leaves this PC. The report names the files that need a look.
#
#   .\scripts\check-files.ps1 C:\Users\me\Documents\Scans
#   .\scripts\check-files.ps1                              the made-up files that CI takes
param([string]$Folder, [switch]$WithoutVeraPDF)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$report = Join-Path $root 'sandbox\file-check.txt'
$go = @('test', '-count=1', '-timeout=12h', './internal/filecheck')
if ($Folder) { $go += @('-v', '-run=^TestFiles$', '-args', "-files=$((Resolve-Path -LiteralPath $Folder).ProviderPath)", "-report=$report") }
else { $go += @('-v', '-run=^TestSamples$') }

Push-Location $root
$before = $env:VERAPDF
try {
    New-Item -ItemType Directory -Force 'sandbox' | Out-Null
    if ($Folder -and (Test-Path $report)) { Remove-Item $report }
    if (-not $WithoutVeraPDF) { $env:VERAPDF = & "$PSScriptRoot\get-verapdf.ps1" | Select-Object -Last 1 }
    go @go
    $failed = $LASTEXITCODE
    if ($Folder -and (Test-Path $report)) {
        ''
        Get-Content -Encoding utf8 $report -TotalCount 40
        "The whole report: $report"
    }
}
finally {
    $env:VERAPDF = $before
    Pop-Location
}
exit $failed
