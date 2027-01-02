# Gets veraPDF, the checker for PDF/A of the PDF Association, and a Java for it into sandbox\tools, and prints the
# path of the program. Nothing is installed on the PC; delete the folder to be rid of it. Both versions are fixed,
# and a download with another checksum is refused.
param([string]$Dir = (Join-Path (Split-Path -Parent $PSScriptRoot) 'sandbox\tools'))

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue' # else the download is many times slower
$version = '1.30.4'
$verapdf = @{ Url = "https://software.verapdf.org/releases/1.30/verapdf-greenfield-$version-installer.zip"
    Sha256 = '04415ef3f149526a3048b9889723e81320ddf013bd891bcc7f0f297f3eadcc23' }
$java = @{ Url = 'https://github.com/adoptium/temurin21-binaries/releases/download/jdk-21.0.13.1%2B2/OpenJDK21U-jre_x64_windows_hotspot_21.0.13.1_2.zip'
    Sha256 = 'e15ee1e54a5a3b38027a09cedfa87bc3348d7dd3ce50866dd3d9671d7fffc6c1' }

$target = Join-Path $Dir "verapdf-$version"
$program = Join-Path $target 'verapdf.cmd'
if (Test-Path $program) { return $program }

function Expand-Download($what, $to) {
    $zip = "$to.zip"
    Invoke-WebRequest -UseBasicParsing $what.Url -OutFile $zip
    $sum = (Get-FileHash -Algorithm SHA256 $zip).Hash
    if ($sum -ne $what.Sha256) { Remove-Item $zip; throw "$($what.Url) has the checksum $sum, not $($what.Sha256)" }
    Expand-Archive $zip $to -Force
    Remove-Item $zip
}

# Made beside its place, so that a download that was interrupted isn't taken for a whole one.
$work = "$target.part"
if (Test-Path $work) { Remove-Item -Recurse -Force $work }
New-Item -ItemType Directory -Force $work | Out-Null
Expand-Download $java "$work\java"
Expand-Download $verapdf "$work\installer"
$jre = (Get-ChildItem "$work\java" -Directory | Select-Object -First 1).FullName
$installer = (Get-ChildItem "$work\installer" -Recurse -Filter '*.jar' | Select-Object -First 1).FullName
$answers = "$work\answers.xml"
@"
<?xml version="1.0" encoding="UTF-8" standalone="no"?>
<AutomatedInstallation langpack="eng">
  <com.izforge.izpack.panels.htmlhello.HTMLHelloPanel id="welcome"/>
  <com.izforge.izpack.panels.target.TargetPanel id="install_dir"><installpath>$work\program</installpath></com.izforge.izpack.panels.target.TargetPanel>
  <com.izforge.izpack.panels.packs.PacksPanel id="sdk_pack_select">
    <pack index="0" name="veraPDF GUI" selected="true"/>
    <pack index="1" name="veraPDF Batch files" selected="true"/>
  </com.izforge.izpack.panels.packs.PacksPanel>
  <com.izforge.izpack.panels.install.InstallPanel id="install"/>
  <com.izforge.izpack.panels.finish.FinishPanel id="finish"/>
</AutomatedInstallation>
"@ | Set-Content -Encoding ascii $answers
$log = & "$jre\bin\java.exe" '-Djava.awt.headless=true' -jar $installer $answers
if ($LASTEXITCODE) { throw "the installer of veraPDF failed:`n$($log -join "`n")" }
$jar = @(Get-ChildItem "$work\program\bin" -Filter "cli-*.jar")
if ($jar.Count -ne 1) { throw "veraPDF has $($jar.Count) programs in $work\program\bin" }
# Paths relative to the file itself: the folder gets its name last.
@"
@"%~dp0java\$(Split-Path -Leaf $jre)\bin\java.exe" -Dfile.encoding=UTF-8 -Dapp.home="%~dp0program" -cp "%~dp0program\bin\$($jar[0].Name)" org.verapdf.apps.GreenfieldCliWrapper %*
"@ | Set-Content -Encoding ascii "$work\verapdf.cmd"
Remove-Item -Recurse -Force "$work\installer", $answers
# A virus scanner may still look at the new files: Windows refuses to rename their folder then.
for ($try = 1; ; $try++) {
    try { Rename-Item $work $target -ErrorAction Stop; break }
    catch { if ($try -ge 30) { throw }; Start-Sleep -Seconds 2 }
}
$program
