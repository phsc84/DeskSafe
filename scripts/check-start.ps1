# Checks a built DeskSafe.exe (SPEC-gui section 9): it shows its window, answers, ends when the window is
# closed, and leaves no temp folder. It runs with settings and temp folder of its own.
param([string]$Exe = "sandbox\DeskSafe.exe")

$ErrorActionPreference = "Stop"
Add-Type @"
using System; using System.Runtime.InteropServices;
public class Win {
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern IntPtr SendMessageTimeoutW(IntPtr h, uint m, IntPtr w, IntPtr l, uint f, uint t, out IntPtr r);
}
"@
$own = Join-Path ([IO.Path]::GetTempPath()) "desksafe-check-$PID"
New-Item -ItemType Directory -Force "$own\local", "$own\temp" | Out-Null
$before = $env:LOCALAPPDATA, $env:TEMP, $env:TMP
$p = $null
try {
    $env:LOCALAPPDATA = "$own\local"; $env:TEMP = "$own\temp"; $env:TMP = "$own\temp"
    $watch = [Diagnostics.Stopwatch]::StartNew()
    $p = Start-Process (Resolve-Path $Exe) -PassThru
    while ($p.MainWindowHandle -eq 0) {
        if ($p.HasExited) { throw "DeskSafe ended by itself with exit code $($p.ExitCode)" }
        if ($watch.Elapsed.TotalSeconds -gt 30) { throw "no window after 30 s" }
        Start-Sleep -Milliseconds 10
        $p.Refresh()
    }
    if ($p.MainWindowTitle -notlike "*DeskSafe*") { throw "the window is called '$($p.MainWindowTitle)'" }
    $r = [IntPtr]::Zero
    if ([Win]::SendMessageTimeoutW($p.MainWindowHandle, 0, [IntPtr]::Zero, [IntPtr]::Zero, 2, 10000, [ref]$r) -eq [IntPtr]::Zero) { throw "the window doesn't answer" }
    "shown and answering after $($watch.ElapsedMilliseconds) ms"
    if (-not $p.CloseMainWindow()) { throw "the window can't be closed" }
    if (-not $p.WaitForExit(15000)) { throw "still running 15 s after its window was closed" }
    if ($p.ExitCode -ne 0) { throw "exit code $($p.ExitCode)" }
    $left = @(Get-ChildItem "$own\temp" -Filter "desksafe-*")
    if ($left.Count) { throw "left behind: $($left.Name)" }
    if (-not (Test-Path "$own\local\DeskSafe\settings.json")) { throw "the place of the window wasn't saved" }
    "closed cleanly"
}
finally {
    $env:LOCALAPPDATA, $env:TEMP, $env:TMP = $before
    if ($p -and -not $p.HasExited) { $p.Kill(); $p.WaitForExit() }
    Remove-Item -Recurse -Force $own -ErrorAction SilentlyContinue
}
