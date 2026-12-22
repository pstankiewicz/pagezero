# Built-in C64 emulator

Status: stage 1 in progress (2026-12-22).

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

Not in stage 1: true 1541 emulation, tape, cartridges, REU, NTSC output
polish, light pen, the C128/Plus4/VIC-20 machines.

## Machine core (`internal/c64emu`)

Stage 1 item 1 is in place. The package has no GUI and no goroutine; the
caller runs it.

- `New(Config{ROMs, Video, Audio})`, `Reset`, `RunFrame` (one PAL frame,
  312 x 63 cycles) and `RunCycles(n)`; both return a `StopReason` (a hook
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
  `LOAD"$",8` gives the directory as a BASIC program, SAVE writes to the
  folder or into the image in memory (`@0:` replaces). OPEN, the command
  channel, the "SEARCHING FOR" and "LOADING" messages and fast loaders are
  not there.

Not in the core yet: the debugger wiring, the drive status through the
command channel, sound and pixels (they come through the interfaces), NTSC.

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
