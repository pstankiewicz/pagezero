# Audit 56: the built-in C64 emulator

Scope: `internal/c64emu`, `internal/emu`, `internal/vicii/render.go`, `internal/ui/emu_panel.go`,
`internal/ide/commands_emu.go`, the ROM settings, the run target wiring, `docs/emulator.md`
and manual 5.1. Branch f100-audit56 from f28-int (6470644c). Read-only: no product code
changed; the probe tests (`zz_probe56_*_test.go`) were removed before the commit. Real ROMs
came from the local VICE (`x64sc`) at runtime only.

Probed and fine: fuzzed D64/D71/D81 images (9000 mutated or truncated images, 7864 mounted:
`$`, LOAD, SAVE, replace, ImageBytes, no panic, 2 s); random KERNAL images plus random RAM
plus random PRG, RESTORE, keys, Autostart in all modes (400 machines, no panic or hang);
`LoadPRG` edge sizes (0, 1, 2, 3 bytes, wrap at $FFFF, 65536 and 65537 byte bodies); LOAD
`$` does not alter the mounted image bytes; the real KERNAL boots, RESTORE with RUN/STOP
gives READY, Reset mid-run boots again; `OPEN1,8,15,"I"`, `SAVE"X",9` and `LOAD"X",9` give
`?DEVICE NOT PRESENT ERROR` and return to READY. `go test -race ./internal/emu` passes
alone; the session soak test (goroutines, heap over 40 sessions) is in place and passes.

## Totals

- BUG: 5
- PROBLEM: 11
- PROPOSAL: 6
- Data loss found: yes (E56-B2 overwrites a file outside the folder; E56-B5 loses SAVEs to a mounted disk image)
- Release blocker: E56-B1, E56-B2 and E56-B5 (the manual promises behaviour they break); E56-B3 and E56-B4 should go in the same fix round

## BUGs

### E56-B1 (BUG, high) - F1 and F3 to F8 never reach the C64; F5 starts a Debug session

- Where: `internal/ui/shell.go:412` (`handleKeys`: only `withoutEmuLeaveKey` drops F12 from the
  window's filters); bindings in `internal/ide/keymap.go:157-175, 209-221, 507-525` (F1 help,
  F3 find next, F4 gfx edit, F5 debug, F6 pause, F7 step frame, F8 next problem, F9, F10, F11).
- Evidence (probe `zz_probe56_f_test.go` with `ringHarness`, the real key router, screen
  focused): `F2 reached the C64: true`; F1, F3, F4, F5, F6, F7, F8, F9 `false`. Commands fired
  instead: `help.symbol, edit.findNext, gfx.editAtCaret, debug, pause, stepFrame, problems.next,
  breakpoint.toggle`. The window reads before the panel and the first matching filter wins
  (the same reason the F12 fix exists). Manual 5.1 says "F1 to F8 as on the C64"; the unit
  test `TestEmuKeyMapping` only checks the map, not the router.
- Fix: while the screen has the focus drop every unmodified (and Shift) F-key filter from the
  window's list, like `withoutEmuLeaveKey` does for F12 (keep F12 and Alt/Cmd chords for the
  IDE); add a router test like `TestEmuF12ReturnsTheKeyboardThroughTheRouter` for F1 to F8.

### E56-B2 (BUG, high) - `SAVE"@0:NAME"` follows a symbolic link out of the mounted folder

- Where: `internal/c64emu/drive.go:286-295` (`save`) calls `fsutil.WriteAtomic`, which resolves
  links (`internal/fsutil/atomic.go:31-44`, `ResolveLink`).
- Evidence (probe): folder `proj/` holds `PROG.prg -> ../victim.txt`. `SAVE"PROG"` answers
  `63,FILE EXISTS` (the Lstat check), but `SAVE"@0:PROG"` answers `00, OK` and `victim.txt`
  now contains the saved program (`00 30 01 02 03`). LOAD and the directory skip links
  (`drive.go:140`), so the doc claim "no links, so nothing outside the folder is ever read or
  written" (drive.go header, docs/emulator.md) is false for writes. A cloned repository can
  carry such a link and the program being run decides to SAVE.
- Fix: before writing, `Lstat` the host path; if it is not a regular file (link, directory,
  device) answer status 25 or 63 and write nothing. Write with a plain temp-file-plus-rename
  that does not resolve links (or `O_NOFOLLOW`). Also refuse when the folder component itself
  was swapped for a link after mounting (resolve the folder once at mount).

### E56-B3 (BUG, medium) - after a JAM, Run in the built-in emulator leaves the session marked jammed

- Where: `internal/ui/emu_panel.go:514-522` (`emuStartProgram`) resets through
  `sess.Do(m.Reset())` and `SetPaused(false)`, not `Session.Reset`, so `jammed` is never
  cleared (`internal/emu/session.go:244-252` is the only place that clears it).
- Evidence (probe in `internal/emu`): JAM, then `Do(m.Reset)` plus `SetPaused(false)`: the
  machine runs (`paused=false`) but `Jammed()=true`. The panel then shows "The CPU stopped
  on a JAM instruction" while the program runs, and after hide and show `emuShow`
  (`emu_panel.go:210`, `!u.sess.Jammed()`) does not resume: the user sees a paused screen
  with a wrong message.
- Fix: make `emuStartProgram` call `sess.Reset()` and then `Do(Mount; Autostart)` (Session.Reset
  clears the flag), or let `Session.loop` clear `jammed` when a frame runs without StopJam.

### E56-B4 (BUG, medium) - CIA one-shot timer starts by writing the high latch byte

- Where: `internal/c64emu/cia.go:221-226` (timer A) and `232-237` (timer B).
- Evidence (probe): `$DC0E=$08` (one-shot, not started), `$DC04=$10`, `$DC05=$00` leaves
  `cra=$09`: the timer is running. A 6526 starts only from bit 0 of the control register
  (that is the 6522 VIA behaviour). Programs that set one-shot mode first and load the
  latch afterwards (common in timing code) get an early or extra interrupt and a wrong ICR.
- Fix: write the high byte only loads the counter when the timer is stopped (keep that), and
  remove the `cra |= 0x01; delayA = 1` start.

### E56-B5 (BUG, medium, data loss) - SAVE to a mounted disk image is never written back

- Where: `internal/c64emu/drive.go:301-327` (`saveImage` changes the copy in memory),
  `ImageBytes` has no caller (`grep ImageBytes` finds only the definition); the panel
  (`emu_panel.go:411-428`) keeps no path of the image.
- Evidence: manual 5.1 says drive 8 "serves LOAD, SAVE and the directory from a folder or a
  disk image"; a program that saves its high scores to the `.d64` loses them when the panel
  is closed or PageZero quits, with `00, OK` and no hint.
- Fix: remember the image path and write the bytes back (atomically, e.g. when paused, on
  unmount and at exit, or after each SAVE with a short debounce) and tell the user in the
  status line; or mount images read-only, make SAVE answer `26,WRITE PROTECT ON` and say so
  in the manual.

## PROBLEMs

### E56-P1 (PROBLEM, medium) - `OPEN15,8,15:INPUT#15,A$` hangs the machine for good

- Where: CIA 2 serial lines, `internal/c64emu/memory.go:283-299` (`cia2Port`), with the
  KERNAL's TALK path.
- Evidence (real ROMs, no drive, then with a folder mounted): `OPEN15,8,15` without a name
  returns to READY (no bus traffic); `INPUT#15,A$` never returns: PC stays at `$EEA9` after
  600 frames, RUN/STOP does not help (the KERNAL loop never checks it), only Reset does.
  With a file name (`OPEN1,8,15,"I"`) the answer is the proper `?DEVICE NOT PRESENT ERROR`.
  Reading the drive's error channel is the most common BASIC idiom after SAVE, so the first
  program that does it freezes the screen with no message. Docs say the command channel is
  not there, but not that it hangs. A real C64 without a drive answers
  `?DEVICE NOT PRESENT ERROR` here (ST $80).
- Fix: make a missing device read as absent after TALK too (DATA must stay high with the
  C64's own DATA output released; check the CLK/DATA loopback in `cia2Port` against the
  KERNAL's turnaround at `$EDB9`), or trap `CHKIN`/`CHKOUT`/`ACPTR` for device 8 and give
  `ST=$80`. At least add the case to the manual's list of limits.

### E56-P2 (PROBLEM, medium) - no audio device is never reported

- Where: `internal/ui/emu_panel.go:307` reads `SoundErr()` once, when the session arrives;
  `internal/audio/device_cgo.go:38-41` (`New` "opens nothing") and `internal/emu/session.go:357-362`
  (the open happens in `Start`, on the first frames).
- Evidence by reading: with no output device `audio.New` succeeds, `Start` fails later and is
  stored by `setSoundErr`, but the UI already looked. The toolbar never shows `emu_no_sound`;
  the user hears nothing and gets no reason. `Start` also runs on the machine goroutine
  ("some tens of milliseconds" per its doc), so the first sound frame stutters.
- Fix: poll `SoundErr()` in `emuFrame` (or have the session call back) and show `emu_no_sound`
  once; open the device on a helper goroutine.

### E56-P3 (PROBLEM, low) - hiding or re-showing the panel while the session is still starting

- Where: `internal/ui/emu_panel.go:274` (`NewSession(cfg, !shown.Load())`), `emuHide` (217-228),
  `emuFrame` (295-312).
- Evidence by reading: the pause state is decided once, in the ROM goroutine. Show then hide
  within the ROM read (milliseconds): `emuHide` finds `u.sess == nil`, pauses nothing, the
  session arrives running and hidden (CPU and, if sound opens, audio, with the panel closed).
  Hide then show: the session arrives paused under a visible panel. Run in the built-in
  emulator is safe (its closure unpauses), a plain View command is not.
- Fix: in `emuFrame`, when the session arrives, `SetPaused(!u.visible)` (unless a queued
  closure runs the program).

### E56-P4 (PROBLEM, medium) - ROM notes and the "drive is off" note are never shown

- Where: `c64emu.Machine.TrapNote`, `DriveTrapsOn`, `ROMSet.Notes` have no caller outside
  tests (`grep` over `internal/ui`, `internal/ide`).
- Evidence: a user-chosen KERNAL whose LOAD/SAVE code differs (JiffyDOS, a patched image)
  starts, but LOAD gives `?DEVICE NOT PRESENT`/hangs and nothing says why; an unknown but
  compatible KERNAL is used "with a note" (docs/emulator.md) that nobody sees. Autostart then
  falls back to the 3.5 million cycle timer.
- Fix: when the session arrives show `TrapNote()` in the toolbar or a toast with a link to the
  settings; show the ROM notes in the settings row (name the part number found).

### E56-P5 (PROBLEM, low) - Reset leaves the SID chip as it was

- Where: `internal/emu/session.go:245-252` (`Reset` calls `m.Reset` only); the chip is reset once
  in `openSound` (139).
- Evidence by reading: voices with the gate on, the filter and the envelope state survive a
  reset; the KERNAL's IOINIT silences `$D418` but a held note or ADSR state carries over
  into the next program, and the first seconds sound different from a power-on.
- Fix: add `Reset()` to `c64emu.Audio` (called from `Machine.Reset`) and call `chip.Reset()`.

### E56-P6 (PROBLEM, low) - a KERNAL file chosen in the BASIC slot (or the reverse) is accepted

- Where: `internal/c64emu/roms.go:58-70, 152-166`: both images are 8192 bytes and
  `knownROMs` is one flat map for all kinds.
- Evidence by reading: the BASIC image in `kernal_rom` passes the size check and `Note` names
  it `KERNAL ROM 901226-01`; the machine then runs garbage and the user sees a black or random
  screen and a JAM at best.
- Fix: keep a table per kind; for a known CRC of another kind answer `ROMsBadFile` with a
  text such as "this is the BASIC ROM, not the KERNAL".

### E56-P7 (PROBLEM, low) - a ROM change needs a restart of PageZero and the message says "next start"

- Where: `internal/ui/emu_panel.go:555-574` and the toolbar: the session lives until exit
  (`emuShutdown` only at exit); `settings_saved_emu` = "Saved. The built-in emulator reads the
  ROMs when it starts next."
- Evidence: after a first good start there is no command to close the machine, so "when it
  starts next" means after quitting PageZero. The same holds for `[emulator] sound`.
- Fix: close the session when the ROM or sound settings change (or add "Restart Built-in
  Emulator" to the toolbar and palette) and say "Close and open the panel" in the text.

### E56-P8 (PROBLEM, low) - SAVE to a folder is case-blind on read and case-exact on write

- Where: `internal/c64emu/drive.go:281-290` (`Lstat` on the exact host name) against
  `match(..., caseless)` on LOAD.
- Evidence by reading: on a case-sensitive file system (Linux) with `main.prg` present,
  `SAVE"MAIN",8` finds no `MAIN.prg`, writes it beside `main.prg`, answers OK instead of
  `63,FILE EXISTS`, and the folder has two files for one drive name.
- Fix: look for an existing entry with the same folded name (use the `files()` list) and
  treat it as the file to replace or refuse.

### E56-P9 (PROBLEM, medium on Windows and Linux) - Ctrl is both the IDE's shortcut key and the C64's C= key

- Where: manual 5.1 ("Ctrl is the C64's C= key while the screen has the focus") against
  `internal/ide/keymap.go:134-136` (`mod := ctrl` when not on a Mac) and `emu_panel.go:697`.
- Evidence by reading and the F-key probe (the same router path): window filters win over the
  panel, so on Windows and Linux Ctrl+S, Ctrl+F, Ctrl+W and others run the IDE command and C=
  combinations never reach the C64; the manual states a Mac-only truth for all systems.
- Fix: while the screen has the focus drop Ctrl+letter filters from the window as for the
  F-keys (F12 and a chord with Alt stay), or write in the manual that C= is the Left Alt/Super
  key on Windows and Linux.

### E56-P10 (PROBLEM, low) - failed SAVEs look like success

- Where: `internal/c64emu/traps.go:186-188` (`kernalSave` always `kernalReturn(0)`) and
  `drive.go` status codes 63, 72, 25, 33.
- Evidence by reading: a SAVE onto an existing name, to a full image, or to a read-only folder
  returns OK to BASIC and the status only sits in `Drive.Status()`, which nothing displays (no
  command channel, `emu_panel.go` never reads it). A real drive would also hide the error from
  BASIC but blink its LED and answer `INPUT#15`.
- Fix: show a status-line message (`emu_drive_error`, EN and PL) when `Drive.Status()` changes
  to an error after a SAVE or LOAD; optionally set ST or the KERNAL error for 72 and 25.

### E56-P11 (PROBLEM, low, test) - `TestSessionPacingPauseWarp` fails under load with `-race`

- Where: `internal/emu/session_test.go:131-136`.
- Evidence: in `go test -race ./internal/emu ./internal/c64emu ./internal/vicii` (packages in
  parallel, 236 s for c64emu) it failed once: `paused but 1 frames ran`; run alone with
  `-race` it passes (35 s). A frame in flight at `SetPaused(true)` finishes after the 50 ms
  wait when the race detector and the load slow a frame past that.
- Fix: wait for `Frames()` to be stable for two consecutive polls (or wait on a frame boundary
  through `OnFrame`) before taking `a`.

## PROPOSALs

### E56-R1 (PROPOSAL) - better Polish for the run target setting

`settings_run_target = "Uruchom startuje programy w"` reads as if the word is a verb in a
sentence ("Run starts programs in"). `emu_run` also is "Uruchom" (the button). Suggestions:
label `Cel polecenia Uruchom` with values `VICE` and `Wbudowany emulator`, or
`Uruchamiaj programy w`; description `Gdzie polecenie Uruchom startuje program C64. Debugowanie
zawsze używa VICE.` Keep the EN text, it reads well.

### E56-R2 (PROPOSAL) - the screen has no accessible label

`layoutEmu` adds a semantic only for the panel (`emu_panel.go:801`); the picture, the focus
state and the toolbar state text are not exposed. Add a semantic description for the screen
("C64 screen, 384 by 272, has the keyboard / click to type") and announce JAM and pause.

### E56-R3 (PROPOSAL) - Warp still clocks the SID

`internal/emu/session.go:342-352`: in warp the chip is run for every cycle and its samples
are dropped. Skip `chip.Clock` (keep register state, OSC3/ENV3 need it only when read) when
warp is on, to reach the speed the doc promises more cheaply. Also the frame is published and
a redraw requested at 340 fps; throttle the `OnFrame` call to the display rate.

### E56-R4 (PROPOSAL) - the folder stays mounted when the project changes

Nothing in the workspace switch touches the session (`emuShutdown` is only called at exit,
`ui/exit.go:45`). The running program keeps drive 8 on the closed project's output folder and
can SAVE there. Unmount (or reset) the drive on project close and say so.

### E56-R5 (PROPOSAL) - collision interrupts come up to one raster line late

`internal/c64emu/machine.go:284-286` polls the renderer at cycle 1 of each line, so the IRQ flag
for a sprite collision is raised at the next line start, not at the pixel. Reads of
`$D01E/$D01F` poll at once, so polling programs are right; IRQ based programs are up to 63
cycles late. Poll after sprite pixels (for example every cycle while any sprite is displayed).

### E56-R6 (PROPOSAL) - Reset while paused shows the old picture

`Session.Reset` while paused (hidden panel, Reset command) applies the closure at the next
wake but publishes no frame; the first thing the user sees is the previous screen until Run.
Publish one frame after a queued Reset, or run one frame.

## Budgets and robustness (no finding)

- Paused or hidden: the goroutine blocks on `wake`/`quit`, no timer (`session.go:391-399`);
  covered by the existing CPU tests.
- Per session memory: machine 64 KB RAM plus ROM copies (about 80 KB), two frame buffers of
  104 KB, SID chip; the soak test (goroutines and heap over 40 sessions) passes.
- Frame pacing: one reused timer, `maxLag` 5 frames, resync after pause and warp
  (`session.go:384-420`); no drift accumulation found.
- Real boot, autostart RUN and SYS, LOAD, SAVE, directory, RESTORE, Reset, JAM are covered
  by the existing real-ROM tests and by the probes above.

## Docs against behaviour

- Manual 5.1 "F1 to F8 as on the C64": false while E56-B1 stands.
- Manual 5.1 "Ctrl is the C64's C= key": false on Windows and Linux (E56-P9).
- Manual 5.1 and emulator.md "serves LOAD, SAVE ... from a folder or a disk image": SAVE to an
  image is lost (E56-B5); "no links ... nothing outside the folder is ever written": false
  (E56-B2).
- emulator.md "an unknown image is used, with a note" and "TrapNote says why": the notes are
  never shown (E56-P4).
- emulator.md "no goroutine or timer runs when paused": true.
