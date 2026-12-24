# Built-in C64 emulator

Status: stage 1 done (2026-12-24): the machine core, the pixel output, the
IDE panel and the debugger on the built-in machine are in.

## Decisions (owner, 2026-12-22)

- The built-in emulator runs beside VICE, not instead of it. It is fast and
  less accurate: quick Run, debugging and previews. VICE stays the choice for
  full accuracy (true drive emulation, cartridges, exotic VIC tricks).
- ROMs (KERNAL, BASIC, character ROM) come from the user's VICE install or
  from ROM files the user points to in the settings, at runtime. ROM data is
  never committed or shipped.
- Work started at once, on `f28-int`; it ships with the next release.

## What is reused

- `internal/m6502`: the cycle-exact 6510 core (undocumented opcodes
  included).
- `internal/vicii`: the VIC-II bus timing model (badlines, sprite DMA, BA/AEC,
  border flip-flops, raster IRQ), checked against VICE (`docs/vicxray.md`).
- `internal/sid`: reSIDfp through cgo, and `internal/audio` for output.
- `internal/disk`: D64/D71/D81 images for the virtual drive.

## Stage 1

1. Machine core (`internal/c64emu`): full memory map with the PLA banking
   (processor port, GAME/EXROM fixed for no cartridge), ROM loading and
   checks (sizes, known checksums), CIA 1 and CIA 2 (timers A/B, TOD, ICR,
   serial register as far as the KERNAL needs, keyboard matrix, joysticks,
   VIC bank), NMI (RESTORE, CIA 2), SID writes forwarded with cycle timing,
   a frame loop API, PRG injection and autostart (RUN or SYS), and a virtual
   drive: the KERNAL LOAD, SAVE and directory calls for device 8 are trapped
   and served from the project folder or a mounted D64/D71/D81 (no 1541
   emulation, so custom loaders and fastloaders do not work).
2. VIC-II pixel output (`internal/vicii`): all standard text and bitmap
   modes, ECM, the invalid modes (black), idle state, sprites (hires,
   multicolour, expansion, priority, sprite-sprite and sprite-background
   collisions), the borders with the flip-flops the timing model already
   has, a PAL frame of the usual visible size, the Pepto palette.
3. IDE window: the frame shown in a panel or window, host keyboard mapped to
   the C64 matrix (positional and symbolic), joystick on keys, sound through
   reSIDfp, Run target "Built-in" next to VICE, warp, pause and reset.
4. Debugger on the built-in machine: the same debugger UI, driven directly
   (no monitor protocol): breakpoints, watchpoints, step, memory and
   registers.

Not in stage 1: true 1541 emulation, tape, cartridges, REU, light pen, the
C128/Plus4/VIC-20 machines. The NTSC machine, a stage 1 leftover, is in
(see "NTSC" below).

## Machine core (`internal/c64emu`)

Stage 1 item 1 is in place. The package has no GUI and no goroutine; the
caller runs it.

- `New(Config{ROMs, Video, Audio, Standard})`, `Reset`, `RunFrame` (one
  frame: 312 x 63 cycles on PAL, 263 x 65 on NTSC) and `RunCycles(n)`; both return a `StopReason` (a hook
  stopped the run, or the CPU jammed). Warp is the caller running frames as
  fast as it likes. A frame of the booted BASIC takes about 0.6 ms on an M2
  without video and audio, with no allocations.
- ROMs: `LoadROMs(ROMSource{ViceExe, Kernal, Basic, Chargen})` reads each
  image from the path given (the settings `[emulator] kernal_rom`,
  `basic_rom`, `char_rom`) or from the VICE installation, checks the size
  and names known images by CRC32; an unknown image is used, with a note.
- Video and Audio are interfaces: `Video.Step(cycle, regs, bus)` once per
  cycle and `Video.Collisions()` once per raster line and on reads of
  $D01E/$D01F; `Audio.Write(cycle, reg, v)`, `Audio.Read` for $D41B/$D41C
  and `Audio.Sync(cycle)` at the end of each frame. The machine's
  `VideoBus` gives the VIC's view of memory (bank from CIA 2, character ROM
  at $1000-$1FFF in banks 0 and 2) and colour RAM.
- Input: `SetKey(row, col, down)` (row is the CIA 1 port A bit, column the
  port B bit), `SetJoystick(port, bits)`, `Restore()`, and `Type(text)`,
  which feeds the KERNAL keyboard buffer.
- Programs: `LoadPRG` injects a program at its load address and sets the
  BASIC pointers for a program at the start of BASIC; `Autostart(prg, mode,
  sys)` does that at the READY prompt and types RUN or SYS.
- Debugging: `OnExec(pc)` before every instruction and `OnAccess(addr, v,
  write)` after every CPU access, both nil-cheap and able to stop the run;
  `Registers`/`SetRegisters`, `Peek` (no side effects), `Poke`, `RAM`.
- Virtual drive (device 8): the KERNAL routines behind the vectors at
  $0330 (LOAD, $F4A5) and $0332 (SAVE, $F5ED) are trapped by PC when the
  KERNAL is mapped and the device is 8; autostart waits for the key wait
  loop at $E5CD. The traps are on only when the code at these addresses is
  the known one (all 901227 revisions share it); otherwise the drive is off
  and `TrapNote` says why. A folder serves its `.prg`, `.seq` and `.usr`
  files (no sub-folders or links, names match in either case); a mounted
  D64/D71/D81 serves its directory with exact names. `*` and `?` work,
  `LOAD"$",8` gives the directory as a BASIC program. SAVE in a folder
  replaces the file LOAD would find (same case-blind match; `@0:` replaces,
  without it an existing name answers 63) through a temporary file renamed
  into place; a link, a folder or any non-regular entry of that name is
  never followed or written (status 63), and a folder that was swapped for a
  link after mounting is refused (25; LOAD and the directory answer 74,
  DRIVE NOT READY). A name the host cannot store as it is (`/`, `\`, `:`,
  a device name like CON, spaces or dots at the ends) is saved under the
  host name `disk.HostName` makes ("HI/LO" is `hi_lo.prg`), and LOAD of the
  same name finds that file. A file over 65538 bytes answers 52, FILE TOO
  LARGE; another read error of a folder file 74. SAVE to an image mounted from a file
  (`Drive.MountImageFile`) is written back to that file at once, atomically;
  if that fails (read-only file 26, file gone or other error 25) the image in
  memory is put back and the SAVE fails, so memory and file never differ.
  `Drive.OnImageWrite` and `Session.ImageSaves`/`Session.ImageError`
  (`ErrImageReadOnly`, `ErrImageGone`, `ErrImageWrite`) report each
  write-back. A failed SAVE returns carry set and a KERNAL error to BASIC
  (63 as FILE OPEN, 33 as MISSING FILE NAME, others as NOT OUTPUT FILE) with
  ST $80, so BASIC prints it.
- Serial bus traps ($ED09 TALK, $EDC7 TKSA, $EE13 ACPTR, $EDEF UNTLK, on
  the same known-code check): without them a TALK waits for a device for
  ever. TALK to any device but the mounted drive sets ST $80 (BASIC prints
  `?DEVICE NOT PRESENT ERROR`); TALK to the mounted drive and secondary
  address 15 reads the command channel, the status as `00, OK,00,00` or the
  last error (`63,FILE EXISTS,00,00`), cleared by reading it, so
  `OPEN15,8,15:INPUT#15,A,B$,C,D` works. Writing to the channel (`PRINT#15`,
  OPEN with a name) still ends in DEVICE NOT PRESENT: there are no drive
  commands. The "SEARCHING FOR" and "LOADING" messages and fast loaders are
  not there.
- ROM slots: a KERNAL image in the BASIC slot (or the reverse) is refused
  with `ErrROMWrongKind` ("this is the BASIC ROM, not the KERNAL ROM"),
  decided by the CRC32 of known images and else by content ("CBMBASIC" at
  offset 4; vectors into $E000 at the end).
- CIA timers start only by bit 0 of the control register (a 6526); the high
  latch byte loads a stopped timer. Sprite collisions are polled every cycle,
  so their interrupt comes when the pixels meet. A machine Reset also resets
  the SID. Warp does not clock the SID (its registers still take writes; OSC3
  and ENV3 stand still) and asks for a redraw at the display rate.

Not in the core yet: drive commands, sound and pixels (they come through the interfaces).

## IDE panel and session (`internal/emu`, `internal/ui/emu_panel.go`)

Stage 1 item 3 is in place.

- `emu.Session` owns a `c64emu.Machine` with the `vicii.Renderer` as its
  Video and reSIDfp (a 6581 or an 8580 by `[emulator] sid_model`, `ResampleSinc`, 48 kHz mono) as its Audio. The
  chip is clocked to the cycle of each register access, OSC3/ENV3 reads
  included, and to the end of every frame. A goroutine runs the machine
  paced to its frame rate (PAL: 19656 cycles at 985248 Hz, 50.125 Hz; NTSC:
  17095 cycles at 1022727 Hz, 59.826 Hz): it
  sleeps on one reused timer to the next frame deadline and gives up
  catching up after 5 frames behind. Warp runs without pacing and drops the
  sound. A paused session blocks on a channel: no CPU, no timer. A JAM
  pauses it; Reset runs it again.
- Frames are double-buffered: the goroutine copies the finished picture
  into the back buffer and swaps under a mutex; the UI converts the front
  one to RGBA only when its number changed. No allocation per frame in the
  session. Input and commands are queued closures run between frames.
- SID model: `Config.SIDModel` picks the chip the session makes (6581 by
  default); `Session.SetSIDModel` switches a running chip between two frames
  and keeps the registers. The panel passes `[emulator] sid_model` ("6581",
  "8580") at start, and `Settings > Emulator > SID chip` switches the running
  machine at once.
- Sound: the output starts once 40 ms are buffered and samples beyond
  80 ms are dropped (the wall clock and the sound card drift apart). Pause
  and warp stop the output (no audio thread is left).
- ROMs: `emu.LoadROMs(settings)` reads `[emulator] kernal_rom`,
  `basic_rom`, `char_rom` or the files of the C64 VICE (`vice.c64` or
  `x64sc` on the PATH) and classifies a failure (`ROMsNoSource`,
  `ROMsBadFile`) for a message that says how to fix it. It runs on a
  goroutine when the panel first starts the machine, never at start-up.
- The panel is under the editor (like the SID panel); it captures keys only
  while focused and never takes Cmd; Ctrl on Windows and Linux stays the
  IDE's (Alt is C= there, Ctrl on macOS). A C64 key or joystick direction
  that is down is released whatever modifiers are down by then, and the
  window losing the focus releases them all. Hiding it pauses the machine,
  except under the built-in debugger, which decides when it stops; there the
  toolbar's Run/Pause are the debugger's Continue/Pause, the toolbar says
  "Stopped in the debugger" while it holds the machine, and Reset moves the
  debugger's stop to the reset vector. The frame requests come from the
  session's goroutine only while the panel is visible and the machine runs.
- Run target: `Build and Run in Built-in Emulator` builds like Run, mounts
  the output folder as drive 8, resets the machine and autostarts the PRG.
  A disk image output (D64, D71, D81) is mounted as drive 8 and its first
  PRG is loaded as LOAD"name",8,1 loads it and started with RUN or SYS like
  a PRG output (`disk.Image.FirstProgram`; the project model has no start
  file, so the first PRG of the directory is the one). An image with no PRG
  is only mounted. Cartridges and tapes are refused. With a drive
  mounted the autostart leaves the zero page as that LOAD does
  (`Machine.AutostartNamed`): 8 in $BA, 1 in $B9, the name at $BB/$BC
  (length $B7, in BASIC's input buffer at $0202), ST $40 and the end
  address in $AE/$AF, so a program that loads its next part from "the
  device it came from" finds drive 8. During a debug session on the
  built-in machine this command is off ("stop debugging first").
  `[emulator] run_target = "builtin"` makes Run do the same for C64
  projects, and Debug too where the built-in debugger can (see below).
- Keyboard: `[emulator] keyboard` is `"positional"` (the default: the key in
  the same place as on a US keyboard) or `"symbolic"` (settings dialog,
  Built-in emulator: Keyboard mapping). Symbolic types the character the
  host key produces, taken from Gio's text events, so a Polish or German
  layout works: `c64emu.SymbolicKeys(r)` gives the matrix keys of a
  character (`"` is SHIFT+2, `:` `;` `=` `+` `-` `*` `@` have no SHIFT
  whichever Shift the host needed, the backslash, bar, tilde, braces,
  backtick and non-ASCII letters have no C64 key and are dropped). The keys are queued in `Session.Tap` and worked off
  on the session goroutine: each chord is down for 2 frames (the KERNAL
  scans once a frame) and up for 1, so nothing is lost or doubled, up to 64
  waiting. The host Shift does not press SHIFT in this mode; the special
  keys (Return, Backspace, Home, cursor keys, F1 to F8, Esc, Tab, Space,
  Page Up) stay positional, and a host Shift adds SHIFT to them (Shift+Home
  is CLR). C= with a character key is positional too (C=+1 swaps the colour).
  C= is Ctrl on macOS and Alt on Windows and Linux (`emuCommodoreFor`); CTRL is Tab everywhere. A Ctrl+Alt event on Windows and Linux is AltGr, not C=: `emuAltGr` drops it so the typed character is not blocked by a held C= (and Ctrl+Alt chords never reach the C64).

Measured on an M2 (`PAGEZERO_EMU_CPU=1 go test -run CPU ./internal/emu`):
the booted BASIC running a POKE loop at 100 % speed with reSIDfp takes about
16 % of one core (50.0 fps); warp runs about 340 fps (6.7x); paused 0.01 %.

The renderer matches VICE 3.x screenshots of three synthetic programs (text,
a raster bar, an expanded sprite) to the pixel but for 8 pixels of a raster
bar edge, one row lower (our first row is raster line 15, VICE's 16)
(`PAGEZERO_VICE_TESTS=1 go test -run VICECompare ./internal/emu`).

## NTSC

The built-in machine is a PAL C64 or an NTSC one (6567R8). The VIC-II timing
is `vicii.TimingFor(vicii.NTSC)` of the timing model the Frame X-ray already
had: 65 cycles on 263 lines, the sprite p-access of sprite 0 in cycle 59, the
vertical compare in cycle 65, the same border comparators.

- Core: `c64emu.Config.Standard` (zero value PAL); `Machine.Timing` gives the
  table. Frames are 17095 cycles, the CPU clock is 1022727 Hz, the CIAs' TOD
  gets 60 Hz pulses (PAL: 50 Hz). `Machine.SetStandard` switches the chip at
  the next `Reset`, like swapping a real C64; a Video or Audio that
  implements `c64emu.StandardSetter` is told there, before the SID's reset.
- The KERNAL's own check works as on a real machine: it sets the raster
  compare to line 311, which an NTSC VIC never reaches, so `$02A6` is 0 and
  the KERNAL programs CIA 1 timer A with $4295 for its 60 Hz IRQ (tested with
  the real ROMs of VICE: `TestRealKernalDetectsNTSC`).
- Session: `emu.Config.Standard`, `Session.SetStandard` (at the next reset),
  `Session.NTSC`, `Session.Lines`, `Session.Size` (384 x 232 on NTSC, lines
  31 to 262; 384 x 272 on PAL). The pace is `FrameDurationOf(timing)`:
  16.715 ms, 59.826 Hz. reSIDfp is clocked at 1022727 Hz (`SetSampling`
  again when a reset switches the standard). The frame loop stays
  allocation-free (tested on NTSC too); the frame buffers keep the PAL size.
- Setting: the existing `[emulator] video` ("pal" or "ntsc"), the PAL/NTSC
  choice VICE starts with, used by the X-ray, the music tools and the
  debugger's raster estimates too. Its dialog row moved to the Run category
  as "Video standard". The panel passes it when it makes the machine; a
  change (dialog or toolbar machine menu) is handed to a running machine,
  which takes it at its next reset (Reset, Build and Run, Debug), so a
  running program is never cut off and nothing has to ask. This is simpler
  than restarting after a question and matches how VICE takes the setting
  at its next start; the SID model, which a running chip can take at once,
  still switches at once.
- Debugger: Run to Raster Line accepts 0 to 262 on NTSC; the raster position
  and the cycle counts of a stop come from the machine, so they follow the
  chip.

Not done: NTSC colours (the Pepto PAL palette is used), the NTSC picture was
not compared with VICE screenshots, the old 6567R56A (64 cycles, 262 lines).
Sprite X positions on NTSC are a linear map over the 520 pixels of a line
(`Renderer.sprites`); the 6567R8's real mapping in the right border is not
linear, so sprites there may be some pixels off until a VICE comparison of
a sprite moved through the right border is added (audit 64A, R64A-R3).

## Debugger on the built-in machine (`internal/emu/debug.go`)

Stage 1 item 4 is in place. `emu.Attach(ctx, sess, DebugOptions)` gives an
`*emu.Debugger`, which is the IDE's `DebugSession` and its `Session` at
once; the controller takes it through `Job.Builtin` (the UI owns the
machine, so `internal/ide` does not import the emulator). There is no
monitor protocol: the debugger drives the machine's hooks.

- Threading: every command is a closure queued with `Session.Do` and
  waited for (with the call timeout). The hooks (`OnExec`, `OnAccess`) run on
  the session's goroutine and read bitmaps of the 64 K addresses that only
  that goroutine writes; a hit looks at the points under the debugger's
  mutex. A hook that stops returns true, the machine ends the frame early
  (`StopExec`, `StopAccess`), the session marks itself held and the
  debugger publishes the stop from its goroutine. A held session blocks on
  its channel like a paused one: no CPU, no timer. Events go out through a
  queue that never blocks the machine. No goroutine touches UI state.
- The hooks are in only while something needs them (points, a goal, the
  interrupt stops, the wait for the start); none allocates until a point is
  hit, so the frame loop stays allocation-free (tested).
- Run control: Continue, Pause (between frames), Step Into (`RunCycles(1)`:
  one instruction, or the interrupt sequence that is due; a trapped KERNAL
  entry such as LOAD at $F4A5 is one step that ends at the return address,
  and it costs the 6 cycles of an RTS, so a LOAD of the virtual drive takes
  no other time; a breakpoint on such an entry stops before the trap runs), Step Over (a
  JSR runs to its return with the stack back), Step Out (an RTS or RTI
  that leaves the stack above where it was), line steps through
  `debugger.Step` with a JSR run capped at 50 frames and then a run to the
  next line start, Run to Cursor, Run to Raster Line (it stops at the
  first instruction start on or after the line, so a line with no
  instruction start on it is not skipped to the next frame), Step Frame. The first
  instruction of a run does not hit its own breakpoint. Any stop ends the
  goal.
- Points: execution breakpoints by address or line (all addresses of a
  line), conditions in VICE's expression grammar compiled once by a
  hand-written linear parser (`cond.go`), ignore counts, logpoints
  (`debugger.FormatLog`); load, store and exec watchpoints on ranges,
  stopping after the accessing instruction with `Stop.Access`. An
  instruction's own fetch bytes and the dummy read after them are not
  loads; a read-modify-write is one hit. Watchpoints wait for the start
  address like in VICE. A store watchpoint sees the bytes a LOAD of the
  virtual drive writes; it stops once the trap has served the call, at the
  return address, with the trap's entry ($F4A5) as `Access.PC`.
- Stops: breakpoint, watchpoint, step, run to, raster, pause, program
  start, IRQ and NMI (from `Machine.Entered`), BRK (with the BRK's
  address), JAM; each with the registers, the processor port, the raster
  position, the source line and the exact cycle count since the last stop.
- Memory: the banks `cpu` (as the CPU sees it, no side effects), `ram`,
  `rom` and `io`, read in pages with changed bytes marked against earlier
  stops; writes as the CPU writes (the ROM is refused). Registers A, X, Y,
  SP, PC, P and the port can be written. `WithHalted` runs on the machine's
  goroutine (Apply Changes). The call stack uses `debugger.WalkCallStack`,
  shared with the VICE session.
- Off with a reason (`debugger.ErrNotBuiltin`, also `ErrUnsupported`; the
  UI disables the commands with "Only VICE has this"): rewind, snapshots,
  the execution history, the profiler and coverage, the VIC frame capture
  and the timeline, function timing, write counts, drive debugging (no
  1541 CPU) and BASIC debugging. A BASIC program, an extension, a guest
  language or a non-PRG output is refused by the controller, or sent to
  VICE when Debug follows the run target.

## Budgets

- Idle CPU stays at the budget when the emulator is stopped or paused; no
  goroutine or timer runs then.
- Running at 100 % speed should take well under one core on the reference
  Mac; warp runs as fast as it can.
- The binary stays under 40 MB.

## Accuracy checks

The existing VICE comparison tests (`internal/vicii/vice_test.go`) stay the
reference for timing. Stage 1 adds screen comparisons against VICE screenshots
of small synthetic programs (run only with `PAGEZERO_VICE_TESTS=1`) and
golden-image tests of the renderer built from synthetic memory.
