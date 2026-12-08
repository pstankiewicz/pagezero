# Windows smoke test

Status: written, NOT run. There was no Windows machine, and wine cannot run
here (an arm64 host cannot run the x86-64 Windows binary, and no arm64 Windows
build is made). Run this on a Windows 10/11 machine and report the results.

Get the binary from `tools/release` (the Windows build) or unpack the release
zip. Use a normal desktop session.

## Scripted part

```
powershell -ExecutionPolicy Bypass -File tools\smoke\windows.ps1 -Exe C:\path\pagezero.exe
```

It prints PASS or FAIL per check and saves window screenshots to
`%TEMP%\pzsmoke-out`. It uses an isolated `%APPDATA%`, so your settings and
session are not touched. It checks: start with a project, Ctrl+Shift+B build,
typing marks the file unsaved, closing the window (like the title bar's X)
shows "Unsaved changes" and the app stays, Escape keeps it, Right then Enter
(Don't Save) exits with code 0 and writes `session.json`. SendKeys needs the
PageZero window to stay in front while the script runs; do not touch the
keyboard.

## By hand (about five minutes)

1. Start `pagezero.exe` with a project folder. The window shows, the title
   names the file and project.
2. Open a file, type a character, click the X of the title bar. A question
   "Unsaved changes" appears and the window stays. Escape closes the question.
   Click X again, choose Don't Save: the window closes.
3. Press Alt+F4 with unsaved changes: the same question.
4. Drop files from Explorer on the window (WM_DROPFILES):
   - a `.asm` file: it opens in a tab;
   - a folder: it opens as the project (asks first when files are unsaved);
   - a `.sid` file: the status bar says it was added, and `pagezero.toml`
     of the project has a `[[music]]` entry.
   Dropping when Explorer runs as administrator and PageZero does not is
   refused by Windows (UIPI); that is expected.
5. `Build > Build and Run` with VICE installed (`x64sc.exe` in the settings
   `vice.c64`): VICE starts, Shift+F5 stops it.
6. With `-smoke-report C:\temp\r.json` on the command line, `r.json` follows
   the state of the window (tabs, project, open question); useful to confirm
   steps 2 and 4.
