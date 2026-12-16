# Audit 13, area B: tools and views new in 1.5 (f27-int)

Status: complete for the scope of the task; the list of what was not checked is at the end.

Method: re-check of the nine audit-12 items by reading code on f27-int (0ff5a874) and looking at the shots of `TestViews15Shots` (PZ_SHOTS, a temp dir outside the repo; EN/PL, light/dark, 600 and 1280; I looked at xray, flow, vars, routines, packcmp, assetdiff, recordanim and newproject-trackmo in several combinations) plus a temporary Tools window shot (tscrunch, d64copy, spindle, dali; not committed). Temporary tests (idle wakes, error texts, Polish plural scan of the routine cycles) were run and removed. Downloads: the TSCrunch 1.3.2 Windows zip and the Spindle 3.1 zip were fetched from the official URLs in the table; size and SHA-256 match the table; the homepages (OpenCBM, bitfire, ZX0, Spindle) answer 200. No code changed.

## Key findings (read first)

Totals: BUG 0, PROBLEM 8, PROPOSAL 8.

1. All nine audit-12 items are fixed in the sense of the audit (see the re-check); two have a leftover that is a new item (A13-P1, A13-P6).
2. A13-P1: cmdState and the menu check marks still read settings.toml on the UI thread for the machine video commands and Live Preview.
3. A13-P2 and A13-P3 are wrong or unsafe user-facing behaviour: wrong Polish plural of "cykl" for 9 of 32 cycle counts, and the Cancel of Record Animation throws the recording away without asking.
4. Idle cost is fine: Flow, X-ray and the Variables Map visible and unchanged ask for no frame in 1.5 s (0 wakes). The Flow layout is bounded by its limit; see A13-S7 for the one quadratic corner.

## Re-check of audit 12

- A12-P1 TestWriteCancel flaky: FIXED. opencbm_test.go:177-205 prints a ready file after the trap and the test cancels when it sees it.
- A12-P2 settings read on the UI thread: PARTLY FIXED. The hardware commands read a cache (ui/hardware.go:25-95, background `hwRefresh`, `hwInvalidate` after a setting change; TestHardwareCmdStateDoesNoFileIO and TestHardwareSDFolderClickDoesNoFileIO). Grep of `userSettings()`/`settings.Load` in internal/ui: no 1.5 click path (Routines, Flow, X-ray, packers, asset diff, Record Animation, New Project) reads it on the UI thread (vars.go:131 and packcmp.go:88 read it in the goroutine). Remaining: A13-P1 (not 1.5 commands, but inside cmdState and the menu check marks).
- A12-P3 Flow side texts cut with an ellipsis: FIXED. In v15-light-en-flow-1280 and dark-pl-flow-600 the hint and the IRQ chain sentence wrap over several lines.
- A12-P4 X-ray and Flow contrast: FIXED. theme/pairs.go:79-88 adds the owner, mark ink and Flow edge pairs; `go test ./internal/theme` is green; the shots show a dot, bar or cross per owner in the cell and the selected cell has a visible ring (xray-1280, line 100).
- A12-P5 Polish "bajtów": FIXED. routineswin.go:150 and :312 use `bytesText` (bytes_one, bytes_few, bytes_many).
- A12-S1 "1 bytes": FIXED. en.toml:4746 uses `bytesText` ("1 byte").
- A12-S2 no legend in the Variables Map: FIXED, but the legend swatch is wrong (A13-P6).
- A12-S3 cancelled disk write: FIXED. `hw_interrupted_disk1541` (EN and PL, en.toml:4992 area) says the disk may be half written, and the toast offers "Write Disk", which asks first (hardware.go, case ide.HWInterrupted).
- A12-S4 X-ray at 600 dp and Flow fit: FIXED. At 600 dp the selected cycle leads the side strip (xray-600 shots); Flow is fitted at open and when the size changes (flow_panel.go:445-455) and all five nodes fit at 600 dp; edge labels sit in the gap. One label is still shortened (A13-S3).
- Follow-up, hardware error texts name a next step (EN and PL): FIXED for all 15 error kinds (en.toml:5004-5018, pl.toml:5004-5018, hardware.go:346-380), but two of them read badly with a tool text (A13-P5).
- Follow-up, "Choose Folder…" action: FIXED. hardware.go:410-414 offers it for `sdcopy.ErrNotDir` and `ErrBadFolder` only; the test clicks it and sees the folder dialog.
- Follow-up, X-ray/Flow patterns and Flow wrapping: FIXED, see A12-P3 and A12-P4.

## New items

### A13-P1 PROBLEM (S) cmdState and the menu check marks still read settings.toml on the UI thread
machine_cmds.go:73 (`machineChoice`, case mkVideo: `s.userSettings().Emulator.NTSC()`) is reached from `cmdState` (menu.go:145 -> `machineCmdState`), from `itemChecked` (menu.go:995 -> `machineCmdChecked`, and menu.go:1024 `CmdLivePreview`) and from the selector popup (machine_sel.go:40). Each drawn PAL, NTSC or Live Preview row reads and TOML-decodes the file once per frame while a menu, the palette or the machine selector is open. ux-principles 3.2 and 7.2. Fix: keep the video standard and the live preview flag in a cache like `autoApplyOn` (debugtoggles.go:63) or like `hwUI`, refreshed after the writers (`setVideo`, `toggleLivePreview`) and by `languageRecheck`'s settings signature. Add a cmdState-does-no-file-IO test for these commands, like TestHardwareCmdStateDoesNoFileIO.

### A13-P2 PROBLEM (S) Wrong Polish plural in "cykli" for the cycle counts of the Game Routines
pl.toml:4808 `routines_cycles = "{{.N}} cykli: {{.What}}"` used at routineswin.go:301. A scan of all cycle rows of the library (32 distinct counts) shows 9 that need "cykle" (2-4 not after a teen): 22, 23, 32, 33, 34, 132, 133, 134, 692. The shot dark-pl-routines-600 shows "14 cykli", correct; "33 cykli" appears in the joystick routine. ux-principles 2.2. Fix: `routines_cycles_one/_few/_many` with `plCount`, as `bytesText` does (animcapture.go:261), and a test that runs every cycle count of the library through it.

### A13-P3 PROBLEM (S) Cancel of a running Record Animation throws the recording away without asking
progress.go:82 gives the capture task `cancel: a.discard` (animcapture.go:63); the Cancel in the status bar or the toast cancels the context at once and `animDone` says "The recording was cancelled and thrown away." (en.toml:4624). Up to 30 s of a recording that cannot be repeated exactly is lost with one click, and "Stop Recording" (which keeps it) is a different command with a different outcome and no hint in the Cancel. ux-principles 4.1. Fix: make the task's Cancel ask "Throw the recording away?" with buttons "Throw away", "Stop and save" (calls `endEarly`) and "Keep recording"; or make the progress Cancel stop and save, and leave discarding to nothing. Size S.

### A13-P4 PROBLEM (S) The option rows of the Record Animation question do not wrap
modal.go:382-399 (`layoutModalOpts`) places every choice button on one line with no width check. In v15-dark-pl-recordanim-600 the Length row shows "20 se" cut at the window edge and the "30 sek." button is not visible at all; in English at 600 dp it only just fits. ux-principles 5.3 (button rows wrap). Fix: wrap the choices to a second line when `x+cw` passes the modal's right edge and add the row height. Same helper is used by every `showModalOpts` question.

### A13-P5 PROBLEM (S) Two hardware error texts run the tool's text into the next sentence
en.toml:5015-5016 and pl.toml:5015-5016: `hw_err_nodrive = "... on the adapter. {{.Text}} Check the cable ..."` and `hw_err_copyfailed`. `Text` is the tool's last line without a final stop (hardware.go:369-376, `capText`). Result seen with a temporary test: "no drive answered on the adapter. no drive found Check the cable and that the drive is on, then try again", and with an empty text "the copy did not finish.  Check the disk ..." (two spaces). ux-principles 2.6 says the tool's text is quoted. Fix: quote it ("the tool said: “{{.Text}}”.") and drop the sentence when the text is empty (two keys, or one key per case); test both locales with and without text. The current test TestHardwareErrorsNameTheNextStep (hardware_test.go:238) cannot fail on this: its condition accepts any text with one ". ".

### A13-P6 PROBLEM (S) The Variables Map legend swatch "your variables" shows a colour the grid does not use
vars_panel.go:108 uses `varsGroupColour(0)` (Blue). The grid colours a variable by `GroupIndex` of its group, and a project whose variables are all in group "game" shows them green (v15-light-en-vars-1280: green cells, blue swatch). The legend says something false at the one place it should help. Fix: draw the swatch of the groups in use (small swatches for each group with its name, which also replaces the per-row colour guess), or use a neutral "group colour" swatch with the group names. Size S.

### A13-P7 PROBLEM (S) Side texts of the X-ray panel and its caption are still cut with an ellipsis
v15-light-en-xray-1280: the selected-cycle row "VIC first half: idle; second half: none (the proces…" ends in an ellipsis and the part in brackets is lost; v15-dark-pl-xray-600: the caption "Model, nie VICE. Program z main.asm na układzie PAL 6569, jeden wiersz na linię rastra, jedna kolumna…" is cut (`xray_note`, xray_panel.go:669). The rows come from `xrayDescribe` (xray_panel.go:917-919) and are drawn on one line. ux-principles 5.3 (text wraps; ellipsis only for long monospaced rows). Fix: wrap the rows of the side strip as Flow's strip now does (flow_panel.go side rows with `flowRowMaxLines`) and wrap the caption up to two lines.

### A13-P8 PROBLEM (S) The Tools window cuts the "where to get it" text of the new tools
xtools.go:413-418 puts the long `xt_where_*` text on one line. In zz-tools-spindle-pl the line reads "Spindle (lft, licencja MIT) łączy trackmo w dysk z loaderem IRQ. PageZero instaluje wydanie dla Windows (program spin)…." and in zz-tools-d64copy-en "OpenCBM (GPL-2.0-only) drives a real 1541 ... Install it with Homebrew or apt,…"; for Spindle, TSCrunch, dali and ZX0 the part that says what to do on macOS and Linux (build from source, locate the program) is exactly what is cut. ux-principles 2.5 and 5.3. Fix: wrap that line (up to 4 lines) in the details block; the block has room below it in the shots.

### A13-S1 PROPOSAL (S) New Project: the Trackmo description says "needs Spindle" twice
template_trackmo_desc (en.toml:1035, pl.toml:1035) ends "Needs Spindle (spin) from the Tools window", and newproject.go:637 adds `newproj_needs` ("Building requires Spindle (spin)."). Shot light-pl-newproject-trackmo-600 shows both sentences. Fix: drop the sentence from the description. Also the Polish "Dwie malutkie części" reads odd; "Dwie małe części" is plain.

### A13-S2 PROPOSAL (S) "Copy to the card failed: The card folder is not there."
`hw_err_notdir` (en.toml:5012, pl.toml:5012) starts with a capital, all other `hw_err_*` start in lower case because they follow "...failed: ". Fix: lower-case it.

### A13-S3 PROPOSAL (S) Flow edge label "IRQ…" is shortened
flow_panel.go:518-519: the label of the second IRQ edge reads "IRQ…" in v15-light-en-flow-1280 and 600 although the gap between the nodes is about 90 dp at the default zoom; the label is the only place that says the edge is the IRQ vector. Fix: allow the label to extend over the edge's whole length or put it above the line with a background.

### A13-S4 PROPOSAL (S) Node text in a fitted Flow graph is about 6.5 sp
flow_panel.go:582 `flowNodeSp * zoom`: the fit of a five-routine graph gives zoom about 0.6 because the side strip takes half the width (v15-light-en-flow-1280), so name, file and byte counts are tiny while half of the canvas is empty. Fix: fit with a floor (zoom 0.85) and let the graph scroll, or give the canvas more width than the side strip at 1280.

### A13-S5 PROPOSAL (S) Packers comparison: Polish numbers use a dot and the "differs" note is cut at 600 dp
packcmp rows (v15-dark-pl-packcmp-600): "80.0 %", "klatki: 2.0" in Polish, and the row "tscrunch: ... (pamięć różni się od o…" loses the reason for the warning. Fix: Polish decimal comma, and wrap the row or put the note on its own line.

### A13-S6 PROPOSAL (S) No idle-wake test for Flow, X-ray and the Variables Map
I measured 0 wakes and no due frame in 1.5 s for each (temporary test with the pattern of TestNoWakeWhileIdle, wake counter set on `s.wake`); nothing in the tree keeps that true. Fix: add that test for the three views (about 30 lines).

### A13-S7 PROPOSAL (S) Flow layout does O(layers x nodes) work per sweep
internal/flow/layout.go:150-160: `setRows()` loops over all columns after every sorted column, so a sweep costs layers x nodes, 8 sweeps. With the cap of 400 routines at open this is small, but "Show more" (`flowMore`, flow_panel.go:236-243, on the UI thread) raises the limit up to MaxRoutines = 4000: a chain of 4000 routines is about 8 x 4000 x 4000 = 128 million steps on the UI thread. Not measured on a real graph. Fix: update the rows of one column only after sorting it (`setRows` for that column), which is linear per sweep.

### A13-S8 PROPOSAL (S) Manual 11.z: a bracket is missing and the sentence runs on
docs/manual.md:5073-5075: "(1 to 30 seconds, the box remembers your last choice and starts at 3 s, the frames per second (50, 25 or 10 ..." has an unclosed bracket and the line is far over the wrap width of the file. Fix: close the bracket after "3 s". The manual text for Cancel ("Cancel throws the recording away") matches the code, which is why A13-P3 is a design problem and not a doc one.

## Checked, no issue

- Idle: Flow, X-ray and Variables Map visible and unchanged: 0 wakes, no due frame in 1.5 s.
- Linear time: the Flow cycle search is an iterative DFS (no recursion), the layering is a single pass in topological order; MaxInsns, MaxRoutines and MaxEdges cap the analysis (flow.go:22-27). The X-ray model (internal/vicii/xray.go) loops once over the lines and cycles of a frame (fixed size).
- Tools table: TSCrunch 1.3.2 Windows zip: the official URL resolves, 14453 bytes and SHA-256 04b74719...187b match, the zip holds tscrunch.exe. Spindle 3.1: the official URL resolves, 977096 bytes and SHA-256 4abbf757...431b match, the zip holds spindle-3.1/prebuilt-binaries/windows/spin.exe (the table's Binary path). The homepages of OpenCBM, bitfire, ZX0 and Spindle answer 200. dali, ZX0 locate only; d64copy and cbmctrl are Homebrew and apt recipes; no personal data in any entry.
- Record Animation, Game Routines, Compare Packers, asset diff, New Project and Settings > Real hardware render at 600 and 1280 in both themes and both languages with no raw keys, apart from the items above. The asset diff panes in the synthetic shot are nearly empty (the sprite data has few pixels), so the comparison drawing itself was not judged.
- Routines hint shows "Ctrl+F" on macOS on purpose (exDDMod, exwin.go:42-50).
- Windows paths (reading, and `GOOS=windows go vet` plus `go test -c` of internal/sdcopy and internal/teensyrom compile): sdcopy accepts drive paths (`E:\`, `e:\games`, `E:/games/c64`) and UNC shares, refuses `\\.\`, `\\?\`, a bare `E:`, relative paths, `..`, streams (`:`), trailing dot or space and wildcards (sdcopy_test.go:44-55); SafeName splits on both separators, reduces the name to `[A-Za-z0-9_-]`, and prefixes CON, PRN, AUX, NUL, COM1-9 and LPT1-9 with an underscore (sdcopy.go:55-100). teensyrom `ValidPortName` accepts COM1 to COM256 and `\\.\COMn`, rejects COM0, COM257, spaces and `/dev/` on Windows; `Open` adds the `\\.\` prefix so COM10 and above work (serial_windows.go:19-25); tests list COM3, com12, `\\.\COM10`, COM256 (client_test.go:362-367).
- Manual sections 7.8c (Game Routines), 11.z (Record Animation), 12.2, 12.3, 17.1 exist; 7.8c and 11.z agree with the code (keys, buttons, files, Cancel behaviour).

## Not checked

- The Windows tests were not run (compile and vet only; this is a macOS host); the Windows serial code was not run against a real COM port.
- The drawing of the visual asset diff (the synthetic sprites are nearly empty), keyboard-only use and focus order of the new dialogs, screen reader names, 4K and 200 % scale, Polish plural of other counters in the 1.5 locales beyond `routines_cycles` and bytes, the manual sections 12.2, 12.3, 17.1 and 8.14 line by line against the code, the Tools window rows for every OS (only the macOS list was shot), `brew`/`apt` recipe names (only that the Homebrew formula `opencbm` exists), real TeensyROM, card, drive and spin (none available), the X-ray and Flow with a project of thousands of routines (A13-S7 is by reading only).
