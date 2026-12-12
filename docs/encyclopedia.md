# The encyclopedia

Help > Encyclopedia is a built-in, searchable C64 encyclopedia of code,
tricks and mechanisms, in English and Polish. Every entry explains an idea,
walks through runnable steps, shows how an algorithm evolves with exact cycle
counts, lists pitfalls and references, and links to related entries.
Package `internal/encyclopedia` holds the data, the parser, the validation and
the search index; `internal/ui/encwin.go` is the window; `tools/encshots`
makes the screenshots.

## Content rules

- Written for PageZero, in our own words, from official documentation (the
  C64 Programmer's Reference Guide, the VIC-II, SID and CIA data sheets, the
  KERNAL documentation, 6502 references) and from studying code that is
  available online. Nothing is copied verbatim, code included. Material under
  a licence that allows inclusion would need an attribution in
  `THIRD_PARTY_NOTICES.md`; the first batch uses none.
- Every code block is the whole main source of a step, and every step is a
  real PageZero project that builds with the built-in assembler (ACME syntax)
  and runs unchanged. There are no excerpts. ACME and 64tass variants are not
  written by hand; the tests compare every step with a real ACME build when
  ACME is installed.
- Polish may be shorter than English but complete. Loanwords stay (sprite,
  raster, IRQ).

## Format

One file per entry: `internal/encyclopedia/data/<id>.txt`, embedded deflated
as `<id>.txt.z` (a new entry needs an empty `.z` file once; then
`go run ./tools/zdata`). Lines starting with `#` in the header are comments.

```
id: raster-irq
order: 30                      # place in the list
title.en: Raster interrupts: the basics
title.pl: Przerwania rastra: podstawy
summary.en: ...
summary.pl: ...
tags: raster, irq, vic-ii
machine: c64
addresses: $d011-$d012, $d019   # F1 on these cells lists the entry
mnemonics: sei, cli, rti        # F1 on these mnemonics lists the entry
related: screen-clear, charset

== idea.en / == idea.pl
== steps.en / == steps.pl
== pitfalls.en / == pitfalls.pl
== evolution
evo: 02 test=clear cycles=6257 loop=24 size=18
en: Four slices of 250, STA abs,X
pl: Cztery części po 250, STA abs,X
== refs
- C64 Programmer's Reference Guide, chapter 3

=== steps/01/src/main.asm
(the source of step 01)
=== steps/02/src/main.asm
...
```

The text sections use a small markup read line by line: `### Title` is a
subheading, `- ` a bullet, `@code NN` the main source of step NN as a code
block (`@code NN src/drive.asm` another file of the step), `@shot NN` the
screenshot of step NN, anything else a paragraph
(lines up to a blank one are joined). Inside paragraphs `[[id]]` links to an
entry (shown with its title) and backticks mark code.

A step is the folder `steps/NN/` of the entry. It must have `src/main.asm`;
`pagezero.toml` (one target `main`, `assembler = "zpasm"`) and `README.md` are
generated when the step has none. A step that needs a disk target brings its
own `pagezero.toml`.

## Evolution tables and cycle counts

Each `evo:` row names a step and a `@test` of that step's source (the 6502
unit-test directive of `internal/asmtest`, so the user can run it with Run
6502 Tests). The numbers are checked by `TestEvolutionMatchesTheCode`:

- `cycles=` is what the test's routine takes from its first instruction to
  its RTS, run on the 6502 core of the unit tests (the `@test` line also has
  `cycles=N`, so the user sees the same number).
- `loop=` is the sum of the gutter's cycle column over the lines between the
  markers `; [loop]` and `; [/loop]` of the source, computed by the gutter's
  own service: the base cycles of one pass, without the extra cycle of a
  taken branch or a page cross.
- `size=` is the bytes between `; [routine]` and `; [/routine]`.
- `bps=` is bytes a second measured in VICE, for rows about speed that the
  6502 core of the unit tests cannot measure (a disk loader). Such a row
  needs no `test=` and `cycles=`; the entry's real-VICE test measures the
  rate again and checks the row. The table gets a Bytes/s column only when
  a row has one.

The marker lines are hidden in code blocks and in Insert at cursor. After a
code change, `PAGEZERO_ENC_FIX=1 go test ./internal/encyclopedia -run
Evolution` writes the measured numbers into the rows and the `@test` lines, each in
its own step even when two steps have tests of the same name. Then run
`go run ./tools/zdata`: the tests read the compressed copy, so until then
they still see the old numbers. Prose that quotes a number is checked by
hand.

## Screenshots

`go run ./tools/encshots [-entry id]` builds every step named by `@shot`,
runs it in x64sc (sound on the dummy device, the binary monitor on
127.0.0.1), waits (`-wait`, default 6 s), reads the screen with the monitor's
display command and saves `data/shots/<id>-<step>.png`: the 320x200 picture
with 32 and 24 pixels of border, 16-colour palettized (4 bits a pixel, Pepto
colours). The first nine shots are 0.4 to 2.8 KB each. The tool is run by
hand, never by the tests; the images come only from the entries' own code.
Steps that load from a disk need a longer wait (`-wait 25s` for the KERNAL
entry). The monitor stops the machine in the middle of a frame, and the
picture can mix lines of two frames: look at every shot, and take it again
with another `-wait` when it shows a state the program never has.

## Loading and memory

Nothing is read at start-up. `encyclopedia.Load` inflates and parses every
entry and builds the index the first time the window opens (a few
milliseconds for the first batch). `encyclopedia.Headers` inflates each file
only up to its first section and keeps the metadata, for F1; it does not
load the catalogue (tested). The window keeps the decoded screenshots of the
shown entry only. The first batch: about 76 KB of text, 36 KB embedded
(6 KB of it screenshots).

## Search

An inverted index built at load (`index.go`): every word of the titles,
summaries, tags, text, evolution labels and step code points to the entries
that have it, weighted by where it was found (title 20, tag 12, metadata
addresses and mnemonics 10, summary 6, heading 4, text 2, code 1). Words are
lower case with Polish diacritics folded (`zrodlo` finds `źródło`).
Addresses are kept as `$xxxx`; a query of `d012`, `53266` or `0xd012` also
searches `$d012`. Address ranges of the metadata are indexed address by
address up to 256 addresses. In code, mnemonics count only in instruction
position. A query matches entries that have every word; the last word also
matches as a prefix (binary search in the sorted keys). The rank is the sum
of the scores, then the entry order. Everything is a linear scan; no regular
expressions.

## Window

Help > Encyclopedia (command `help.encyclopedia`, also in the palette): a
search box, a tag filter (click to cycle), the list, and the entry as
monospace text that scrolls (wheel, Page Up/Down; Up/Down move in the list).
Sections: summary, the idea, step by step (code blocks and screenshots),
evolution table, pitfalls, references, related entries. Links open the
linked entry; Back returns. Each code block has:

- **Insert at cursor**: the code at the caret of the shown editor;
- **Open step as project**: the native folder dialog; an empty folder is used
  as it is, a folder with files gets the subfolder `pagezero-<id>-<step>`;
- **Run step**: the step is written to a temporary folder and built and run
  in VICE through the normal run path; the open project is not changed. The
  previous run's folder is removed at the next run.

F1 on a memory cell or a mnemonic whose entry metadata names it appends "In
the encyclopedia" with the titles to the help page, and the panel gets an
Encyclopedia button that opens the window searching for that address or
mnemonic.

## Tests

- format and validation: both titles and summaries, tags, machine, every
  section in both languages, valid links and related entries, every `@code`
  and `@shot` names an existing step and every step is shown in both
  languages, screenshots exist, safe step paths;
- every step builds with the built-in assembler, and with ACME to the same
  bytes when ACME is on PATH;
- every `@test` passes; evolution numbers match the code (above);
- search: ranking, AND and prefix, addresses in several forms, mnemonics,
  diacritics, a linear-time check on a large input;
- lazy load: `Headers` does not load; the UI test with a synthetic catalogue
  does not load the embedded one;
- embedded size report (`TestEmbeddedSize`, cap 1 MB);
- UI render test with synthetic entries (rows, search, links, Back, scroll);
- `PAGEZERO_VICE_TESTS=1`: seventeen steps run in x64sc and a memory condition is
  checked for each; the double interrupt of three steps is stopped at its
  label `stable` in 20 frames, which must show the same raster line and
  cycle; the multiplexer is stopped at `main` in 10 frames, where `order`
  must be a permutation sorted by Y; the double-buffered scroller is stopped
  at `flip` 4 times, where the hidden screen must be the shown one shifted
  one character left; the KERNAL steps run from the disk image they build
  and are checked at `finish` (file loaded, error 4 for a missing file,
  the saved row loaded back); the open border steps are stopped at
  `opened` in 20 frames, which must be on line 249 or 250; the side border
  step is checked on the screen (border colour above the band, background
  in it, on both sides); the joystick step runs under the game test driver
  (`internal/gametest`) with right held for 20 frames, and the keyboard
  step gets port B latched as an output with one row low; the split screen
  steps are stopped at the `$d011` store (lines 146, or 0, 66 and 226);
  the multicolour steps are stopped at `finish` and a bitmap byte and a
  cell colour are checked; FLI is checked on the screen (seven colours and
  black in eight lines in a row, the left pixel of the cell on two); the
  music players are stopped at `play` after a few seconds (every voice
  past its first note, its waveform in the control register); the sine
  scrollers are stopped at `frame` (sprite 0's Y is the table entry at its
  X, and in step 02 some sprites have wrapped to the next letters); the
  fast-loader steps load their file from the disk image with true drive
  emulation (step 01 with the KERNAL, step 02 with its drive code): every
  byte must arrive, the fast loader must be faster, and each measured
  rate must be within 15 % of its evolution row's `bps=`. In
  `internal/ide`, `TestRealEncyclopediaDriveDebug` opens that step 02 as a
  project and debugs it: a breakpoint on the drive's `read` stops the
  drive on that line of `src/drive.asm`, and the load then runs to the
  C64's `finish`.
- `cal_test.go` (build tag `enccal`, not part of the tests) calibrates a
  cycle-exact step: it rewrites the `; [wait]` region with 19 to 31 cycles
  of delay and prints the line and cycle at a label in VICE for each.

## Content

First batch (9 entries): fast screen clear; 8-bit multiplication; 16-bit
division; random numbers; zero page and self-modifying code; raster
interrupt basics; sprite basics; character sets and custom fonts; illegal
opcodes (LAX, SAX, DCP).

Second batch (3 entries): stable raster (double interrupt, screen off);
raster bars (polling, stable 63-cycle loop, moving bars); sprite
multiplexer (16 sprites on 8; selection sort, then insertion sort on last
frame's order; the border shows the sort time).

Third batch: smooth scrolling (fine scroll and a shift every eighth frame,
then double buffering over two frames); bitmap plotting (address from
shifts and additions, then row and mask tables).

Fourth batch: SID basics (a note with ADSR, a tune timed by frames, a laser
sweep); KERNAL load and save (steps with their own `pagezero.toml` whose
first target is a disk image: LOAD to an address and the error for a
missing file; scratch on the command channel, SAVE and LOAD back).

Then opening the top and bottom border (one interrupt with a wait, then
two interrupts and sprites crossing the edge), and the side borders: a band
of 40 lines in the opened lower border (no bad lines there), started by the
double interrupt, with a 63-cycle loop whose `$d016` write was calibrated
on the VICE screen (`ENC_SIDE=1` in `cal_test.go`).

Fifth batch, in this order: joystick and keyboard matrix (CIA 1); split
screen (text and bitmap, mode change in the raster interrupt); multicolor
bitmap and colour conversion; FLI; a music player in the interrupt (data
format, tempo); decrunching (simple RLE, then LZ with a window, cycles per
byte); a sine scroller (sine tables generated by the assembler); the
principle of a fast loader. After the merge of f13-int with drive
debugging, the fast-loader entry got its step 02: drive code uploaded with
`M-W`, a two-bit transfer, timed against the KERNAL, with `[debug]
drive_code` so that the drive part can be debugged.
