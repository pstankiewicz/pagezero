# Documentation of every memory cell

The spec bullet "Every memory cell, everywhere" (section "Help and tools"):
the editor documents each of the 65536 addresses of the machine, with the
meaning of every bit of a register, and offers it from the context menu, F1
and hover on every reference to an address, in every language.

Three packages and a few lines of window code do it:

| Part | What it does |
| --- | --- |
| `internal/memdoc` | the documentation data of a machine, its lookup and its rendering |
| `internal/addrref` | finds the address a place in a source file refers to |
| `internal/ui/memdoc.go`, `helppanel.go` | the context menu, F1, hover and the help panel |

## Data (`internal/memdoc`)

The documentation belongs to a machine profile: `memdoc.For("c64")` parses the
embedded data files of that machine the first time it is asked, never at
start-up. Another machine registers its own files with `memdoc.Register`; it
brings its own memory model through `machine.Profile`. Nothing outside the
`c64*.go` file and `data/c64/` knows the C64.

The files are in `internal/memdoc/data/c64/`. Each entry documents a range of
one **layer**: what the cell is when that part of the memory is what the CPU
sees. The layers are `ram` (every address), `basic`, `kernal`, `char`
(character ROM), `io` and `cart` (a cartridge). An address has an entry in
each layer that can show there, for example `$D020` has RAM (free RAM under
the I/O area), character ROM (a glyph row) and I/O (`EXTCOL`). Which layer the
CPU sees for each setting of `$01` is **not** in the data: it is worked out
from the machine profile (`machine.Memory.ROMs`), so the eight settings, and
the fact that a write to a ROM address goes to the RAM below it, are always
consistent with the memory map panel.

The line format (the same file holds English and Polish, so a missing
translation is caught by a test):

```
@ ram 002B-002C TXTTAB ptr          layer, range, code name, kind, aliases ...
en Pointer to the start of the BASIC program text ...
pl Wskaźnik początku tekstu programu BASIC ...
b 3-0 COLOR                          a bit field of a register
en Border colour, 0-15 ...
pl Kolor ramki, 0-15 ...
mirror io D000 D3FF 40 VIC-II        addresses that repeat a block (period in hex)
```

What is in it:

- zero page cell by cell, with the use by BASIC and the KERNAL; stack; the
  system area `$0200-$03FF` (buffers, file tables, keyboard variables, RS-232,
  the RAM vectors `$0300-$0333`, the cassette buffer); the screen matrix and
  the sprite pointers; the BASIC area, free RAM, the RAM under ROM and I/O;
- the BASIC ROM (tables, messages and 323 entries: the routines with the
  labels of the commented ROM listings and every internal routine) and the
  KERNAL ROM chip (304 entries: the second half of BASIC, the screen editor,
  keyboard tables, serial bus, RS-232, tape, the jump table `$FF81-$FFF5` with
  registers in and out, the hardware vectors). Every cell of a ROM belongs to
  the routine or table it is in;
- the I/O area: every register of the VIC-II (47), SID (29) and both CIAs
  (16 each), with all eight bits of each documented, the mirrors, colour RAM,
  the two expansion areas (a REU block is named);
- the character ROM and the cartridge areas (the `CBM80` autostart
  signature, ROML, ROMH in the 16 KB and Ultimax configurations).

Code names are the names of "Mapping the Commodore 64", the Programmer's
Reference Guide and the commented ROM listings (`EXTCOL`, `BGCOL0`, `CHROUT`,
`TXTTAB`, `CIAICR` ...), plus the names the register panel of the debugger
uses. A name that two cells have (`MEMSIZ`) is ambiguous and says so; a name
that a ROM routine shares with a cell of another kind (BASIC's `STOP`
routine and the KERNAL's) names the cell.

The texts are written for PageZero. The addresses and names are facts about
the machine. Published commented disassemblies were looked at for their
licences and none is usable (the `mist64/c64ref` repository is BSD-2-Clause
for its scripts but collects listings of other authors with their own terms),
so the descriptions come from reading the ROM images of a VICE installation,
which are never copied or committed. See `THIRD_PARTY_NOTICES.md`.

**The ROM routines.** The well-known entry points have prose written by hand.
The routines between them were found by following the code of the ROM
(`internal/memdoc/romscan_test.go`, from the entries, the vectors, the
dispatch tables and the tape IRQ vectors; a routine is the target of a `JSR`,
of a table, or of a jump from another routine) and each is an entry of its own.
Every routine and table of the BASIC and KERNAL ROM has a description written
by hand, from a reading of the disassembly only: what it is for, its inputs and
outputs, its side effects and its notable callers, in English and Polish. No
text of the published commented listings is used (see
`THIRD_PARTY_NOTICES.md`). Without the ROM images the tests that read them are
skipped; with them they check that every `code` entry starts at an instruction
the ROM runs, that no entry ends inside an instruction and that no routine
lacks an entry. In every run `TestROMEntriesHaveFunctionalText` fails when an
entry has fewer than nine words in a language, keeps the old generated list of
touched cells, or has the same text in both languages.

Tests (`internal/memdoc`): every address has an entry in RAM and in each layer
the memory model can show there; every register has its eight bits covered
exactly once; both languages exist and differ for every entry; every kind has
a label; every address renders in both languages and both forms with no label
left untranslated; the register names and access modes agree with the
debugger's register panel (`internal/c64/io`); the locale set matches the
documentation languages.

## Resolver (`internal/addrref`)

`addrref.Scan(lang, dialect, text)` reads a document once for the names it
defines (cached per buffer version); `Doc.Resolve(text, offset, env, dialect)`
returns the references at the caret. Everything is hand-written and linear:
a lexer, a precedence-climbing evaluator, bounded memo and step budget (4000
names per resolution, depth 8), caps of 400,000 characters per document and
4000 per line. There are no regular expressions.

Notations: `$D020`, `53280`, `0xD020`, `%1101...`, `0b1101...`, `&HD020`,
`&B...`, `&O...`, C suffixes (`u`, `l`) and octal, `'a'` in assembly, and in
BASIC fractions and exponents. Expressions: `+ - * / % << >> & | ^ ~`,
parentheses, `<` and `>` (low and high byte), `lo()`, `hi()`, `.lobyte()`,
C casts to pointers, a deref of such a cast. BASIC `^` is a power.

| Language | Where a reference is found | Symbols |
| --- | --- | --- |
| assembly (ACME, 64tass, KickAssembler, ca65, DASM, zpasm) | operands of instructions (not `#` immediates unless `<` or `>`), `.word`-like directives, `* =`/`.org`, `<`/`>` items of `.byte`, `name = expr`, `.equ`, `.const`, `.label`, `.define`, `!addr`, `!set` | constants of the file, labels and constants of the last zpasm assembly (gutter snapshot), labels of the last build and of the debug session, the built-in code names (capitals only; a note when the file includes others) |
| BASIC V2, Simons' BASIC, TSB, MOSpeed `.bas` | the address argument of `PEEK(`, `POKE`, `SYS`, `WAIT`; weak: other numbers of 256 and up | a variable that is assigned once, with a constant, not under an `IF`, not changed by `INPUT`, `READ`, `GET`, `FOR`, and that every way of running the use passes (see below) |
| structured BASIC `.sbas` | the same, with the keywords as words | `const NAME = value` only: the variables of structured BASIC are never trusted |
| C (cc65, llvm-mos, oscar64) | the first argument of `POKE(`/`PEEK(`/`pokew(` ..., numbers after a cast to a pointer, a deref; weak: other numbers of 256 and up | `#define`, `const` of the file, macros with values from the header index, `VIC.bordercolor` style members and block names (`VIC`) from the header index |
| Prog8 | `poke(`, `peek(`, `@(`, `&type name = address` | `c64.EXTCOL` style names, `const`, mapped variables |

**Case.** Names follow the rules of the language. ACME, 64tass, KickAssembler,
ca65, DASM, C and Prog8 compare names exactly: `border` and `BORDER` are two
names, and a built-in code name has to be written as the table spells it
(`EXTCOL`, not `extcol`). ca65 after `.case -` or `.feature ignore_case`
ignores case, and so does everything then. BASIC (keywords, variables) and
structured BASIC (consts, labels) ignore case. In C, names come only from what
the file and the headers define (`#define`, `const`, the macros and structs of
the cc65 headers: `VIC.bordercolor`, `COLOR_RAM`, `CIA1.pra`); the built-in
table is not used there. In Prog8 the table is reached as `c64.EXTCOL`.

A reference is **strong** when the context makes it an address (the hover
shows only strong ones) and **weak** when it merely could be. A value that
is not known statically (a label before the first build, a BASIC variable
that changes or is never assigned, `PEEK`, a function call, an undefined or
ambiguous name, a value outside 0-65535, a name defined twice with different
values, a cycle) comes back as unknown with the reason; the window says so
and never guesses.

## Window

- **Context menu**: right click in the text (the caret moves to the click
  unless it is inside a selection), Ctrl+click on macOS, or Shift+F10
  (command `edit.contextMenu`, also in the Edit menu and the palette; Ctrl+Shift+F10
  in the JetBrains keymap, where Shift+F10 runs the program). The menu is built from providers
  (`editorMenuProviders` in `internal/ui/memdoc.go`): the memory cell items
  ("Memory cell: $D020 EXTCOL", at most three, an unknown one says "... is not
  known statically"), go to definition and references, and the editing
  commands, and Compare with HEAD (git). A new command of the editor is a new provider. The popup is the
  shell's menu: arrows, Enter and Esc work.
- **F1** (`help.symbol`): the full documentation of the cell at the caret in
  the help panel; failing that the language's help of the word (keyword,
  mnemonic ...); failing that an explanation of why the value is unknown.
- **Help panel** (`help.toggle`, View menu): a panel under the editor, like
  the problems panel; wrapped monospace text with the register bits table and
  the table of the eight `$01` settings (the power-on row in bold); mouse
  wheel, arrows, Page Up/Down, Home/End, Esc or the x to close. It never
  takes the keyboard from the editor unless it is clicked.
- **Hover**: the compact form (title, first sentence, the bits' names, one
  line of `$01` roles) for strong references to known addresses. A label of
  the program and a member of a register block of the C headers keep their
  own hovers. The names of the program's labels at an address of a `SYS` stay.

Everything the window says is in `en.toml` and `pl.toml` (`memdoc_*`,
`mem_*`, `help_*`, `cmd_*`).

## Limits and open points

- The internal routines of the ROMs have no names (only the labels of the
  commented listings that the BASIC routines carry and the jump table names
  exist), and most of them are described by what they touch, not by what they
  are for; the RS-232 and tape routines are the exception. A cell between
  two routines belongs to the earlier one only inside a table or text.
- Only the C64 has data. C128, VIC-20 and Plus/4 add a profile and their own
  files; the resolver and the window need no change.
- KickAssembler, ACME and 64tass values of constants come from the text of the
  open file (and zpasm when it assembles the project); an included file the
  editor has not assembled is not read, so a name defined only there is
  reported as undefined, or, written in capitals and matching a built-in name,
  resolved with a note that an included file may define it differently.
- **Run order of BASIC variables.** A value is used only when the assignment
  is before the use in the text and nothing between them can skip or disturb
  it. Otherwise the answer is "not known statically", with the reason:
  - a jump (`GOTO`, `GOSUB`, `THEN n`, `ON ... GOTO/GOSUB`, `RUN n`) from a
    line outside the lines between them lands on a line after the assignment,
    up to the use ("run order");
  - a jump of that kind stands on a line without a number, which is a command
    typed in direct mode and not part of the run, so it can land anywhere
    ("direct mode");
  - a `LOAD` runs between them, in the text between them or in a routine that
    a jump from there reaches: it replaces the program and the longer program
    may overwrite the variables ("LOAD");
  - a `POKE` runs between them (same rule) whose address is not known
    statically, or lies in $0801-$9FFF (program, variables, arrays, strings) or
    in the BASIC memory pointers $002B-$0038 ("POKE");
  - the assignment is behind an `IF` on its line.

  The statement that holds the use is not counted (a `POKE` reads its address
  before it writes). The program is assumed to be started with `RUN`: what a
  user types while it is stopped (a `GOTO`, a changed variable) cannot be seen
  in the text. A `SYS` that changes variables is not modelled either.
- Gio gives no key name for the keyboard context menu key (Menu, Apps): see
  `docs/notes/gio-menu-key.md`. Shift+F10 (VS Code keymap), Ctrl+Shift+F10
  (JetBrains keymap), Ctrl+click on macOS and the right click work.
