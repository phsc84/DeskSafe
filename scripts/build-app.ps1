# What build-common.ps1, build-dev.ps1 and build-release.ps1 need to know
# about DeskSafe. Those three are the same in all three programs.

$AppName = 'DeskSafe'
$ExeName = 'DeskSafe.exe'
$ResourceDir = 'cmd\desksafe'
$ZipFiles = @() # beside the program and its licences

# -H=windowsgui: a window application; no console window opens.
function Invoke-AppBuild([string]$Version, [string]$Dir) {
    Invoke-GoBuild './cmd/desksafe' "$Dir\$ExeName" "-H=windowsgui -X main.version=$Version"
}

# The embedded Ghostscript is AGPL-3.0, libde265 LGPL-3.0, mpg123 LGPL-2.1:
# their texts go with the exe (SPEC-thirdparty TP-7).
function Copy-AppLicenses([string]$Dir) {
    Copy-Item third_party\ghostscript\LICENSE "$Dir\Ghostscript-AGPL-3.0.txt"
    Copy-Item third_party\libde265\COPYING.LESSER "$Dir\libde265-LGPL-3.0.txt"
    Copy-Item third_party\libflac\COPYING "$Dir\libFLAC-BSD-3-Clause.txt"
    Copy-Item third_party\mpg123\COPYING "$Dir\mpg123-LGPL-2.1.txt"
    Copy-Item third_party\glyphlist\LICENSE "$Dir\AdobeGlyphList-BSD-3-Clause.txt"
}
