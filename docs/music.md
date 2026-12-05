# Music in the project

Music in the project, the sound effects editor, the external trackers and the
SID registers of a stopped program (spec, "Music and SID"). The SID engine
and its player panel are in `docs/sid.md`. Code: `internal/music`,
`internal/sfx`, `internal/ui/music*.go`, `internal/ide/sidregs.go`.

Nothing here runs at startup. The Music panel reads tunes only while it is
shown. External programs (sidreloc, the trackers, their exporters) are started
only by a command of the user, from the paths in the user's settings, with no
shell; a project file never names a program.

## Tunes of a project

A project lists its tunes in `pagezero.toml`:

```toml
[[music]]
name = "title"                # default: the file name without its extension
file = "music/title.sid"      # the tune (PSID or RSID with machine code)
song = "music/title.sng"      # optional: the tracker's own file
tracker = "goattracker"       # goattracker, sidwizard or cheesecutter
```

`name`, `file`, `song` are validated like every project path (inside the
folder, no `..`, no drive letters); `tracker` is an ID; at most 64 entries;
`song` needs `tracker` and the right extension (`.sng`, `.swm`, `.ct`). A key
that names a program (`exe`, `command`, ...) is the usual "a project cannot
choose programs" error. The tune file may not exist yet when a tracker makes it.

Music menu > Add Tune to Project (key `A` in the panel) takes the `.sid`
selected in the explorer, or asks for a path. A file outside the project is
copied to `music/` (never over an existing file, `-2` is added to the name), a
BASIC or MUS tune is refused with its own message, and the entry is appended
to `pagezero.toml` with the text before it left as it was (the new file must
load as a valid project, or nothing is written).

The tune is a segment of the memory map (kind music, with init and play in its
tooltip) even before it is included in a source, and the same range is not
shown twice when a source includes the file. The Music panel checks the
selected tune against the other tunes, the target segments of the project
file, the segments of the last memory map and the reserved regions of the
machine (zero page, stack, system), and says when it lies under a ROM at
power on. Where there is room it names the first free page.

## Include lines and player code

`I` (Music > Insert Tune Include at Caret) writes the lines that put the tune
at its load address and skip the header of the file; `P` writes the code that
calls init and play from a raster interrupt (line 250, KERNAL vector `$0314`,
exit through `$EA81`). The language follows the target that builds the shown
file (`zpasm`, `acme`: ACME; `64tass`; `kickass`; `ca65`), or the file
extension (`.c`: cc65, `.p8`: Prog8). DASM cannot skip a header and gets a
message. The program size is given explicitly, so a version 5 file with its
embedded song length table includes only the program.

| Language | Include |
| --- | --- |
| ACME, zpasm | `* = $1000` and `!binary "x.sid",size,skip` |
| 64tass, zpasm | `* = $1000` and `.binary "x.sid",skip,size` |
| KickAss | `*=$1000` and `.import binary "x.sid",skip,size` |
| ca65 | segment `MUSIC` (the linker puts it at the load address; the line to add to the configuration is in the comment) and `.incbin "x.sid",skip,size` |
| Prog8 | block `music $1000` with `%option force_output` and `%asmbinary` |
| cc65 (C) | the data is the ca65 form above in a `.s` file; the C file has the calls |

A tune that is timed by CIA 1, one with several SID chips and one with no
play routine get a comment in the player code that says so.

Checked by tests (`go test ./internal/music`, with `PAGEZERO_REAL_TOOLS=1`):
the output of zpasm in both dialects, real ACME, real 64tass, KickAssembler
5.25 (with Java), ca65 and ld65 holds the tune bytes at the load address and
the player at its place; the cc65 code compiles with `cl65 -t c64`; the Prog8
code compiles with prog8c 12.3.5 and the tune is in the program.

The player code was also run in a real VICE 3.10 (`x64sc -sounddev dummy`,
binary monitor on 127.0.0.1; opt-in, `PAGEZERO_VICE_TESTS=1 go test
./internal/music -run RealVICE`, with `PAGEZERO_KICKASS_JAR`,
`PAGEZERO_PROG8C_JAR` and Java for those two). For zpasm ACME, zpasm 64tass,
real ACME, real 64tass, KickAssembler, ca65, cc65 C and Prog8 the program is
autostarted, a breakpoint sits on the tune's play routine, and over eight
stops the test checks that init got the song number minus one, that the SID
register the test tune writes ($D401, read back through the monitor) grows by
exactly one per stop (one play call per frame, as the model says), and that
two stops are one PAL frame apart (19656 cycles, within 40, from the cycle
counter of the text monitor). All eight pass.

## Relocation

`R` (Music > Relocate Tune with sidreloc) runs sidreloc on the selected tune
to the first free page, writes `music/<name>-<page>00.sid` and then asks
whether the project should use the new file (the entry is changed in
`pagezero.toml`, the old file stays). The program is `tools.sidreloc` in the
user settings, else `sidreloc` in PATH; if it is not found the panel says how
to set it. The result must be a tune that loads at the page, or it is
discarded; an existing file is never overwritten. The command line is
`sidreloc -p <page in hex> in out`.

**Verified with the real sidreloc 1.0** (Linus Akesson, MIT; source from
`hd0.linusakesson.net/files/sidreloc-1.0.tgz`, sha256
`8ca55fb4886bda2a499f837e2f9ffd0a4b7217ee7bb1907ceed9e87ef6157bf6`, built
with `make` on macOS arm64, no changes), against its manual page. `-p` takes
the first page in hex, the arguments are `input.sid output.sid`. A synthetic
tune with a table and a zero page counter was relocated from `$1000` to
`$2000` and to `$4A00`, and the relocated tune was played in the engine for 64
frames with the same register writes in every frame as the original. The
exit status matters: 0 is success, 1 to 13 are failures (the manual lists
them, PageZero shows the reason), and **32, 64 and 96 are successes with
warnings** (writes outside the loading range, mismatching pitches or pulse
widths). The first version treated any non-zero status as a failure; that was
wrong and is fixed. A tune that writes to `$0340` is such a case: the output
has "Warning: Write out of bounds at address $0340-$0341" and the file is
good. Opt-in test: `PAGEZERO_SIDRELOC=/path/sidreloc go test ./internal/music
-run RealSidreloc -v`.

## Trackers

```toml
[trackers.goattracker]
program = "/opt/goattracker2/goattrk2"
exporter = "/opt/goattracker2/gt2reloc"
export_args = ["{song}", "{out}"]       # optional for GoatTracker, see below
```

| Tracker | Started as | Exporter |
| --- | --- | --- |
| GoatTracker 2 | `goattrk2 song.sng` (built as `goattrk2`, `goattracker` in some packages) | `gt2reloc song.sng out.sid` (its relocating packer; the default `export_args`: `{song} {out}`) |
| SID-Wizard | none: see below | none: export from inside the tracker (SID-Maker) to the tune file |
| CheeseCutter | `ccutter song.ct` | `ct2util sid song.ct -o out.sid` (the default `export_args`: `sid {song} -o {out}`; set `exporter` to `ct2util`) |

The exporter runs in the song's folder and gets paths relative to it when
that is shorter. This matters: gt2reloc 2.77 copies its two file name
arguments into buffers of 60 bytes without a check and crashes on a long
absolute path (found with the real program, exit status 133). Keep song file
names under 60 characters.

`T` starts the tracker of the selected tune with its song file. There is no
file watcher library in the project and no polling: the song and the tune
files are looked at when the window is activated and when the tracker ends.
When the tune file changed (the user exported from the tracker) PageZero
rebuilds. When only the song changed: in a **trusted folder** (File > Trust
Project Folder) with an exporter set up the exporter runs by itself and the
project is rebuilt; in any other folder the panel says so and `E` runs it.
The exporter writes into a temporary file that must be a valid tune before it
replaces the tune file. The messages for a missing tracker, exporter or
export arguments are localized.

**Verification.** Starting, the save check, the trust rule, a failed or
garbage export that leaves the old tune alone and the localized "not set up"
messages are tested with fake programs (the test binary and shell scripts).
The real programs, from their official sources (downloaded into a scratch
folder, nothing installed):

- **GoatTracker 2.77** (SourceForge `GoatTracker_2.77.zip`): `gt2reloc` runs
  as `gt2reloc song.sng out.sid` (its usage text and `readme.txt` section
  4.4; the output extension chooses PRG, BIN or SID). The 2.77 source needs
  SDL 1.2, which macOS here does not have (`SDL/SDL.h` not found; with SDL 2
  `gsound.c` fails on `SDL_SetTimer`, `gconsole.c` on `SDL_WM_SetIcon`), so
  the editor `goattrk2` was not built. `gt2reloc` links the whole user
  interface but does not use it: it was built from the 2.77 source with the
  objects that compile and a file of empty stubs for the interface functions.
  Run through `Export` on the example song `unleash.sng`, it made a valid
  PlaySID file (load `$1000`, init `$1000`, play `$1003`) that the engine
  plays with 1246 SID writes in 100 frames. Opt-in:
  `PAGEZERO_GT2RELOC=... PAGEZERO_GT_SONG=song.sng go test ./internal/music
  -run RealGT2 -v`. The editor's command line (`goattrk2 [songname]
  [options]`) is from its manual page, not run.
- **SID-Wizard 1.7** (SourceForge `SID-Wizard-1.7.zip`): it is a C64 program
  (`x64 SID-Wizard-1.7.prg` is its desktop file's command), so there is no
  PC executable to start with a song. It has **no command-line exporter**:
  the SID export is the C64 program SID-Maker, run inside VICE. Its
  `SWMconvert <input> [output]` converts XM and MIDI files, .prg and .P00,
  .S00 to .sid and .swm to .sws, not a song to a .sid, and it waits for a key
  at the end, so it cannot run unattended; it builds on macOS only with
  `-std=gnu89`. To use SID-Wizard from PageZero, set `program` to a wrapper
  script of your own that starts VICE with the tracker, and export to the
  tune file from SID-Maker; PageZero rebuilds when the file changes. This is
  read from the README, the manual (section IV) and `SWMconvert.c`.
- **CheeseCutter 2.10** (GitHub tag `v2.10`, source archive): the exporter is
  `ct2util` (`ct2util sid song.ct -o out.sid`, also `prg`, `-r` relocation,
  `-d` default subtune, `-s` single subtune, `-zp`), from `doc/ct2util.1` and
  `src/ct2util.d`; the tracker is `ccutter [OPTION]... [FILE]` (`src/main.d`,
  not built: it needs SDL 2 and was not needed). **`ct2util` was built and
  run for real.** The D compiler is LDC 1.43.0 (the official ldc-developers
  release `ldc2-1.43.0-osx-arm64.tar.xz`, sha256
  `5e332349c784d4e0b1c4622284803880f89d97ef1ef97c6b25aa4d6b094c5fed`, which
  is the digest GitHub publishes for the asset), unpacked in a scratch folder,
  not installed; `make DC=<path>/ldc2 ct2util` builds it on macOS arm64 with no
  changes. Run through `Export` with the default arguments on three songs of
  the distribution's `tunes/` folder, it made valid PSID files that our
  engine plays: "cheesecat's groove" (load `$1000`, init `$1000`, play
  `$1003`, 2354 SID writes in 100 frames), "swingcat" (4791) and "Future
  Cowboy" (2157). So the default `export_args` `sid {song} -o {out}` is
  verified. The first version of PageZero wrongly said CheeseCutter had no
  exporter. Opt-in test: `PAGEZERO_CT2UTIL=<path>/ct2util
  PAGEZERO_CT_SONG=<song.ct> go test ./internal/music -run RealCT2 -v`.

## Sound effects

The editor is the Effects tab of the Music panel (Music > Toggle Sound
Effects Editor). The effects are in `music/effects.sfx`, a TOML file:

```toml
format = "pagezero-sfx 1"

[[effect]]
name = "laser"            # lower case letters, digits, "_"; at most 24
voice = 3                 # 1 to 3
note = 60                 # 0 to 95, C-0 is 0, A-4 (440 Hz) is 57
length = 16               # frames in all, 1 to 255, the release included
gate = 4                  # frames the gate is on, 1 to length
waveform = "pulse"        # tri, saw, pulse, noise, sync, ring, joined with "+"
wave_steps = [ { frame = 2, waveform = "noise" } ]
adsr = [0, 6, 0, 4]
pulse = { width = 2048, speed = 0, min = 256, max = 3840 }  # moves by speed a frame, bounces at min and max
filter = { mode = "lp", resonance = 0, cutoff = 1024, speed = 0 }  # no filter without this key
arpeggio = { speed = 1, steps = [0, 4, 7] }   # semitones, up to 8, `speed` frames each
slide = 0                 # frequency units a frame
volume = 15
```

The file is at most 256 KB with at most 64 effects; unknown keys, a wrong
format line, values out of range and duplicate names are errors, each with a
localized message. CRLF files are read; the editor writes LF (CRLF in a CRLF
project).

Keys in the tab: Up and Down choose a field, Left and Right change it (Shift:
ten times), Enter acts, Delete removes a waveform or arpeggio step, Space plays,
`S` saves, `G` writes the export, `N` new, `D` copy, `X` delete, `[` and `]`
choose the effect, Tab goes to the tunes. The graphs show the frequency, pulse
width and filter cutoff a frame at a time (the player's own values), the gate
below them, and the frame being played.

**One model for all.** `sfx.Render` turns an effect into the register writes
of each frame; only the registers that changed are written, the control
register last. The editor shows it, the audition plays it and the exports
carry it: the data of an export is that list (a count of writes and a
register code and value for each, per frame), and the players only replay it,
so they cannot differ from the editor.

**Audition.** Space builds a PSID that is the exported assembler player and
the effect (assembled with zpasm), runs it in the SID engine and sends the audio to the
output. The audio device is opened for that and closed when the effect has
ended (or Space is pressed again); nothing runs while the editor is idle.

**Export** (Music > Export Sound Effects Player, or `G`) writes
`music/sfx_player.<ext>`: `.asm` (ACME, 64tass or KickAss syntax, chosen with
the "export as" field), `.s` (ca65), `.c` (cc65) or `.bas` (BASIC with
`POKE`). A file with that name that PageZero did not write is never
overwritten. The player has three entry points: `sfx_init`, `sfx_play`
(X = effect number, or `SFX_ID_<NAME>`) and `sfx_tick` once per frame (the
C functions are `sfx_init()`, `sfx_play(n)`, `sfx_tick()` and take
`SFX_POKE(reg, value)` as a macro to replace; the BASIC program has the
subroutine at line 900 with X the effect, one `WAIT` for the raster per
frame). Three effects, one per voice, can play at once. The player is about
160 bytes (code and variables) and uses two zero page bytes (`SFX_ZP`, default `$FB`).

**Verification** (`go test ./internal/sfx`, with `PAGEZERO_REAL_TOOLS=1` and
`PAGEZERO_VICE_TESTS=1` for the second group): the register writes of every
frame of three effects (arpeggio, pulse bounce, slide, filter, waveform
change, gate) from the player were compared with `Render` in the SID engine,
for the zpasm output in the ACME and 64tass dialects, for real ACME, 64tass,
KickAssembler and ca65, and for two effects at once. The C player was
compiled with the host C compiler with `SFX_POKE` replaced by a function that
prints, run, and compared frame by frame; it also compiles with `cl65`. The BASIC
program was tokenized with the built-in tokenizer and run on the real BASIC
and KERNAL ROMs of the local VICE in the engine; the writes are compared as an
ordered list because BASIC may need more than a frame for a tick. Not run: the
exports in VICE itself, and on a real C64.

## Music debugging

The SID tab of the debug dock (Debug dock > SID) shows, at a stop, the
registers of the chips of the project's tunes (`$D400`, and the extra
addresses their headers name, at most four) decoded like the I/O tab
(`internal/c64/io`): frequency in Hz, pulse width, waveform, gate, sync, ring,
test, ADSR, filter cutoff, resonance, routing, mode, volume, with the
registers that changed since the last stop in the accent colour. The SID
registers cannot be read from a real chip; VICE's monitor returns the value
last written, which was checked against VICE 3.10
(`PAGEZERO_VICE_TESTS=1 go test ./internal/debugger -run RealSID`). Extra
chips need VICE to be started with them; PageZero does that itself, see
"SID chips in a run" below. A real VICE 3.10 started with `-sidextra 2
-sid2address 0xd420 -sid3address 0xd440` and a program that writes different
registers to `$D400`, `$D420` and `$D440` gives three chips with the right
values through `Debug.Fetch` (`PAGEZERO_VICE_TESTS=1 go test ./internal/ide
-run RealSIDChips`).

## SID chips in a run

Every run and debug session starts VICE (`x64sc`) with the SID chips the
project needs: `-sidextra N -sid2address 0x... -sid3address 0x...`. They come
from two places, in this order, each address once:

1. `sid_chips` in `pagezero.toml`, a list of addresses at the top of the file
   (before the first table), for programs that drive more than one chip
   themselves:

   ```toml
   sid_chips = [0xD420, 0xDE00]
   ```

2. The extra chips in the headers of the project's `[[music]]` tunes (PSID
   version 3 and later: second and third chip, version 5: up to 15). A tune
   file that does not exist yet adds none.

The project holds addresses only; a `sid_chips` entry that is not a number
is a project error, and keys such as `sid_args` do not exist (a project
cannot pass options or programs to VICE, as everywhere).

The rules are VICE's own, taken from the output of `x64sc -help` for VICE 3.10
(a test compares them with the installed `x64sc` when
`PAGEZERO_VICE_TESTS=1`): at most 3 extra chips (`-sidextra <amount>
(0..3)`), each a multiple of `$20` from `$D420` to `$D7E0` or from `$DE00` to
`$DFE0`; `$D400` is the first chip and is not listed. `-help` also names
`-sid5address` to `-sid8address`, but `-sidextra` stops at 3, so 4 chips is the
limit. A project file with an address VICE does not take, a chip listed twice
or more than 3 chips is refused when it is loaded, with a message in the
language of the interface (Problems panel). A run whose tunes together need
more than 3 extra chips is not started: the status line says "Not started"
and why (`status_sid_chips`, with `sid_chips_many` or `sid_chips_addr`).
Header addresses are always multiples of `$20` (the byte must be even), so
in practice only the number can be a problem there.

The Tunes tab of the Music panel shows the chips VICE will get in the row
above the actions, and **V** (Music > Set SID Chips for VICE..., a command
for the palette and the menu too) opens a prompt with the project's list
(`$D420 $DE00`, hex with or without `$` or `0x`, separated by spaces, commas
or semicolons; empty removes the key). The text is checked against the rules
above, nothing is written for a refused one, and the new line is put in
`pagezero.toml` after the other top-level keys, with the rest of the file and
its comments kept. The SID tab of the debug dock reads the chips of the
tunes and of `sid_chips`, so it follows what VICE was given.

Tests: `internal/vice` (addresses, options, the check of the list against the
real `-help`), `internal/project` (parsing, the editing of the file),
`internal/music` (`ExtraChips`), `internal/ide` (a run's `vice.Config` has the
chips of the setting and the tune, a run with too many is refused), `internal/ui`
(the prompt, the refusals in English and Polish, the status line). The
opt-in test `PAGEZERO_VICE_TESTS=1 go test ./internal/ide -run
RealSIDChipsFromTheProject` runs a project whose `sid_chips` and tune header
name two extra chips through the controller, with no option typed by hand, and
the SID tab's read finds the right values in all three chips of the real VICE.

The same tab has the player's time: click "Player: play $xxxx" and the
cycle stopwatch's function measurement (`internal/ide/measure.go`) runs the
play routine of the first tune, and shows raster lines, cycles and frames per
call.

### The profiler link

The profiler and the raster timeline (`docs/profiler.md`) know the tunes of
the project. When a profile or a timeline capture starts, `internal/ui`
(`setPlayers`) gives the debug session:

- `music.PlayerRanges`-style ranges: the music segments of the memory map, and
- the tunes (`music.PlayerTunes`, `Debug.SetTunes`): every `[[music]]` entry
  read from its file (name, memory `[Load, End)`, init and play addresses),
  plus the tune segments of the memory map that no entry covers.

Time in a tune's memory is attributed to the tune: its init and play code
count as one routine named after the entry, marked as the music player, with
the tune's play address as its entry (init if there is none), so "calls" in
the profile are calls of play. This works where the build has no code there (a
tune loaded as binary data, which the profiler would otherwise only know as
"$xxxx" outside the project) and where it has (the routine keeps its name, and
the tab shows it as `name (tune)`). The player time per frame in raster lines
of the timeline uses the same marking.

## Limits and not done

- Dragging a `.sid` from the operating system is not possible (the window
  toolkit has no file drop here): add a tune with the explorer selection or a
  path.
- The memory map has no dragging for a tune; `[[music]]` entries are placed by
  the tune's header.
- No built-in tracker; the SFX editor has no mouse editing of the graphs.
- The cc65 and Prog8 snippets are for single-file use; cc65 needs the
  linker segment `MUSIC`.
- Code from other languages than the above (oscar64, llvm-mos) has no
  dedicated snippet.
