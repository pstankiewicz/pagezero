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

## Go modules and embedded fonts

The binary links Go modules (Gio, BurntSushi/toml, go-i18n, golang.org/x/*,
go-text/typesetting and their dependencies), each under its own license; they
are listed in `go.mod` and `go.sum` and are not copied into this repository.
The Go Mono and Go Regular fonts embedded in the editor come from
`golang.org/x/image` and `gioui.org/font/gofont`.

No ROM data (C64 KERNAL, BASIC or character ROMs) is part of this repository.
