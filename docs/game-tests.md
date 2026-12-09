# Recorded-input game tests (design notes, work in progress)

Status: design only. No recorder, player or runner code exists yet.

## Measured with VICE 3.10 (binary monitor)

- The binary monitor has no joystick command. Command 0x74 is refused
  ("unknown command", code 0x83).
- The text monitor has `jpdb <port> <value>` ("simulated joyport output
  value"; ports 0 to 2 are legal). It has no effect on what the program reads
  from $DC00 or $DC01 (tested with CIA1 DDRA both $00 and $FF). It is not an
  input path.
- `KeyboardFeed` only fills the KERNAL keyboard buffer. It cannot press a
  key in the matrix.
- Autostart of a PRG without `-autostart-warp` needs more than 2 emulated
  seconds before the program runs; use `WarpUntilStart` in tests.

## Chosen approach (not yet verified)

- Joystick replay by writing the CIA1 latch at each frame boundary: set
  DDRA bits 0 to 4 (port 2) and/or DDRB bits 0 to 4 (port 1) to output and
  write the active-low value to PRA/PRB, so a read returns the latch
  (VICE reads `(PRA | ~DDRA) & external`). The KERNAL keyboard scan rewrites
  PRA once per IRQ; re-apply the value at the end of the KERNAL IRQ
  (exec checkpoint at $EA81) for programs that keep it.
- Joystick recording: at each frame stop set DDRA/DDRB to 0, read
  $DC00/$DC01 with side effects (these are the external pins), restore.
- Keys: replayed through `KeyboardFeed` only (KERNAL buffer); programs that
  scan the matrix themselves cannot be driven by keys.
- Frame boundary: execute checkpoint over $0000-$FFFF with condition
  `RL == 0` (two-phase as in `debugger.Session.RunToRaster`). Cost not
  measured yet.
- Frame 0: first frame boundary after the program entry point.
- Test file: `tests/<name>.gametest.toml`, runs from Run 6502 Tests.
