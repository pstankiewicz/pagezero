# Third-party notices

PageZero is licensed under the GPL-3.0-or-later (see `LICENSE`). This file
lists the material in this repository that comes from other projects, and
under which terms.

## C64 Studio plugin (`c64_asm`)

The structured BASIC compiler and its tests are ported from the `c64_asm`
plugin of C64 Studio for Untitled 3000, which is licensed under the MIT
License.

- Ported: `internal/lang/sbasic`. The compiler (`sbasic.go` and the files
  beside it) is derived from `c64_asm/sbasic.py`; the table tests in
  `internal/lang/sbasic/sbasic_test.go` are ported from
  `tests/c64_asm/test_sbasic.py`. The port is written in Go and changed
  where PageZero needs it (a source map, diagnostics with positions, an `FS`
  interface for `include`, no regular expressions).
- Ported: `internal/debuginfo`. The ld65 debug file loader (`ld65.go`) is
  derived from `c64_asm/dbgfile.py`, the ACME report and 64tass listing
  loaders (`acme.go`, `tass.go`) from `c64_asm/listing.py`, and the table
  tests in `internal/debuginfo/formats_test.go` and `debuginfo_test.go` are
  ported from `tests/c64_asm/test_dbgfile.py` and
  `tests/c64_asm/test_debug_parts.py`. The Go code is one common format for
  all languages (address to file and line and back, symbols, segments),
  validated and bounded, with hand-written parsers and no regular
  expressions. The files in `internal/debuginfo/testdata/real` were written
  by ACME, 64tass and cl65/ld65 from the small sources beside them.
- Ported: `internal/m6502`. The opcode table (`opcodes.go`) and the
  disassembler (`disasm.go`) are derived from `c64_asm/opcodes.py` and
  `c64_asm/disasm.py`, extended to all 256 opcodes; the tests in
  `opcodes_test.go` and `disasm_test.go` include cases ported from
  `tests/c64_asm/test_opcodes_map.py` and `test_debug_parts.py`.
- Ported: `internal/preview/runtime.go`. The table of cc65 runtime routines
  (`pushax`, `ldaxysp`, `incsp2`, the `incsp`, `decsp`, `incax`, `aslax`,
  `mulax` and `bool` families ...) and their descriptions are derived from
  `RUNTIME` and `_FAMILIES` in `c64_asm/cgen.py`. The Go version is plain
  data matched by prefix and suffix list, with no regular expressions; its
  tests are ported from `test_runtime_routines` and `test_runtime_help` of
  `tests/c64_asm/test_cgen.py`.
- Ported (phase F1): `internal/debugger` and the command layer of
  `internal/vice/binmon` follow `c64_asm/debugger.py`, `vicemon.py`,
  `server.py` and `textmon.py` (checkpoint handling, client-side ignore
  counts, the BASIC line hook at `$A7D8` and error hook at `$A437`,
  watchpoints held back until the program start, the stopwatch read from the
  text monitor). Some test cases (condition validation, hit counting, run to
  cursor, BASIC line breakpoints, re-applying checkpoints on a new VICE, stopwatch
  parsing, JAM) are ported from `tests/c64_asm/test_debug_pro.py` and the
  real-VICE tests; the test files say so in their headers.
- Ported: stepping by source lines. `internal/debugger/linestep.go` follows
  `c64_asm/dbg_backend/cstep.py` (over, into and out by line start and stack
  depth, temporary checkpoints for running on) and `internal/debugger/cvalue.go`
  follows `format_value` of `c64_asm/dbgfile.py`; the tests in
  `internal/debugger/linestep_test.go` are ported from
  `tests/c64_asm/test_cstep.py` and `test_dbgfile.py`. The Go code runs the
  steps on VICE's events instead of a blocking loop and builds its line table
  from `internal/debuginfo`.
- Ported: `internal/c64`. The screen renderer (`internal/c64/screen`) is
  derived from `c64_asm/dbg_backend/vic.py` and its tests from the VIC tests
  in `tests/c64_asm/test_debug_pro.py`; the BASIC variable reader
  (`internal/c64/basicvars`) from `c64_asm/basicvars.py` and the "variables in
  memory" tests of `tests/c64_asm/test_basic.py`; the address descriptions
  (`internal/c64/memmap`) from `c64_asm/c64map.py` and `test_memory_map` of
  `tests/c64_asm/test_opcodes_map.py`. The Go code is new and changed where
  PageZero needs it (a 64 KiB snapshot as input, no VICE callbacks, sprite
  priority between sprites, bounded reads of hostile memory, golden images
  made from synthetic glyphs, never from a ROM). `internal/c64/io` and
  `internal/c64/petscii` are written for PageZero, following the Commodore 64
  Programmer's Reference Guide; no plugin code is copied into them.
- Ported (phase F2): `internal/gfx`. The pixel helpers, transforms (flips,
  rotation, wrap-around shift), screen codes, flood fill, line and rectangle
  points and block copy of the graphics core are derived from
  `c64_asm/web/gfx_logic.js`, the sprite byte handling from
  `c64_asm/sprite.py`; the golden tests in `internal/gfx/models_test.go` and
  `tools_test.go` are ported from `tests/c64_asm/js/test_gfx_logic.mjs` and
  `test_sprite_bytes_and_format` of `tests/c64_asm/test_debug_parts.py`. The
  Go code is new: models that keep the bytes the VIC-II sees, colour limits
  per cell, diff-based undo and change sets. The file formats in
  `internal/gfx/gfxfile` are written from public format descriptions.

- Ported (phase F2): `internal/gfx/source` (graphics data in the source)
  follows `c64_asm/gfx.py` and `c64_asm/gfxpanes.py`: finding the byte
  directive run or C array at the caret, the layouts and number styles, writing
  charsets and screens back in the block's own layout, the dialect guess, unique
  names and new blocks. The cases of `tests/c64_asm/test_gfx.py` and the
  pathological inputs of `tests/c64_asm/test_regex_speed.py` are ported to
  `gfx_test.go` and `speed_test.go`. The Go code is new: hand-written linear
  scanners instead of regular expressions, per-token minimal edits, DASM, BASIC
  DATA lines and binary references (`!binary`, `.binary`, `.import binary`,
  `.incbin`) are written for PageZero. The ROM character set lookup and the
  pane message checks of the plugin are not ported.
- Ported (phase F3, parity audit, see `docs/parity.md`): further cases of the
  plugin tests, each file saying so in its header. From
  `tests/c64_asm/test_basic.py`: `internal/lang/basic/parity_test.go` and
  `lint_test.go` (the checks of `basic.Lint`: missing line targets, names read
  as one variable, keywords inside names, capitals follow `basic.py`
  `analyse` and `variable_problems`); from `test_debug_pro.py`:
  `internal/lang/basic/sys_test.go` (`basic.SysAddress` follows
  `watch.py` `sys_address`), `internal/ide/parity_test.go` and
  `internal/vice/binmon/parity_test.go`; from `test_assemblers.py`,
  `test_ca65.py`, `test_cc65.py` and `test_real_tools.py`:
  `internal/toolchain/parity_test.go`, `parity_real_test.go` and
  `internal/settings/lookup_parity_test.go`; from `test_parse.py`:
  `internal/zpasm/plugin_parse_test.go` and `internal/lang/asm/parity_test.go`;
  from `test_opcodes_map.py`: `internal/c64/memmap/parity_test.go`; from
  `test_gfx_panes.py`: `internal/ui/gfx_parity_test.go`; from
  `test_regex_speed.py`: the idea of `internal/noregexp`.
- Ported (phase F3, disk images): `internal/disk` and the disk target of
  `internal/build` (`disk.go`) follow `c64_asm/main.py` `make_disk` and
  `c64_asm/sprite.py` `disk_name` and `c1541_argv` (a `.d64` with the program on
  it, never written through a symbolic link). The test cases of
  `test_disk_image_command` (`test_debug_parts.py`), `test_build_disk`
  (`test_debugger.py`) and `test_a_symbolic_link_d64_is_not_written_through`
  (`test_plugin.py`) are ported to `internal/disk/disk_test.go` and
  `internal/build/disk_test.go`. The Go code is new: the plugin starts VICE's
  `c1541`; PageZero writes the image itself (BAM, directory, interleave and
  PETSCII names as documented for the 1541 DOS, checked against `c1541` output
  where it is installed).
- Ported (phase F3, C preview parity): the test cases of
  `tests/c64_asm/test_cgen.py` (the rows of a C compile with their C lines,
  cycles, bytes and sums, the cap, the labelled long branch, the command line,
  errors, warnings) and `test_real_ca65.py` (the pane compiles the buffer and
  shows cc65's errors) are ported to `internal/preview/parity_test.go` and
  `internal/preview/real_test.go`, and those of `tests/c64_asm/test_cview.py`
  to `internal/ui/preview_parity_test.go`. The small program of the plugin's
  tests (two functions, a loop, a header line) is rebuilt as an ld65 debug
  file and machine code. The plugin reads cc65's assembly text; the Go code
  does not (see `internal/preview/c.go`).
- Ported (phase F3, C support): `internal/cheaders`. The index of the C
  headers of the toolchain (prototypes with their comments, macros and values,
  register struct layouts) is derived from `c64_asm/cheaders.py`, and its
  tests (`cheaders_test.go`, `describe_test.go`, with the header texts of
  the plugin's tests) are ported from `tests/c64_asm/test_cheaders.py` and the
  hover and completion cases of `tests/c64_asm/test_csupport.py`. The Go code
  is a hand-written linear scanner with no regular expressions and caps on
  files, sizes and entries. The cc65 flags of `internal/lsp/flags.go` (the
  predefined macros and keywords defined away) and `CC65VersionNumber` follow
  `compile_flags` and `version_number` of `c64_asm/cc65.py`
  (`TestParityCompileFlags`); the check on save (`internal/build/check.go`)
  follows `check` of `c64_asm/csupport.py`, with its tests ported from
  `test_csupport.py` and `test_real_cc65.py`.
- Ported (phase F3, language editor): `internal/lang/asm/parse.go`,
  `instr.go` and `directives.go` follow `c64_asm/parse.py` (line reader,
  addressing modes, cycles, ca65 labels) and the instruction titles and
  directive lists of `c64_asm/main.py`; `internal/lang/basic/analyze.go` and
  `describe.go` follow `c64_asm/basicsupport.py` (line and target analysis,
  keyword descriptions, control-code help); `internal/toolchain/sfile.go`
  follows `s_file_is_6502` of `c64_asm/assemblers.py`; `internal/langedit`
  follows the hover, completion, definition and references of
  `basicsupport.py` and `main.py`. The tests `internal/lang/asm/parse_test.go`,
  `internal/toolchain/sfile_test.go` and `internal/langedit/langedit_test.go`
  are ported from `test_basic_plugin.py`, `test_ca65.py` and `test_plugin.py`.
  The code is Go, hand-written scanners with no regular expressions.
- Informed by, not copied: `internal/lang/basic`, `internal/toolchain` and
  `internal/vice`. These follow the behaviour and the design of the plugin
  (what the BASIC tokenizer must accept, how the external assemblers are
  called and their messages read, how VICE is started and reached through its
  binary monitor). They are written in Go for PageZero; no plugin code is
  copied into them.

```
MIT License

Copyright (c) 2026 Marcin Staniszczak and contributors

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## C64 Studio (Georg Rottensteiner)

C64 Studio (https://github.com/GeorgRottensteiner/C64Studio) is licensed under
the MIT License, Copyright (c) 2011 - 2019 Georg Rottensteiner.

- Ported: `internal/foreignproj`. The reader of C64 Studio project and
  solution files (`c64studio.go`) follows the chunk layout of
  `C64Studio/Project/Project.cs`, `Solution.cs` and
  `Common/Common/FileChunk.cs`, and its enumerations of
  `Common/Types/Types.cs` and `CompileTargetType.cs`. The table of BASIC
  macro names (`c64s_macros.go`) is derived from the key table in
  `Common/Types/Types.cs`, and the macro count rule from
  `BasicFileParser.DetermineMacroCount`. The Go code is new, bounded and has
  no regular expressions.

## petcat (VICE)

`petcat` from VICE (GPL-2.0-or-later) is the reference for the BASIC V2 text
format. It was used only as a reference for byte-exact tests: the tests
compare the output of `internal/lang/basic` with what `petcat -w2` and
`petcat -nh -2` produce. No petcat source code is copied into this
repository. The tables of `{control codes}` in
`internal/lang/basic/controlcodes_table.go` were made by running petcat 3.10
and recording which names it accepts and which bytes it prints; they are
facts about its behaviour, not its code.

VICE itself is not part of PageZero. It is a separate program that the user
installs and names in the user settings; PageZero starts it as a separate
process.

## TSB (Tuned Simons' BASIC)

The token tables of TSB and TSBneo in
`internal/lang/basic/dialect_tables.go` are the command tables (`tabbef`) of
the sources at https://github.com/godot64/TSB, MIT License, Copyright (c)
2021 Arndt Dettke. Only the keyword lists and their order were taken (a fact
the $64 tokens depend on), no program code. The table of Simons' BASIC comes
from the output of `petcat -ksimon` (VICE 3.10), see above.
## reSIDfp (libresidfp)

The SID chip emulation is reSIDfp, vendored from **libresidfp 1.3.0**
(https://github.com/libsidplayfp/libresidfp, tag `v1.3.0`, tarball sha256
`f59718432089240dd05aae0db8de9ee583e4992a3ed83ea9c78c4f296a530112`) in
`third_party/libresidfp`. It is licensed under the GPL-2.0-or-later, which is
compatible with the GPL-3.0-or-later of PageZero; the licence text is
`third_party/libresidfp/COPYING`. Copyright 2011-2026 Leandro Nini, 2007-2011
Antti S. Lankila, 1999-2004 Dag Lem (see `third_party/libresidfp/AUTHORS`).
The files are unmodified except for two headers generated from their
templates and one **modification by PageZero**: a small patch that adds a
"voice tap" (a new `VoiceTap.h` and marked hunks, each marked `PAGEZERO PATCH`,
in `Filter.h`, `SID.h`, `SID.cpp`, `residfp/residfp.h` and `residfp/residfp.cpp`)
so that the output of the three voices can be read for the oscilloscope. The
patch is under the same GPL-2.0-or-later and is kept as a diff in
`third_party/patches/libresidfp-voice-tap.patch` (see `third_party/README.md`).
It is called through the thin C interface of `internal/sid/pzsid.h`.

## miniaudio

Audio output uses **miniaudio 0.11.26** (https://github.com/mackron/miniaudio,
tag `0.11.26`, tarball sha256
`838ba55a21c9142adf7b76bdc4351e5cd8b7ae128f46b25ec25f94ae9969c600`) by David
Reid, vendored as `third_party/miniaudio/miniaudio.h`. It is available under
the public domain (Unlicense) or MIT No Attribution, at your choice; the text
of both is at the end of `third_party/miniaudio/miniaudio.h` and in
`third_party/miniaudio/LICENSE`. The file is unmodified.

## Lucide icons

The icons of the window (toolbars, close buttons, check marks, menus) are
from **Lucide** (https://lucide.dev), npm package `lucide-static` 1.89.0
(tarball sha256
`48d3567cd108d28ce6ac71d088d68e5e9aa672eb46443d66c62d736db620b606`). Only
the icons PageZero uses are included: their SVG files are vendored unchanged
in `third_party/lucide/icons/` and turned into path data in
`internal/ui/icons/lucide.go` by `tools/lucide`. Parts of Lucide come from
Feather (MIT); the licence of the package:

```text
ISC License

Copyright (c) 2026 Lucide Icons and Contributors

Permission to use, copy, modify, and/or distribute this software for any
purpose with or without fee is hereby granted, provided that the above
copyright notice and this permission notice appear in all copies.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES
WITH REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF
MERCHANTABILITY AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR
ANY SPECIAL, DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES
WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN AN
ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT OF
OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS SOFTWARE.

---

The following Lucide icons are derived from the Feather project:

airplay, alert-circle, alert-octagon, alert-triangle, aperture, arrow-down-circle, arrow-down-left, arrow-down-right, arrow-down, arrow-left-circle, arrow-left, arrow-right-circle, arrow-right, arrow-up-circle, arrow-up-left, arrow-up-right, arrow-up, at-sign, calendar, cast, check, chevron-down, chevron-left, chevron-right, chevron-up, chevrons-down, chevrons-left, chevrons-right, chevrons-up, circle, clipboard, clock, code, columns, command, compass, corner-down-left, corner-down-right, corner-left-down, corner-left-up, corner-right-down, corner-right-up, corner-up-left, corner-up-right, crosshair, database, divide-circle, divide-square, dollar-sign, download, external-link, feather, frown, hash, headphones, help-circle, info, italic, key, layout, life-buoy, link-2, link, loader, lock, log-in, log-out, maximize, meh, minimize, minimize-2, minus-circle, minus-square, minus, monitor, moon, more-horizontal, more-vertical, move, music, navigation-2, navigation, octagon, pause-circle, percent, plus-circle, plus-square, plus, power, radio, rss, search, server, share, shopping-bag, sidebar, smartphone, smile, square, table-2, tablet, target, terminal, trash-2, trash, triangle, tv, type, upload, x-circle, x-octagon, x-square, x, zoom-in, zoom-out

The MIT License (MIT) (for the icons listed above)

Copyright (c) 2013-present Cole Bemis

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## llvm-mos SDK (test fixtures)

`internal/debuginfo/testdata/llvm_real/*.elf` and `*.prg` are the output of
the llvm-mos SDK 23.4.0 (clang 24.0.0git, https://github.com/llvm-mos/llvm-mos-sdk)
for a small synthetic program. The linked files contain code of the SDK's
C library and C64 runtime, and the compiler's DWARF information. llvm-mos and
its SDK are licensed under the Apache License 2.0 with LLVM Exceptions
(some SDK parts under MIT or similar permissive terms), which is compatible
with GPL-3.0. The files are used only by the tests of the debug information
reader; the compiler is not part of PageZero and not distributed with it.
The `testdata/oscar64_real` files are the output of oscar64 1.32.273
(https://github.com/drmortalwombat/oscar64, GPL-3.0) for the same program;
they hold addresses, names and line numbers, and the program's own code.

## RECOIL (FLI file layouts and the NUFLI decoder)

The file layouts of the FLI family in `internal/gfx/gfxfile/fli.go` and
`nufli.go` (FLI Designer, FLI Graph, AFLI-editor, Hires FLI Designer,
Gunpaint, Funpaint and the NUFLI Editor: offsets, sizes, the Gunpaint line backgrounds, the Funpaint
RLE) and the NUFLI decoding in `internal/gfx/nufli.go` (screen and sprite
addressing, the sprite colour tables) are derived from RECOIL by Piotr Fusik
(https://github.com/pfusik/recoil, `recoil.fu`), which is licensed under the
MIT License:

    Copyright (c) 2009-2026 Piotr Fusik

    Permission is hereby granted, free of charge, to any person obtaining a
    copy of this software and associated documentation files (the
    "Software"), to deal in the Software without restriction, including
    without limitation the rights to use, copy, modify, merge, publish,
    distribute, sublicense, and/or sell copies of the Software, and to permit
    persons to whom the Software is furnished to do so, subject to the
    following conditions:

    The above copyright notice and this permission notice shall be included
    in all copies or substantial portions of the Software.

    THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS
    OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF
    MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN
    NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM,
    DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR
    OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE
    USE OR OTHER DEALINGS IN THE SOFTWARE.

The Go code is written for PageZero; no RECOIL code is included as is.

## Memory cell documentation (`internal/memdoc`)

The texts in `internal/memdoc/data/c64/` are written for PageZero, in English
and Polish. No text, table or listing was copied from a book, a ROM
disassembly or another project. The data records facts about the machine,
which are not subject to copyright: addresses, the names programmers use for
them, bit positions, and what the hardware does. The names follow the
conventions of "Mapping the Commodore 64" (Sheldon Leemon, COMPUTE! Books,
1984), the Commodore 64 Programmer's Reference Guide (Commodore, 1982), and
the labels of the widely circulated commented BASIC and KERNAL ROM listings;
the names of the C64 Studio plugin's `c64map.py` (MIT, see above) were the
starting point of the zero page list.

The addresses of the ROM routines were checked by disassembling the ROM images
of a VICE installation on the developer's machine (the 901226-01 BASIC and
901227-03 KERNAL images), and the register map against VICE's `c64mem.sym`
label file (GPL). The images and the label file were only read; nothing of
them is part of this repository.

The routines between the well-known entry points (about 130 in the BASIC ROM
and 100 in the KERNAL chip) were found by reading the same ROM images with the
disassembler of `internal/m6502` (`internal/memdoc/romscan_test.go`), and every
BASIC and KERNAL entry has a description in prose, in English and Polish, that
was written by hand from that disassembly: what the routine is for, its
inputs and outputs, its side effects and its notable callers. The commented
disassemblies that are published were looked at for their licences and not
used: the `mist64/c64ref` repository is BSD-2-Clause for its own scripts, but
it collects listings by Commodore, Microsoft, Lee Davison, Bob Sander-Cederlof,
Marko Makela and others, whose terms differ or are not stated, so none of
their text was copied. The tests check the structure (every entry starts at an
instruction, none ends inside one, no routine lacks an entry) when the ROM
images of a VICE installation are present, and in every run that every entry
has a text of its own in both languages.

## Commander X16 (`internal/x16`, X16 BASIC, x16emu)

The X16 BASIC word lists in `internal/lang/basic/machine_x16.go` (the order
of the statements and functions, which gives their token numbers) were taken
from the token tables of the x16-rom source (`basic/token2.s` and the
`reslst2`/`reslst3` tables), which are among the BASIC *additions* that the
x16-rom licence puts under the 2-clause BSD licence:

    Copyright (c) 2019 Michael Steil

    Redistribution and use in source and binary forms, with or without
    modification, are permitted provided that the following conditions are
    met:

    1. Redistributions of source code must retain the above copyright
       notice, this list of conditions and the following disclaimer.

    2. Redistributions in binary form must reproduce the above copyright
       notice, this list of conditions and the following disclaimer in the
       documentation and/or other materials provided with the distribution.

    THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS
    IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED
    TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A
    PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
    HOLDER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
    SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT LIMITED
    TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE, DATA, OR
    PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY THEORY OF
    LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT (INCLUDING
    NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS
    SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.

No code of the Commodore KERNAL or the Microsoft BASIC in the x16-rom
(commercial licences) was copied. The KERNAL call names and addresses
(`internal/x16/kernal.go`), the register names of the VIAs, VERA, the YM2151
and the emulator, and the memory map are facts about the machine, taken from
the X16 documentation (`x16-docs`, which states no licence) and the x16-rom
include files; the help pages and memory descriptions in English and Polish
were written for PageZero. The x16emu options and its lack of a remote
debugging interface were read from the x16-emulator source (2-clause BSD,
same copyright). PageZero only starts x16emu as a separate program; no ROM
image is part of this repository.

## gopher-lua and Lua 5.1 (user scripts)

User scripts (`internal/scripts`) run on **gopher-lua v1.1.1**
(https://github.com/yuin/gopher-lua), a Lua 5.1 interpreter in Go, linked as a
Go module (not copied into this repository). Its licence:

```
The MIT License (MIT)

Copyright (c) 2015 Yusuke Inuzuka

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

The pattern matcher and `string.format` of the sandbox
(`internal/scripts/strlib.go`) are a Go port of the matching code of
`lstrlib.c` of **Lua 5.1.5** (https://www.lua.org), Copyright (C) 1994-2012
Lua.org, PUC-Rio, under the same MIT terms as above (with that copyright
line). The port adds a depth limit, a deadline check and size limits.

## AppImage runtime (Linux release files)

Each `pagezero-<version>-linux-{x86_64,aarch64}.AppImage` starts with the
AppImage **type-2 runtime** (https://github.com/AppImage/type2-runtime, release
`20251108`, `runtime-x86_64` and `runtime-aarch64`), copied unchanged into the
file at the start of the build; the PageZero files follow it as a SquashFS
image. The runtime is a small program that mounts the image (through FUSE) or
unpacks it, then runs `AppRun`. The release tool downloads it at the pinned
version and checks its SHA-256 before use (`tools/release/appimage.go`,
`docs/release.md`); it is not stored in this repository. The image is built
with **appimagetool 1.9.1** (https://github.com/AppImage/appimagetool); that
program is only a build tool and is not shipped.

Licence: the type-2 runtime is published under the MIT licence (Copyright (c)
2004-23 probonopd; https://github.com/AppImage/type2-runtime/blob/main/LICENSE).
Its upstream LICENSE file states that the runtime executable contains
statically linked code from these third party libraries, whose licences apply
to that part of each AppImage:

- musl libc (https://git.musl-libc.org/cgit/musl/tree/COPYRIGHT)
- libfuse (https://github.com/libfuse/libfuse/blob/master/LGPL2.txt)
- squashfuse (https://github.com/vasi/squashfuse/blob/master/LICENSE)
- libzstd (https://github.com/facebook/zstd/blob/dev/LICENSE)
- zlib (https://zlib.net/zlib_license.html)

PageZero does not modify any of it. The source of every part is available from
the upstream release page named above and from the projects listed.

## Go modules and embedded fonts

The binary links Go modules (Gio, BurntSushi/toml, go-i18n, golang.org/x/*,
go-text/typesetting and their dependencies), each under its own license; they
are listed in `go.mod` and `go.sum` and are not copied into this repository.

Gio itself is not taken from the module cache: `third_party/gioui.org` is a copy
of `gioui.org` v0.10.3 (Unlicense OR MIT; the license text is in its `LICENSE`)
that the root `go.mod` uses through a `replace`. **It is modified**:
`app/os_wayland.go` keeps the drag and drop offers instead of destroying them,
so that drags are not cancelled on wlroots compositors, and
`app/os_macos.go` converts window sizes with the scale of the window's own
screen. The changes are `third_party/gioui.org/pagezero-wayland-dnd.patch` and
`third_party/gioui.org/pagezero-macos-scale.patch`, explained in
`third_party/gioui.org/PAGEZERO.md`. `app/os_macos.go` also types held keys
without the input method (new files `app/keyrepeat.go` and
`app/keyrepeat_test.go`, `third_party/gioui.org/pagezero-macos-keyrepeat.patch`)
and skips the redraw on a screen change when the scale stays the same
(`third_party/gioui.org/pagezero-macos-screenchange.patch`), and asks for a
redraw instead of drawing at the start of a full screen transition (new file
`app/fullscreen_test.go`, `third_party/gioui.org/pagezero-macos-fullscreen.patch`).
`widget/editor.go`
gives an editor an accessible name (`Editor.SemanticLabel`,
`third_party/gioui.org/pagezero-editor-label.patch`). `io/input` clears the
arrays the input router reuses between frames, so that a closed widget is not
kept alive (new file `io/input/release_test.go`,
`third_party/gioui.org/pagezero-router-stale-tags.patch`), and `Source.FocusTag`
(in `io/input/router.go`) returns the tag that holds the keyboard focus
(`third_party/gioui.org/pagezero-router-focus-tag.patch`). `text/lru.go` and
`text/shaper.go` bound the glyph path cache by an estimate of its bytes as well
as by its entry count (`third_party/gioui.org/pagezero-glyph-cache-bytes.patch`).
The notices of the original files are kept.

The native file and folder dialogs (File > Open File, Open Folder, Save As)
use `gioui.org/x/explorer` (Unlicense OR MIT, the same terms as Gio itself).
Its platform dependencies are linked only where they are needed:
`github.com/godbus/dbus/v5` (BSD-2-Clause, the desktop portal on Linux),
`github.com/go-ole/go-ole` (MIT, Windows) and `git.wow.st/gmp/jni`
(BSD-3-Clause, Android only, so not in the desktop builds).
The Go Mono, Go Regular and Go Bold fonts (Copyright 2016 Bigelow & Holmes
Inc. and Y&Y Inc., BSD-3-Clause like the Go project; dialog titles, headings
and bold text use Go Bold) embedded in the UI come from
`golang.org/x/image` and `gioui.org/font/gofont`.

The macOS menus show the key symbols of Apple's own menus (Control, Option,
Shift, Command, Return, Delete, Escape, Tab, arrows, Page Up and Down, Home
and End). The Go fonts lack them, so `internal/ui/fontglyph/glyphs.ttf` is a
subset of 17 glyphs of JetBrains Mono Regular v2.304 (Copyright 2020 The
JetBrains Mono Project Authors, https://github.com/JetBrains/JetBrainsMono),
licensed under the SIL Open Font License 1.1; the licence text is
`internal/ui/fontglyph/OFL.txt`. The subset is a Modified Version in the OFL's
sense: only glyph outlines and metrics were kept (no layout features, no
hinting), made with fonttools `pyftsubset`; the exact command is in
`internal/ui/fontglyph/fontglyph.go`. It is used only for runes the Go fonts
lack. Source: the release zip `JetBrainsMono-2.304.zip`, sha256
`6f6376c6ed2960ea8a963cd7387ec9d76e3f629125bc33d1fdcd7eb7012f7bbf`.

The word list and stack effects of durexForth in `internal/lang/forth/words.go`
and in the Forth help pages follow the manual of durexForth (Copyright (c)
2008 Johan Kotlinski, Mats Andren; 2012 Kevin Lee Reno; 2017 Corey Minter; MIT
licence, https://github.com/jkotlinski/durexforth). The descriptions are
written for PageZero. The durexForth cartridge itself is never part of
PageZero; the user supplies it (or downloads it from the Tools window).

The MEGA65 Open-ROMs (https://github.com/MEGA65/open-roms; Copyright Paul
Gardner-Stephen, 2019; Copyright Roman Standzikowski (FeralChild64),
2019-2021) are never part of PageZero, and PageZero does not download them.
When no MEGA65 ROM is set, PageZero asks Xemu (xmega65 `-useinitrom`) to
use the init ROM built into Xemu itself, the Open-ROMs of mega65-core 0.97
("Open-ROMs 210824", the same bytes as `bin/mega65.rom` at commit
f9a1bab1fddc99aeb872ca7c15dac71197c86ac7). They are licensed under the GNU
Lesser General Public License, version 3 or later; some BASIC files are
under the MIT licence (Copyright (c) Microsoft Corporation); the source is
at https://github.com/MEGA65/open-roms, and the built ROM is distributed
inside Xemu (https://github.com/lgblgblgb/xemu, GPL-2.0-or-later). PageZero only
recognises that image by its SHA-256 when a user locates it as a file.

The replacement MEGA65 onboarding utility PageZero gives Xemu
(`-extonboard`, `internal/xmega65/profile.go`) is PageZero's own code.

No ROM data (C64 KERNAL, BASIC or character ROMs) is part of this repository.
