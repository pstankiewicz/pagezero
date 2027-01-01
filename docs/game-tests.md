# Recorded-input game tests

A game test replays a recorded play session in VICE, frame by frame, and
checks memory, the screen and the registers at given frames. It is a text file
`tests/NAME.gametest.toml` in the project. `Build > Run 6502 Tests`
(Ctrl+Shift+T, Cmd+U on a Mac) replays every such file after the 6502 unit
tests and lists one row per test in the Problems panel: a pass is an info row;
a failure is one error row per failed assertion with the frame, the value
found and the value expected. There is no `pagezero` command line subcommand
for them, but the MCP tool `game_test` (manual section 3.5) runs the same
files with the same replay code, caps and results: it builds the target,
replays every `tests/*.gametest.toml` (or those whose name contains
`pattern`) and returns per file the frames, the assertions and each failure
(frame, what, got, want). A program must not be running (call `stop`
first), and an agent can write a test file with `write_file`.

## Recording

- `Build > Record Game Test` builds the project first, as Run does, and when
  the build succeeds starts the program in a VICE window (C64 projects, PRG
  output). A failed build, another machine or an output that is not a PRG is
  reported in the status bar and nothing is recorded. A VICE the IDE is running
  (a run kept for reuse, a debug session) is stopped first: the recording needs
  an emulator of its own. Play with the joystick (the keys or the controller
  set up in VICE) and the keyboard. The boot to the BASIC prompt runs in warp,
  so the program shows within about a second; the play runs at the machine's
  real speed. VICE runs without sound (see below).
- `Build > Add Screen Assertion to Recording` adds an assertion on the text now
  on the screen at the next frame.
- While recording, the toolbar shows a red `Stop Recording` button and an `Add
  assertion` button (the same as the two Build menu commands); the toolbar
  appears for the recording even when it is hidden.
- `Build > Stop Recording` writes `tests/play.gametest.toml` (`play-2` and so
  on when taken), with an assertion on the final screen, says the path in the
  status bar and opens it. Add
  assertions on memory by hand.

## File format

```toml
name = "walk"          # optional
entry = "$080d"        # optional; default: the address after SYS in the BASIC line;
                       # "basic": load as LOAD does and type RUN (default for a
                       # BASIC program without a SYS line)
snapshot = ""          # optional VICE snapshot inside the project, instead of a boot
video = "pal"          # optional
frames = 60            # optional; default: the last event or assertion
max_frames = 600       # optional limit for this test, 1 to 216000; default: the settings value (60000)

[[input]]              # joystick state, kept until the next event of that port
frame = 5
joy2 = "left+fire"     # up down left right fire, "none"

[[input]]
frame = 9
type = "go\r"          # typed into the KERNAL keyboard buffer

[[input]]
frame = 20
drive8 = "off"         # or "on": switch drive 8 off/on here (a load that breaks off)

[[assert]]
frame = 25
mem = "$0002"          # address
eq = "15 5"            # expected bytes ($hex, 0xhex or decimal)

[[assert]]
frame = 500
mem = "rendered_frames"  # a label of the build instead of an address
size = 2                 # little-endian number of 1, 2 or 4 bytes
between = [125, 170]     # one of eq, ne, ge, le, between

[[poke]]                 # written at the frame, before its assertions
frame = 10
mem = "lives"            # address or label
bytes = [3]

[[read]]                 # returned in the MCP result, not compared
frame = 330
mem = "$0345"            # address or label
length = 2               # bytes (default 1); 2 bytes also give the word value

[[screenshot]]           # saves a PNG of the screen (320x200, no border) at the frame
frame = 330
path = "build/shots/lives.png"  # optional; below build/, ends in .png;
                                # default build/gametest/NAME-fFRAME.png (NAME: see below)

[[assert]]
frame = 25
screen = "game over"   # text on the screen (case does not matter); read where $DD00/$D018 put the screen

[[assert]]
frame = 25
reg = "A"              # A X Y SP PC
eq = "$05"

[[assert]]
frame = 25
pc = "$0900-$09ff"     # the PC must be in the range
```

Frames are in order. CRLF is accepted. Unknown keys are errors.

The frame limit of a test is one rule. A file with `max_frames = N` at the top
(1 to 216000, one hour of NTSC; a 30 minute soak is 90225 frames on PAL and
107687 on NTSC, so `max_frames = 110000` covers both) runs up to N frames, and
no setting changes that. Without the key the limit is the settings value
(`[gametest] max_frames`, default 60000, 20 minutes of PAL play), at most
216000: a lower value shortens such tests, a higher one lets them run longer.
A test that goes past its limit is refused with a message that names the key. A replay runs in warp and keeps only the events of
the file, so the ceiling bounds the run time: MCP `game_test` allows 5 ms for
each frame past 60000 on top of its 10 minutes (at most one hour in all).

A `[[screenshot]]` step saves the display (the 320x200 window without the
border, in the C64 colours) as a PNG when the replay reaches its frame, after the
assertions of that frame. `path` is optional: a path below `build/` that ends
in `.png` (`/` or `\` between folders; no `..`, drive letters or links that leave
the project), else `build/gametest/NAME-fFRAME.png`, where NAME is the path of the test file
in the project without `.gametest.toml`, folders joined by `--` and other
odd characters turned into `_` (`tests/a/lives.gametest.toml` gives
`tests--a--lives`), so files in different folders do not share names. Two steps
that end up at the same file are refused before the replay starts. MCP `game_test` lists the
saved files per test as `screenshots` (`frame`, `path`); the IDE adds an
information row for each to Problems. At most 100 steps a file; C64 only.

Caps (settings,
section `[gametest]`): `max_frames` (default 60000, at most 216000; the limit of a test without its
own `max_frames`; a larger value in an old settings file is lowered to 216000) and
`max_file_kb` (default 512, at most 8192); at most 20000 inputs and 20000
assertions per file.

At frame N: the assertions of N look at the state at the boundary, then the
inputs of N are applied and take effect during frame N. Frame 0 is the program's
entry point; a frame boundary is the first instruction on raster line 0.

## Pure BASIC programs

A program that loads at $0801 and has no `SYS` line (a BASIC program, or a
structured BASIC one) is started the way a user starts it, with `entry =
"basic"` or just no `entry`:

1. VICE is reset and runs to the BASIC prompt (as for every test).
2. The program is put in RAM at its load address, and the BASIC pointers
   are set as LOAD leaves them: the start of BASIC ($2B/$2C) to $0801, and
   the end of the program to VARTAB ($2D/$2E), ARYTAB ($2F/$30), STREND
   ($31/$32) and the loader's end address ($AE/$AF).
3. `RUN` and return are put in the keyboard buffer. That stop, with `RUN`
   waiting in the buffer, is frame 0: assertions of frame 0 see the screen
   with the BASIC prompt, and the program starts to run during frame 1
   (BASIC reads the buffer from the KERNAL's IRQ, so statements start
   executing after the first frame or two; allow for that, and prefer
   assertions at a frame well after it). For a program with a `SYS` line
   (or any `entry` address) frame 0 stays the program's entry point.

A test that needs a joystick or typed input at a given frame works as for any
other program (`type` goes through the keyboard buffer, which BASIC `GET` and
`INPUT` read; a BASIC program cannot read joystick ports except by `PEEK`).
The C64 only; a program that loads elsewhere than $0801 still needs an
`entry` address.

`entry = "$a480"` (the BASIC main loop) is not a way to start BASIC: measured
in VICE 3.10, the typed `run` is not echoed, the screen shows a second `READY.`
and nothing runs. The player stops at a frame boundary while the KERNAL's
screen editor is waiting for a line at the prompt, with its input state and
its stack; a jump to $A480 lands a second BASIC main loop on top of that
wait, a state no real machine is in (the cause is inferred from that
behaviour, not traced). The BASIC mode instead puts RUN in the keyboard buffer
and lets the machine take it from the prompt.

## How it works (measured with VICE 3.10)

- The binary monitor has no joystick command (0x74 is refused) and the text
  monitor's `jpdb` does not reach the program. The joystick is therefore set
  through CIA 1: the low five bits of the data direction register ($DC02 for
  port 2, $DC03 for port 1) are set to output and the active-low state is
  written to $DC00 or $DC01. VICE returns `(latch | ~direction) & pins`, so
  the program reads what was written. It is written at every frame boundary and
  again at the end of the KERNAL IRQ ($EA81), because the keyboard scan
  overwrites $DC00 once per jiffy. Verified in real VICE with a game that keeps
  the KERNAL IRQ running.
- Recording reads the real pins: it sets the direction registers to input for
  one read and restores them. Cost: 4 monitor round trips per frame, plus one
  to read the keyboard buffer; a 50 frame recording took about 130 ms in warp
  (about 2.5 ms a frame). VICE does not regulate its speed after a monitor
  stop, so the recorder paces the frames to the machine's real rate (PAL
  19.95 ms, NTSC 16.72 ms a frame); without it a game ran about three times
  too fast.
- Sound: every monitor stop suspends VICE's sound device and every resume
  starts it again. With the sound on that took about 38 ms a stop on macOS
  (VICE 3.10, Core Audio): the boot to the BASIC prompt took 9.5 s, with a
  black window, and a recording ran at 13 frames a second. With the sound off
  the boot takes 0.5 s. So recordings and replays always run VICE without
  sound, whatever `[emulator] sound` says.
- Keys: only the KERNAL keyboard buffer is replayed (`KeyboardFeed`); on
  record, characters that appear in the buffer are noted (keys the feed
  refuses, such as cursor and function keys, are dropped; keys consumed in the
  same frame are missed). A program that scans the key matrix itself cannot be
  driven by keys; use the joystick.
- Frame boundary: an execute checkpoint over $0000-$FFFF with the condition
  `RL == $0`, in two phases (leave line 0, reach line 0). About 2.5 ms a frame
  in warp.
- Determinism: VICE's autostart is not cycle exact between runs (the jiffy
  clock at the program start differed by up to 8). So the player does a power
  cycle, runs frames until the BASIC prompt shows, writes the program into RAM
  and sets the PC to the entry point. 12 replays gave identical memory traces.

## Limits

- C64 only; programs must lie in RAM below $D000; a program that loads at
  $0801 starts with its BASIC SYS line or with RUN (see above); any other
  must give `entry`.
- A read of $DC00/$DC01 between the keyboard scan and $EA81 inside the KERNAL
  IRQ sees the scan's value (a window of a few cycles per jiffy).
- Programs that change DDRA/DDRB or read both keyboard and joystick port 1
  see the injected latch (port 1 joystick shows as keys, as on hardware).
- Snapshots (`snapshot`) are VICE files; the path must stay inside the project.
- While a test runs, VICE shows its window; a running VICE of the IDE has to
  be stopped first (Record Game Test stops it itself).
- No sound while recording or replaying (see Sound above).
