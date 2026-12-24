# Audit 64A: the built-in C64 emulator

Scope: `internal/c64emu`, `internal/emu` (session, `debug.go`, `debughooks.go`, `cond.go`,
`taps.go`, NTSC), the `internal/vicii` render path, `internal/ui/emu_*.go`,
`internal/ide/builtinrun.go`, the emulator settings and `docs/emulator.md`. Branch
`f153-audit64a` from f28-int (1cbd0c62, "Handover: visual review leftovers are done").
Read-only: no product code changed. Every finding marked "reproduced" was shown by a
targeted probe test; the probes failed against the current code, so they were removed
before the commit, and each one is described below so it can come back as a regression
test with its fix. Real ROMs came from the local VICE (`x64sc`) at runtime only. No GUI
was started.

Probed and fine:

- `go test -race -count=1 ./internal/c64emu ./internal/emu ./internal/vicii`: no data
  race. The only failures were the probes of this audit.
- The symbolic keyboard table (`c64emu/symkeys.go`) against the C64 matrix: all letters,
  digits, shifted digits, signs, the pound sign, the up arrow and the left arrow are on
  the right row and column.
- CIA timers (one-shot, the start by the control register only, timer B counting timer A),
  the ICR and its line delay, TOD (BCD carry, 11 to 12 flips AM/PM, latch on reading the
  hours, stop on writing the hours, the alarm write) read as specified.
- PLA banking (`updateMap`), `Peek`, `PeekIO` and `PeekROM` have no side effects; the
  power-on RAM pattern matches VICE's default.
- The condition parser (`cond.go`): linear, bounded at 256 nodes and 32 parentheses;
  register names next to hex digits (`A`, `FL`, `CY`, `A0`, `1F`) parse as VICE reads
  them.
- Step Into on a due interrupt stops at the handler; Step Out from an IRQ handler stops
  after the RTI; Step Over tracks the stack pointer, so recursion works; the BRK stop
  reports the BRK's own address.
- The frame loop stays allocation-free (existing test); the renderer and `FrameRGBA` do
  not allocate per frame; a paused or held session blocks on its channel.
- ROM files: sizes are checked through a capped reader, a KERNAL in the BASIC slot (or
  the reverse) is refused; D64/D71/D81 input is size-checked by `disk.Open` and capped at
  1 MiB; PRG input is capped at 65538 bytes everywhere it is read.

## Totals

- BUG: 5
- PROBLEM: 4
- PROPOSAL: 6
- Data loss found: no
- Release blocker: none outright; R64A-B1, R64A-B2 and R64A-B3 hit everyday debugging and
  typing and should go in the next fix round.

## BUGs

### R64A-B1 (BUG, medium) - the panel's Reset during a debugger stop leaves the debugger showing the old stop

- Where: `internal/ui/emu_panel.go:579` (`emuReset` calls `Session.Reset` whether or not
  the built-in debugger is attached), `internal/ui/emu_panel.go:248-249` (`emuCmdState`
  enables `CmdEmuReset` during a debug session), `internal/emu/session.go:382`
  (`Session.Reset` does not tell an attached debugger).
- Scenario: debug a program in the built-in emulator, stop at a breakpoint, press Reset
  on the emulator toolbar (or run the "Reset" command). The machine is reset to the
  KERNAL's reset vector, but the debugger still shows the stop at the breakpoint, its
  registers and its source line; the next Step Into runs from the reset vector while the
  editor still marks the old line. The cycle stopwatch (`hooks.base`) and the start wait
  are not reset either. `Debugger.Reset` (`internal/emu/debug.go`, "Reset") does all of
  this right; the panel path just does not use it.
- Reproduced: `debugSetup` (held at $1000), `s.Reset()`, then `d.LastStop().PC` is still
  $1000 (seq unchanged, state Stopped) while `m.Registers().PC` is $E000.
- Likely the same path: Build and Run in Built-in Emulator while the built-in debug
  session runs (`emuStartProgram`, `emuStartDisk`: `Session.Reset` and `Autostart` under a
  held debugger; the autostart then never runs because the machine stays held). Not
  traced through the controller.
- Fix: while `builtinDebugging()`, route the panel's Reset to the debug session's Reset
  (`Debugger.Reset`, which republishes the stop), or give `Session.Reset` a hook that an
  attached debugger uses to republish (`h.base`, `startWait`, `publish(ReasonOther)` when
  held). Either way add an emu test: held debugger, `Session.Reset`, the last stop is at
  the reset vector. For Build and Run during a built-in debug session, either refuse it
  with a reason ("Stop debugging first") or end the debug session first.

### R64A-B2 (BUG, medium) - the panel's Pause and the debugger's run control fight; Continue can leave the machine stopped while the debugger says Running

- Where: `internal/ui/emu_panel.go:565` (`emuPauseToggle`), `:1222` (the toolbar's
  play/pause state is `!sess.Paused()` only), `:1324` (`emuStateText` knows paused and
  jammed but not held), `internal/emu/session.go:574` (the loop runs only when neither
  `paused` nor `held`).
- Scenario: during a built-in debug session the machine has two independent stop flags:
  the panel's `paused` and the debugger's `held`. While the debugger holds the CPU the
  panel toolbar still shows "Pause" and the state "has keys", as if the machine ran.
  Pressing it sets `paused`; the user then presses Continue in the debugger: the
  debugger says Running, the debug bar offers Pause, but no frame runs until the panel's
  Run is pressed as well. The reverse (pausing in the panel while the debugger runs)
  shows Running in the debugger and Paused in the panel.
- Reproduced: `debugSetup`, `s.SetPaused(true)`, `d.Continue`: after 200 ms
  `d.State()` is Running and `s.Frames()` did not move (0 to 0).
- Fix: under the built-in debugger, make the panel's Pause/Run drive the debugger
  (`Debugger.Pause` / `Continue`) instead of `Session.SetPaused`, and show "Stopped in
  the debugger" in `emuStateText` and the toolbar when `held` (expose `Session.Held()`).
  Alternatively disable the panel's Pause during a debug session with a reason ("The
  debugger controls the machine; use Continue or Pause in the debug bar"), per UX 1.5.

### R64A-B3 (BUG, medium) - a C64 key released while Cmd (Mac) or Ctrl (Windows, Linux) is held stays down

- Where: `internal/ui/emu_panel.go:1095` (`emuFilters`: each key filter has `Optional:
  emuKeyMods`, which is Shift and C= only), `:927` (`emuKey` releases a key only when it
  gets the release event).
- Scenario: hold a key on the C64 screen (a cursor key, a letter, a joystick key), press
  Cmd (on a Mac) or Ctrl (on Windows and Linux) for an IDE shortcut (Cmd+S, Cmd+B, a
  window switch inside the app), let go of the C64 key first. The release event carries
  the IDE modifier, matches no filter of the screen, and the C64 key (or the joystick
  direction) stays pressed until the screen loses the focus. The game keeps running
  left, BASIC repeats the letter.
- Reproduced through the Gio router (`ringHarness`, screen focused): press `A` with no
  modifier, queue the release of `A` with `key.ModCommand`: `u.held` still has `A` and
  `u.count[1][2]` is 1.
- Fix: deliver releases whatever the modifiers: add, for the names in `u.held`, filters
  with `Optional: key.ModCommand|key.ModCtrl|key.ModAlt|key.ModShift|key.ModSuper` that
  only act on `key.Release` (a press with an IDE modifier must still go to the window),
  or release every held key in the window's key path when a key event with an IDE
  modifier arrives while the screen is focused (`emuReleaseAll`). Test: the router
  sequence above leaves `u.held` empty.

### R64A-B4 (BUG, medium) - an autostarted program sees device 0 in $BA, so "load the next part from the same drive" fails

- Where: `internal/c64emu/traps.go:408` (`autoInject` injects the PRG with `LoadPRG` and
  types RUN or SYS; nothing sets the KERNAL's last-device byte), used by `Session` Run in
  Built-in, the disk-image autostart and `Debugger.Autostart`.
- Scenario: `docs/emulator.md` says the image's first PRG "is loaded as LOAD"name",8,1
  loads it". A real LOAD leaves 8 in $BA (and the secondary address in $B9, the name in
  $B7/$BB/$BC). Many multi-part programs and loaders load their next file with
  `LDA #1 / LDX $BA / LDY #1 / JSR SETLFS`, so they load from the device they came from.
  After the built-in autostart $BA is 0 (cleared by the KERNAL's RAM init), the KERNAL
  takes device 0 (the keyboard) and the load fails, although drive 8 has the file.
  VICE's autostart does a real LOAD and leaves 8.
- Reproduced with the real ROMs: a folder mounted, `Autostart` of a PRG at $C000 that
  does `LDA $BA / STA $C140 / JMP *`: after 250 frames the program has run and stored 0.
- Fix: in `autoInject`, when the drive is mounted, set `$BA` to `m.drive.Device`, `$B9`
  to 1 and, ideally, `$B7`/`$BB`/`$BC` to the name (the disk path knows it from
  `FirstProgram`; the folder path has the PRG's file name), as the LOAD would. Test: the
  probe above, expecting 8.

### R64A-B5 (BUG, low) - a load watchpoint misses the data read of the byte right after a multi-byte instruction

- Where: `internal/emu/debughooks.go:322` (`addr-h.curPC <= h.curLen` treats the byte at
  `PC+len` as the instruction's own access for every instruction).
- Scenario: the window is meant for the opcode fetch, the operand bytes and the dummy read
  of the next byte that one-byte instructions and branches do. For any other instruction
  a read of `PC+len` is a real data read, and the watchpoint never stops on it:
  `LDA $1003` at $1000 reading $1003, self-modifying code reading the next instruction's
  opcode, a table placed right after the code that reads it.
- Reproduced: `$1000 LDA $1003; $1003 JMP $1000`, a load watchpoint on $1003, Continue:
  no stop in 300 ms. The same program with `LDA $1004` and a watchpoint on $1004 stops.
- Fix: skip `addr-curPC < curLen`, and `addr-curPC == curLen` only for one-byte opcodes
  and the relative branches (the instructions that really make the dummy read there).
  Note the opcode in `exec` while watching (it is already peeked for `curLen`). Test: the
  probe above.

## PROBLEMs

### R64A-P1 (PROBLEM, low) - a SAVE to a folder whose name the host cannot hold as it is cannot be LOADed back

- Where: `internal/c64emu/drive.go:316-322` (`load` matches only the name read back from
  the host file, `disk.FromHostName`), against `saveFolder` (`:397`), which also matches
  the host name (`strings.EqualFold(h, host)`).
- Scenario: `disk.HostName` changes names: `/`, `\`, `:` and control characters become
  `_`, leading spaces and trailing spaces and dots are cut, Windows device names get a
  `_` prefix. `SAVE"HI/LO",8` writes `hi_lo.prg`; `LOAD"HI/LO",8` answers FILE NOT FOUND,
  while a second `SAVE"HI/LO",8` answers FILE EXISTS, so the drive contradicts itself. A
  game that saves its high scores as `"HI/SCORE"` or `"CON"` never finds them again.
- Reproduced at the `Drive` level for `HI/LO`, `CON`, `NAME ` (trailing space), ` NAME`,
  `A.B.` and `X\Y`: each SAVE works, each LOAD of the same name gives `62,FILE NOT
  FOUND`.
- Fix: in `load` (folder only, name without `*` or `?`), also accept the file whose host
  name equals `disk.HostName(name, typ)` case-blind, the rule SAVE already uses. Test: the
  round trip above.

### R64A-P2 (PROBLEM, low) - Step Into at a trapped KERNAL entry runs the whole trap and one more instruction; breakpoints there never hit

- Where: `internal/c64emu/machine.go:504-506` (`run`: a trap that served the call
  `continue`s without using a cycle, so `RunCycles(1)` goes on and runs the next
  instruction as well; the trap is checked before `OnExec`).
- Scenario: stepping through `JSR $FFD5` with Step Into reaches the stop at $F4A5 (the
  JMP ($0330) before it is one step). The next Step Into serves the whole LOAD and also
  runs the first instruction after the return, so the stop is one instruction later than
  the step promised. The same happens at $F5ED (SAVE) and the serial traps. A breakpoint
  on $F4A5, $F5ED, $ED09, $EDC7, $EE13 or $EDEF never stops when the drive serves the
  call.
- Reproduced with the real ROMs: PC set to $F4A5 with a mounted folder and a return
  address on the stack, `RunCycles(1)`: the file is loaded and the instruction at the
  return address runs too (here a BRK, so PC ends at $FF48).
- Fix: let a trap that served the call count as one instruction: charge it the cycles
  of the RTS (6) with `advanceTo`, so `RunCycles(1)` ends at the return address. Ask
  `OnExec` before the trap (with the skip logic), so a breakpoint on a trapped entry
  stops first and runs the trap on Continue. Document that the LOAD takes no time.

### R64A-P3 (PROBLEM, low, docs) - `docs/emulator.md` says the panel never takes Alt and that hiding it pauses the machine

- Where: `docs/emulator.md:157` ("it captures keys only while focused and never takes Cmd
  or Alt. Hiding it pauses the machine").
- Scenario: Alt is the C= key on Windows and Linux and Ctrl on macOS
  (`emuKeyModsFor`, the same document a few lines lower), so the screen does take Alt.
  Under the built-in debugger hiding the panel does not pause the machine
  (`emuHide`, `internal/ui/emu_panel.go:309`).
- Fix: "never takes Cmd; Ctrl on Windows and Linux stays the IDE's" and "Hiding it pauses
  the machine, except under the built-in debugger, which decides when it stops".

### R64A-P4 (PROBLEM, low, UX 3.2) - the UI thread reads the program and disk image files

- Where: `internal/ui/emu_panel.go:631` (`emuMountImageFile`: up to 1 MiB with
  `fsutil.ReadCapped` and `disk.Open`), `:752` (`emuStartProgram`: the PRG), `:804`
  (`emuStartDisk`: `disk.ReadProgram`).
- Scenario: `docs/ux-principles.md` 3.2: "The UI thread never waits on a process, a
  socket or the disk." A disk image on a slow network share or a sleeping external drive
  stalls the whole window while it is read.
- Fix: read on a goroutine and finish on the UI thread (the ROMs are already loaded that
  way in `emuStart`), with the status line saying what is being read.

## PROPOSALs

### R64A-R1 (PROPOSAL) - LOAD through the virtual drive bypasses store watchpoints

`kernalLoad` (`internal/c64emu/traps.go:206`) writes with `m.write`, which calls no
`OnAccess`. A store watchpoint on memory a program loads into does not stop. Report the
loaded range to the access hook (one call per byte, or one range call the debugger turns
into a hit), or document it next to the watchpoint rules.

### R64A-R2 (PROPOSAL) - Run to Raster Line looks at the raster only at instruction starts

`hooks.reached` (`internal/emu/debughooks.go:232`) compares `Position()` at instruction
boundaries. A line on which the CPU has no instruction boundary at all (a badline with
all eight sprites can leave very few free cycles) would be skipped and the run goes on to
the next frame. Not reproduced. Checking the line in the VIC tick when the goal is
`goalRaster` (or comparing "the line was passed" instead of "is equal") makes it exact.

### R64A-R3 (PROPOSAL) - sprite X positions on NTSC are a linear map over 520 pixels

`Renderer.sprites` (`internal/vicii/render.go:415`) maps the sprite X register to the
cycle linearly modulo the line length. On a 6567R8 the 9-bit X counter cannot cover 520
pixels, so the real chip's mapping is not linear in the right border; sprites placed
there may be some pixels off. The NTSC picture was never compared with VICE
(`docs/emulator.md`, "Not done"). Add a VICE comparison of a sprite moved through the
right border on NTSC before trusting it.

### R64A-R4 (PROPOSAL) - folder LOAD does not re-check the mounted folder

`saveFolder` refuses a folder that was swapped for a link after the mount
(`EvalSymlinks` against `d.root`); `files()` and `load` (`internal/c64emu/drive.go:204`)
read `d.folder` without that check, so LOAD would read through the link. Do the same check
in `files()`.

### R64A-R5 (PROPOSAL) - the typed-key queue survives a machine Reset

`Session.Reset` resets the machine (which releases the matrix) but not `s.taps`, so the
characters still queued in the symbolic mapping are typed into the booting machine (most
are lost in the boot, the rest land at READY). Clear the queue in the reset closure, as
`ReleaseKeys` does.

### R64A-R6 (PROPOSAL) - an oversized file in the folder answers "66, ILLEGAL TRACK OR SECTOR"

`Drive.load` (`internal/c64emu/drive.go:327`) reports any read error of the host file,
including a file over 65538 bytes (`fsutil.ReadCapped`), as 66. Use a message that fits,
for example "52,FILE TOO LARGE,00,00" for the cap and 74 "DRIVE NOT READY" for an I/O
error.

## Docs against behaviour

- `docs/emulator.md` stage 1 item 1, "Autostart ... loaded as LOAD"name",8,1 loads it":
  the memory is the same, the KERNAL state is not (R64A-B4).
- `docs/emulator.md` "SAVE in a folder replaces the file LOAD would find": LOAD does not
  find every file SAVE writes (R64A-P1).
- `docs/emulator.md:157`: Alt and the hidden panel under the debugger (R64A-P3).
- `docs/emulator.md`, debugger: "Step Into (`RunCycles(1)`: one instruction, or the
  interrupt sequence that is due)": at a trapped KERNAL entry it is the trap plus one
  instruction (R64A-P2).
