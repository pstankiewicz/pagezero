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
code compiles with prog8c 12.3.5 and the tune is in the program. The player
code was not run in VICE here.

## Relocation

`R` (Music > Relocate Tune with sidreloc) runs sidreloc on the selected tune
to the first free page, writes `music/<name>-<page>00.sid` and then asks
whether the project should use the new file (the entry is changed in
`pagezero.toml`, the old file stays). The program is `tools.sidreloc` in the
user settings, else `sidreloc` in PATH; if it is not found the panel says how
to set it. The result must be a tune that loads at the page, or it is
discarded; an existing file is never overwritten. The command line is
`sidreloc -p <page in hex> in out` as the sidreloc documentation was
remembered; **it was tested only with a fake program** because sidreloc is
not installed here, so check it against your sidreloc.

## Trackers

```toml
[trackers.goattracker]
program = "/opt/goattracker2/goattrk2"
exporter = "/opt/goattracker2/gt2reloc"
export_args = ["{song}", "{out}"]       # optional for GoatTracker, see below
```

| Tracker | Started as | Exporter |
| --- | --- | --- |
| GoatTracker 2 | `goattrk2 song.sng` | `gt2reloc song.sng out.sid` (its relocating packer; the default `export_args`) |
| SID-Wizard | `sid-wizard song.swm` | none known: export from inside the tracker to the tune file |
| CheeseCutter | `ccutter song.ct` | none known: set `exporter` and `export_args` if you have one, or export from inside the tracker |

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

**Verification.** No tracker or exporter is installed here, so the code was
tested with fake programs (the test binary and shell scripts) for starting,
the save check, the trust rule, a failed or garbage export that leaves the old
tune alone, and the localized "not set up" messages. The command lines above
are from the programs' documentation as remembered, not run. Nothing was run
against a real GoatTracker 2, SID-Wizard or CheeseCutter.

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
(`PAGEZERO_VICE_TESTS=1 go test ./internal/debugger -run RealSID`). An extra
chip needs VICE to be started with it (`-sidextra` and the address); PageZero
does not add those options.

The same tab has the player's time: click "Player: play $xxxx" and the
cycle stopwatch's function measurement (`internal/ide/measure.go`) runs the
play routine of the first tune, and shows raster lines, cycles and frames per
call. `music.PlayerRanges` gives the memory of the tunes; the profiler
(branch `f4-profiler`, `profiler.NewInfoSource`) takes such ranges as the
music player, so its player time in raster lines and the raster timeline mark
the tunes' code once `Debug.SetPlayerRanges(music.PlayerRanges(...))` is
called with them; that call is not made here because the profiler is not on
this branch.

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
