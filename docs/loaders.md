# IRQ loaders and trackmo builds (roadmap item 18)

Research of 2026-12-16, from the official sources. PageZero embeds and
vendors none of these tools: it runs the one the user installed (Tools
window: Locate, or Install under the usual rules).

## Spindle 3.1 (lft) - integrated

- Home: https://www.linusakesson.net/software/spindle/ (Spindle v3 page).
- Licence: MIT for the sources (COPYING in the archive, Copyright 2013-2022
  Linus Akesson). The README asks for credit ("Loader by lft") in demos.
- Release: https://hd0.linusakesson.net/files/spindle-3.1.zip (977096
  bytes, SHA-256
  4abbf757ed550d1da7aac3d9f04cf10566a1f6e9079780e02f84cfd4a164431b,
  measured here by downloading it).
- The archive holds prebuilt binaries for Linux x86_64, Linux i386 and
  Windows (`spin.exe`, 32-bit) under `prebuilt-binaries/`; none for macOS.
  macOS: build from source (`make` in `src`, needs the `xa` assembler);
  the user then uses Locate.
- Tools: `spin` (script of files and load addresses to a .d64), `pefchain`,
  `mkpef`, `pef2prg` (the effect framework, a different workflow built on
  `.efo` effects).
- CLI of `spin` (from `src/spin.c` of 3.1): `spin [options] script`.
  `-o file` output (default disk.d64), `-F` 40 tracks, `-q` squeeze,
  `-e hex` entry point, `-r hex` resident page (default 02), `-b hex`
  buffer page (03), `-z hex` zero page area (f4), `-t title`, `-i id` (two
  characters), `-a dirart`, `-d hex` directory entry of the PRG, `-v`
  verbose, `-V` prints "Spindle 3.1 by lft, https://..." on stderr and
  exits 0.
- Script format (handbook 1.2, `load_script`): one chunk per line:
  `file [load [offset [length]]]`, numbers hex (`0x`, `$` accepted, `+`
  decimal), file name optionally in double quotes, `#` or `;` comment,
  a blank line starts a new paragraph. The first paragraph is loaded by the
  boot program; each later paragraph is one loader call (`jsr $0200`). Load
  address omitted or 0 takes the first two bytes of the file. Line buffer is
  256 bytes. File names are opened relative to the working directory, so
  PageZero runs `spin` in the project folder with project-relative paths.
- Errors: `err()`/`errx()` on stderr, `spin: message`, exit status 1; no
  line numbers.
- Decision: integrated as `loader = "spindle"` on a disk target. Seek
  labels (`1:` lines), directory art and multi-side disks are not exposed.

## Sparkle 3.4 (Sparta/OMG) - qualifies, not integrated yet

- Source and releases: https://github.com/spartaomg/SparkleCPP (the old
  `Sparkle` and `Sparkle2` repositories are the Windows-only VB.NET
  versions and are no longer updated).
- Licence: BSD-3-Clause (LICENSE, Copyright 2019-2026 Sparta/OMG).
- Release v3.4: Sparkle3.4.zip, 3047620 bytes, SHA-256
  f6e15fb8088587a8d363c1afaa543c191d98dae951b767aaf36c99b3885c867f
  (matches the GitHub digest). Binaries: `bin/windows_static/Sparkle.exe`,
  `bin/linux_amd64_static/sparkle`, `bin/macos_monterey127_intel/sparkle`
  (Intel only).
- CLI (from `Source/sparkle.cpp` `main`): `sparkle script.sls [-p a|e]`
  (`-p` pauses on exit and waits for Enter, so never pass it; stdin must
  not be a terminal). The output name comes from the script (`Path:`),
  relative to the script.
- Script format: tab-separated keys (`Path:`, `Header:`, `ID:`, `Name:`,
  `Start:`, `Tracks:`, `DirArt:`, `ProdID:`, `SpinDown:`, `Config:`,
  `File:`, `Script:` ...), bundles of files, with its own load address
  rules. The bundle and Config semantics need the 3.4 manual (a PDF) to be
  generated with confidence, and the macOS build is Intel only.
- Decision: qualifies (licence and CLI confirmed), left for a later round;
  the target model (`loader = ...`) has room for it.

## Krill's loader (Plush) - not a build tool

- Home: CSDb (release 226124, repository version 194, 2022-11-24):
  https://csdb.dk/getinternalfile.php/238373/loader-v194.zip (2027215
  bytes, SHA-256
  c273980bb81eb5b16e6163869cec147fc76e27bdba6d03e8a3438b8251aa00f1).
- Licence: BSD-3-Clause (README, Copyright 2022 Gunnar Ruthenberg).
- It is a source library (ca65/ld65, a Makefile, cc1541 and cruncher
  sources) that the demo links into its own code; there is no command that
  turns a list of parts into a disk. No stable CLI to wrap, and the
  download is a CSDb file, not a release with a checksum.
- Decision: not integrated.
