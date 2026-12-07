# BASIC dialects: Simons' BASIC and TSB

PageZero supports BASIC V2 plus the words of BASIC extensions. A dialect is
BASIC V2 with extra keywords; each extra word is a two byte token, the prefix
`$64` and a number (the 1-based position of the word in the dialect's table).

| ID | Name | Selected by | Tokens |
| --- | --- | --- | --- |
| `v2` | BASIC V2 | `.bas`, the default | one byte, `$80`-`$CB` |
| `simons` | Simons' BASIC (David Simons, 1983) | `.sbs`, `#dialect simons` | `$64 $01`-`$64 $7F` |
| `tsb` | TSB, Tuned Simons' BASIC (Arndt Dettke, 1986) | `.tsb`, `#dialect tsb` | `$64 $01`-`$64 $7F` |
| `tsbneo` | TSBneo (Arndt Dettke, 2023 and later) | `#dialect tsbneo` | `$64 $01`-`$64 $80` |

Note: "TSB" in the spec means Tuned Simons' BASIC. TSB 1986 and TSBneo are not
token compatible (TSBneo inserts MONITOR at 64 and moves the words behind it),
so they are two dialects. `.tsb` means the 1986 TSB.

## Choosing the dialect

In this order, the first that applies:

1. A `#dialect name` line before the first program line (blank lines, `;`
   comments and other directives may come before it). Names: `v2`, `simons`,
   `tsb`, `tsbneo` (also `basic`, `simon`, `sb`, `tuned`, `neo`). Case is
   ignored. Only the first directive counts; a later one is a warning, an
   unknown name is an error. The directive line is never part of the program
   and `Renumber` leaves it alone.
2. The target's `dialect = "simons"` key in `pagezero.toml` (a `basic`
   target).
3. The file extension: `.sbs` is Simons' BASIC, `.tsb` is TSB.
4. BASIC V2.

Structured BASIC (`.sbas`) targets a dialect the same way: a `#dialect name`
line at the top (blank lines and `'` comments may come before it) or the
target's `dialect` key. The compiler (`internal/lang/sbasic/dialect.go`) then
reads the dialect's words as keywords, including the ones of two words
(`on error`, `end proc`, `hi col`), counts them as two bytes when it packs
lines, never uses a two letter dialect word as a variable name, and gives
`Result.Dialect` for the tokenizer. The words that structured BASIC owns (`do`,
`loop`, `until`, `exit`, `else`, `call`, `end loop`) stay structured BASIC's:
Simons' own LOOP, EXIT, ELSE and CALL, and TSB's DO, cannot be written in a
`.sbas` file (use a `.sbs` file for them). Hover and completion follow.

## Tokenizer

Package `internal/lang/basic` (`dialect.go`, tables in `dialect_tables.go`).
`Tokenize(src, Options{Dialect: ...})`, `DetokenizeDialect`, `LintDialect`,
`CrunchDialect`, `AnalyseDialect`, `RenumberDialect`.

- Text is petcat text as for BASIC V2: keywords in lower case, no quotes, REM
  and DATA text are raw.
- A word is found by the first match in table order, and the dialect's words
  come before BASIC V2's, as in the tokenizers of Simons' BASIC and TSB
  (`on error` is one word, `on x goto` is BASIC V2).
- Abbreviations (`pO`) follow petcat: the last word in table order, the
  dialect's words after BASIC V2's (`pO` is POS in V2 and POT in Simons'
  BASIC; both are what `petcat -w2` and `petcat -wsimon` write).
- The slots a dialect does not use are not words (`>>` stays two BASIC V2
  tokens; `petcat` tokenizes `>>` as a word, which is a quirk we do not
  copy).
- The program format is BASIC V2's (link pointers, line numbers), so the line
  table (`LineInfo`), the debugger's BASIC line mapping and the 6502 panel
  work unchanged.
- Detokenizing lists `$64 n` as the word; for BASIC V2 it stays petcat's
  `($64)`.

Sources of the tables, all checked by tests:

- Simons' BASIC: `petcat -ksimon` of VICE 3.10; `TestDialectAgainstPetcat`
  compares every word with `petcat -wsimon` when petcat is installed.
- TSB: `tabbef` in `TSB/tsb_pt1.a` of https://github.com/godot64/TSB (MIT,
  see `THIRD_PARTY_NOTICES.md`); the tokenizer writes `$64` and the 1-based
  position (`tsb_pt4.a`, `token1`, `token2`).
- TSBneo: `tabbef` in `TSBneo/tsbneo.a` of the same repository.

## Editor

Colours, lint, hover and completion know the dialect's words. Hover and
completion show the token (`$64 $01`) and a short help in the UI language (EN
and PL, messages `basic_kw_<word>`; spaces, `(` and `!` become `_`, `_paren`
and `_bang`). Lint adds `keyword-in-name` for dialect words inside names
(`TESTER` is `TEST ER`), and in a BASIC V2 program a warning `dialect-word`
for a Simons' BASIC or TSB word used as a command (`HIRES 0,1`).

The help of the BASIC V2 keywords is localized the same way (messages
`basic_v2_<keyword>`, with `input#`, `str$`, `tab(` and the operators spelled
`input_hash`, `str_dollar`, `tab_paren`, `plus` ...); `basic.Describe` keeps the English
text, and a test checks that the two agree. The help of the control codes
(`{clr}`) is localized too (`basic_ctl_<hex code>`), with the same kind of test.

The help texts of the dialect words are written from these sources (fetched for reading only, nothing
is copied into the repository beyond short paraphrases of what each word does):

- Commodore, *Simons' BASIC User Guide* (the manual of the cartridge), as on
  archive.org (`simons-basic-handbook-jane-g-reh-brady-communications-company-incm`,
  file "Simons-Basic-114-Additional-Instructions_User-Guide"): the section of each
  command (INKEY, LIN, OUT, ON ERROR, MEM, DETECT, RCOMP ...).
- Jane G. Reh, *Commodore's Handbook of Simons' BASIC* (Brady, 1984), Appendix A,
  "Simons' BASIC Command Reference Listing" (same archive.org item): the
  syntax and the one-line description of every other command.
- TSB-only words (DO, CLS, X!, MAP, D!, MOB), and TSBneo's MONITOR, MOBCOL,
  COLOR and CENTER: the comments and code of https://github.com/godot64/TSB
  (`befdo`, `befcls`, `befdpoke`, `befmobcol`, `befmonitor`, the table
  comments, and the extension sources in `additions/`), and for SOUND and
  GRAPHICS the TSB wiki page (https://www.c64-wiki.com/wiki/TSB).

Where TSB differs from Simons' BASIC (SOUND, GRAPHICS) the text says both.

## Build and run

A dialect program is a `.prg` at `$0801` like any BASIC program. It runs only
with the extension loaded, and the extension is software the user must supply:
PageZero never ships it. Set its image in the user settings:

```toml
[dialects]
simons = "/home/me/c64/simons-basic.crt"   # .crt, or a raw 16 KiB image
tsb    = "/home/me/c64/tsb.crt"
tsbneo = "/home/me/c64/tsbneo.crt"
```

On Run, VICE starts with the image attached (`-cartcrt FILE`; a raw Simons'
BASIC image of 16384 bytes is attached with `-cartsimon FILE`; the kind is
found by the file header, not its name), then the program is injected. When
the setting is missing or the file is unusable (not absolute, unreadable, not
a file, empty, over 4 MB) nothing is started and the status bar says which
setting to set (`dialects.simons`). The TSB cartridge is available as a
Magic Desk `.crt` from its author (see the TSB repository). A project file never
names an image.

**The disk version of TSB** is a PRG that installs the extension in RAM. Set
the image to that `.prg` file, or to a `.d64` whose first program is the loader
(VICE autostarts it; the extension selects this way, and the loader must end at
the BASIC prompt). Then, on Run: VICE autostarts
the loader; `internal/vice/basicload` waits through the monitor until VICE has
put it in memory (VARTAB is the end of the loader) and the prompt is back
(READY. on the screen, the keyboard buffer empty, and the PC in the KERNAL's
wait-for-key loop in most of 8 samples, twice in a row; bounded by 90 s, no
fixed sleep); then the program is written into memory, the BASIC pointers are
set and RUN is typed into the keyboard buffer. Nothing is reset, so the
extension stays. Debugging does the same with the breakpoints set before the
RUN (`AutostartOptions.Inject`). Note: every monitor command stops the CPU
until a Resume, which the helpers do.

## Debugging

The line links and numbers are BASIC V2's, so the line map works as for
`.bas` files. A dialect's cartridge can hide the BASIC ROM at `$A000`
(Simons' BASIC is a 16 KiB cartridge) and replace the interpreter loop, so for
a dialect program the debugger does not use the ROM addresses of BASIC V2
(`$A7D8`, `$A437`). It uses `debugger.Options.BasicByCurLin`:

- a BASIC line starts when the interpreter stores the high byte of CURLIN
  (`$3A`): a store watchpoint with the condition `$39 == low && A == high`
  (A still holds the byte, so it does not matter whether VICE tests the
  condition before or after the write). It also fires when RETURN restores
  CURLIN, so a breakpoint on a GOSUB line stops again after the RETURN;
- a BASIC error is a call of the KERNAL's error routine `$E38B` (where the
  vector IERROR points by default) with X below `$80`.

`TestRealCartHidesTheRomHook` builds a test cartridge at run time from the BASIC
ROM of the VICE install (never stored in the repository): 16 KiB, with the
code at `$A7D8` moved into ROML and IGONE pointing there. The ROM hook never
fires in it, and `TestRealCartBasicByCurLin` breaks on a line, steps a line
and stops on a division by zero with the generic hooks. Not verified with the
real Simons' BASIC or TSB images (see Tests).

## Tests

`go test ./internal/lang/basic ./internal/langedit ./internal/build/...
./internal/settings ./internal/vice ./internal/ide`. The VICE test
`TestRealVICEDialectImages` needs `PAGEZERO_VICE_TESTS=1` and your own images
in `PAGEZERO_SIMONS_IMAGE` and `PAGEZERO_TSB_IMAGE`; it is skipped without
them. It checks that `HIRES 0,1` switches the VIC-II to bitmap mode.

## BASIC 3.5 and BASIC 7.0

`#dialect basic35` (aliases `3.5`, `basic3.5`, `c16`, `plus4`) and
`#dialect basic7` (`7`, `7.0`, `basic7.0`, `c128`) select the BASIC of the
C16/C116/Plus/4 and of the C128. The spec takes them as syntax for porting
code: PageZero tokenizes, lists, colours and checks them, a build writes the
`.prg` with the load address of the machine, and Run says that a C64 does
not run it (`KindNotC64`). There is no xplus4 or x128 run path (the machine
profiles of the spec's later phase would add it).

Package `internal/lang/basic` (`machine.go`, tables in `machine_tables.go`).
The machine facts (load address, end of BASIC RAM, screen line, VICE program
and model) come from the Plus/4 and C128 syntax profiles of `internal/machine`.
A machine dialect is not V2 plus a prefix: it has its own table, whose first
76 entries are BASIC V2's.

| ID | Tokens | Load address | Longest screen line |
| --- | --- | --- | --- |
| `basic35` | one byte, `$80`-`$FD` (`$CC` RGR ... `$FD` WHILE) | `$1001` | 88 |
| `basic7` | one byte `$80`-`$FD` (`$CE` is a prefix), `$CE n` (POT, BUMP, PEN, RSPPOS, RSPRITE, RSPCOLOR, XOR, RWINDOW, POINTER), `$FE n` (BANK ... SLOW) | `$1C01` | 160 |

Line links are absolute addresses from the load address, as on the C64
(`LineInfo.Address`). The text area ends at `$FD00` (3.5) and `$FF00` (7.0), read from the BASIC pointers of xplus4 and x128 after NEW (`TestRealVICEMachineMemory`).
A BASIC 7.0 program saved after GRAPHIC has allocated the bitmap starts at
`$4001`: set `basic_start = 0x4001` in the target (any address from `$0400` to
`$FEFF`; 0 or absent takes the machine's), or `Options.LoadAddress` in code.
`basic.DetectDialect(prg)` reads the dialect from a file's load address (`$1001`
BASIC 3.5, `$1C01` and `$4001` BASIC 7.0, anything else none), and
`DetokenizeAuto` lists a `.prg` accordingly.

Checked against VICE 3.10 (`PAGEZERO_VICE_TESTS=1 go test
./internal/lang/basic -run RealVICEMachine`, xplus4 and x128, keys put into
the keyboard queue, the program read back from memory): every word and
every abbreviation (761 inputs) gives the bytes of the tokenizer, and a typed program has the
same load address and links. What the ROM does, and the tokenizer copies:

- The first word in table order that fits wins, whole or abbreviated.
- In BASIC 7.0 the `$CE` and `$FE` tables are searched before the main table.
  So DOPEN is `$FE $0D` (not DO PEN), `pO` is POT (POKE is `poK`), `sT` is
  STASH (STOP is `stO`), `rE` is RECORD, `cO` is CONCAT. In BASIC 3.5 `sT` is
  STOP and DOPEN is DO followed by PEN.
- `?` is PRINT; REM and DATA text is not tokenized.

`petcat -w3`, `-w70`, `-3` and `-70` agree with the tokenizer and the
detokenizer on every whole word (tests `TestMachineWordsMatchPetcat` and
`TestMachineListMatchesPetcat`). Where petcat differs from the ROM, as for BASIC V2: abbreviations (petcat takes the last
word of its table). A number behind `$CE` or `$FE` that has no word is listed
as `($fe99)`, an unused one as nothing, as petcat does; a prefix at the end of
a line is listed as `($ce)` (petcat reads on into the next line).

Help: F1 pages of every word in `internal/helpref/data/cbm.txt` (English and
Polish, our own words), shown with the token (`$FE $0D`) and the abbreviation of
that BASIC; hover and completion take the first paragraph. Not done: flow
checks of the assistant (loops, GOSUB) for these dialects as for the others;
structured BASIC refuses these dialects (`sb_machine_dialect`: it makes BASIC V2 for a C64).

Porting help: in a BASIC V2 program the lint (`dialect-word`, assistant group
"names") flags a word of 3.5 or 7.0 that V2 does not have, names the machines
that have it and, for words with a V2 way (SCNCLR, COLOR, GRAPHIC, DO/LOOP, ELSE,
VOL, SOUND, JOY, POT, SLEEP, INSTR, DIRECTORY, DLOAD, DSAVE, DOPEN, DCLOSE), gives
a hint (`bas_port_h_<id>`); SCNCLR also has the quick fix PRINT CHR$(147). A
plain variable spelled like a word (`box=1`), text, REM and DATA are not flagged.
