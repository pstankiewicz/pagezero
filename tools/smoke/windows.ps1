# Windows smoke test of PageZero (see windows.md). Run it in a normal desktop
# session (not a service, not over a locked screen):
#
#   powershell -ExecutionPolicy Bypass -File tools\smoke\windows.ps1 -Exe C:\path\pagezero.exe
#
# It starts the real window with an isolated profile on a synthetic project,
# presses keys with SendKeys, closes the window like the title bar does
# (CloseMainWindow) and reads the state from -smoke-report. It does NOT
# cover file drops: that needs a person (windows.md, step 4).
param(
    [Parameter(Mandatory = $true)][string]$Exe,
    [string]$Out = (Join-Path $env:TEMP "pzsmoke-out")
)
$ErrorActionPreference = "Stop"
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
Add-Type -AssemblyName Microsoft.VisualBasic
$failed = 0
function Check($name, $ok, $evidence) {
    $tag = if ($ok) { "PASS" } else { "FAIL"; $script:failed++ }
    Write-Host "$tag  $name  [$evidence]"
}
function Report() {
    if (Test-Path $rep) { try { return Get-Content $rep -Raw | ConvertFrom-Json } catch { return $null } }
    return $null
}
function WaitFor($sec, [scriptblock]$pred) {
    $end = (Get-Date).AddSeconds($sec)
    while ((Get-Date) -lt $end) { $r = Report; if ($r -and (& $pred $r)) { return $r }; Start-Sleep -Milliseconds 200 }
    return (Report)
}
function Shot($name) {
    # Only the window of the app.
    $p = $script:proc; $p.Refresh()
    Add-Type -TypeDefinition 'using System;using System.Runtime.InteropServices;public class W{[DllImport("user32.dll")]public static extern bool GetWindowRect(IntPtr h,out R r);public struct R{public int L,T,Rt,B;}}' -ErrorAction SilentlyContinue
    $r = New-Object W+R
    [void][W]::GetWindowRect($p.MainWindowHandle, [ref]$r)
    $w = $r.Rt - $r.L; $h = $r.B - $r.T
    if ($w -le 0 -or $h -le 0) { return }
    $bmp = New-Object System.Drawing.Bitmap $w, $h
    $g = [System.Drawing.Graphics]::FromImage($bmp)
    $g.CopyFromScreen($r.L, $r.T, 0, 0, $bmp.Size)
    $bmp.Save((Join-Path $Out "$name.png")); $g.Dispose(); $bmp.Dispose()
}

New-Item -ItemType Directory -Force $Out | Out-Null
$work = Join-Path $env:TEMP ("pzsmoke-" + [guid]::NewGuid().ToString("N").Substring(0, 8))
$proj = Join-Path $work "smoke"
New-Item -ItemType Directory -Force (Join-Path $proj "src") | Out-Null
Set-Content (Join-Path $proj "pagezero.toml") "name = `"smoke`"`nmachine = `"c64`"`n`n[[targets]]`nname = `"main`"`nlanguage = `"asm`"`nassembler = `"zpasm`"`nsources = [`"src/main.asm`"]`n"
Set-Content (Join-Path $proj "src\main.asm") "* = `$0801`n  !byte `$0b,`$08,`$0a,`$00,`$9e,`$32,`$30,`$36,`$31,`$00,`$00,`$00`n  rts`n"
$rep = Join-Path $work "report.json"
$sessFile = Join-Path $work "appdata\pagezero\session.json"

# An isolated profile: the settings and the session go under $work.
$env:APPDATA = Join-Path $work "appdata"
New-Item -ItemType Directory -Force $env:APPDATA | Out-Null

$script:proc = Start-Process -FilePath $Exe -ArgumentList @("-smoke-report", "`"$rep`"", "`"$proj`"") -PassThru
$r = WaitFor 20 { param($r) $r.project -eq "smoke" -and $r.tabs.Count -gt 0 }
Check "start: window shown with the project open" ($r -and $r.project -eq "smoke") ("title=" + $r.title)
$script:proc.Refresh()
Check "start: the process has a main window" ($script:proc.MainWindowHandle -ne 0) ("handle=" + $script:proc.MainWindowHandle)
Shot "win-01-start"

[void][Microsoft.VisualBasic.Interaction]::AppActivate($script:proc.Id) 2>$null
Start-Sleep -Milliseconds 500
[System.Windows.Forms.SendKeys]::SendWait("^+b")
$prg = Join-Path $proj "build\main.prg"
$end = (Get-Date).AddSeconds(20)
while (-not (Test-Path $prg) -and (Get-Date) -lt $end) { Start-Sleep -Milliseconds 200 }
Check "build: Ctrl+Shift+B assembles the project" (Test-Path $prg) ("status=" + (Report).status)
Shot "win-02-built"

[System.Windows.Forms.SendKeys]::SendWait("xyz")
$r = WaitFor 5 { param($r) $r.unsaved.Count -gt 0 }
Check "edit: typing marks the file unsaved" ($r.unsaved.Count -gt 0) ("unsaved=" + ($r.unsaved -join ","))

[void]$script:proc.CloseMainWindow()
$r = WaitFor 5 { param($r) $r.modal }
Check "close: unsaved changes show the question and the app stays" ($r.modal -and -not $script:proc.HasExited) ("modal=" + $r.modal + " buttons=" + ($r.buttons -join ","))
Shot "win-03-close-question"

[System.Windows.Forms.SendKeys]::SendWait("{ESC}")
$r = WaitFor 5 { param($r) -not $r.modal }
Start-Sleep -Seconds 1
Check "close: Escape keeps the window" ((-not $r.modal) -and -not $script:proc.HasExited) ("modal=" + $r.modal)

[void]$script:proc.CloseMainWindow()
$r = WaitFor 5 { param($r) $r.modal }
[System.Windows.Forms.SendKeys]::SendWait("{RIGHT}")
Start-Sleep -Milliseconds 400
$r = Report
Check "close: Right selects Don't Save" ($r.buttons[$r.selected] -like "Don*") ("selected=" + $r.selected + " buttons=" + ($r.buttons -join ","))
[System.Windows.Forms.SendKeys]::SendWait("{ENTER}")
[void]$script:proc.WaitForExit(10000)
Check "close: Don't Save exits with code 0" ($script:proc.HasExited -and $script:proc.ExitCode -eq 0) ("exit=" + $script:proc.ExitCode)
Check "close: session file written" (Test-Path $sessFile) $sessFile

if ($failed -gt 0) { Write-Host "$failed check(s) failed"; exit 1 }
Write-Host "all checks passed; screenshots in $Out"
