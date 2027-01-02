# Checks a built DeskSafe.exe (SPEC-gui section 9): it shows its window, answers, ends when the window is closed,
# and leaves no temp folder; two at once don't disturb each other; closed while it is minimized, it opens at its
# old place. It runs with settings and temp folder of its own.
param([string]$Exe = "sandbox\DeskSafe.exe")

$ErrorActionPreference = "Stop"
Add-Type @"
using System; using System.Runtime.InteropServices;
public class Win {
  public struct Rect { public int Left, Top, Right, Bottom; }
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern IntPtr SendMessageTimeoutW(IntPtr h, uint m, IntPtr w, IntPtr l, uint f, uint t, out IntPtr r);
  [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int cmd);
  [DllImport("user32.dll")] public static extern bool IsIconic(IntPtr h);
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out Rect r);
}
"@
$own = Join-Path ([IO.Path]::GetTempPath()) "desksafe-check-$PID"
New-Item -ItemType Directory -Force "$own\local", "$own\temp" | Out-Null
$before = $env:LOCALAPPDATA, $env:TEMP, $env:TMP
$started = @()

function Start-DeskSafe {
    $watch = [Diagnostics.Stopwatch]::StartNew()
    $p = Start-Process (Resolve-Path $Exe) -PassThru
    $script:started += $p
    while ($p.MainWindowHandle -eq 0) {
        if ($p.HasExited) { throw "DeskSafe ended by itself with exit code $($p.ExitCode)" }
        if ($watch.Elapsed.TotalSeconds -gt 30) { throw "no window after 30 s" }
        Start-Sleep -Milliseconds 10
        $p.Refresh()
    }
    if ($p.MainWindowTitle -notlike "*DeskSafe*") { throw "the window is called '$($p.MainWindowTitle)'" }
    Test-Answer $p
    Write-Host "shown and answering after $($watch.ElapsedMilliseconds) ms"
    $p
}

function Test-Answer($p) {
    $r = [IntPtr]::Zero
    if ([Win]::SendMessageTimeoutW($p.MainWindowHandle, 0, [IntPtr]::Zero, [IntPtr]::Zero, 2, 10000, [ref]$r) -eq [IntPtr]::Zero) { throw "the window doesn't answer" }
}

function Get-Place($p) {
    $r = New-Object Win+Rect
    if (-not [Win]::GetWindowRect($p.MainWindowHandle, [ref]$r)) { throw "the window has no place" }
    "$($r.Left),$($r.Top),$($r.Right),$($r.Bottom)"
}

function Stop-DeskSafe($p) {
    # The handle is kept: a minimized window isn't the main window for .NET any more.
    $r = [IntPtr]::Zero
    [Win]::SendMessageTimeoutW($p.MainWindowHandle, 0x10, [IntPtr]::Zero, [IntPtr]::Zero, 2, 10000, [ref]$r) | Out-Null
    if (-not $p.WaitForExit(15000)) { throw "still running 15 s after its window was closed" }
    if ($p.ExitCode -ne 0) { throw "exit code $($p.ExitCode)" }
}

function Get-TempFolders { @(Get-ChildItem "$own\temp" -Filter "desksafe-*") }

try {
    $env:LOCALAPPDATA = "$own\local"; $env:TEMP = "$own\temp"; $env:TMP = "$own\temp"
    $first = Start-DeskSafe
    $second = Start-DeskSafe
    if ((Get-TempFolders).Count -ne 2) { throw "two of DeskSafe have $((Get-TempFolders).Count) temp folders" }
    Stop-DeskSafe $second
    if ((Get-TempFolders).Count -ne 1) { throw "the second took the temp folder of the first with it, or left its own" }
    Test-Answer $first
    "two at once: fine"

    $place = Get-Place $first
    [Win]::ShowWindow($first.MainWindowHandle, 6) | Out-Null
    Start-Sleep -Milliseconds 500
    if (-not [Win]::IsIconic($first.MainWindowHandle)) { throw "the window can't be minimized" }
    Stop-DeskSafe $first
    if (-not (Test-Path "$own\local\DeskSafe\settings.json")) { throw "the place of the window wasn't saved" }
    $again = Start-DeskSafe
    if ((Get-Place $again) -ne $place) { throw "closed while minimized at $place, it opens at $(Get-Place $again)" }
    Stop-DeskSafe $again
    "closed while minimized: opens at its old place"

    $left = Get-TempFolders
    if ($left.Count) { throw "left behind: $($left.Name)" }
    "closed cleanly"
}
finally {
    $env:LOCALAPPDATA, $env:TEMP, $env:TMP = $before
    foreach ($p in $started) { if (-not $p.HasExited) { $p.Kill(); $p.WaitForExit() } }
    Remove-Item -Recurse -Force $own -ErrorAction SilentlyContinue
}
