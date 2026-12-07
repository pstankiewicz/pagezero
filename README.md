# PageZero

A standalone, lightweight IDE for the Commodore 64 — and nothing else.

*Everything for the C64. Nothing else.*

PageZero aims to be a single native binary for Windows, Linux and macOS
(amd64 and arm64) covering the whole C64 workflow: BASIC V2 and structured
BASIC, 6502 assembly (built-in assembler plus ACME, 64tass, KickAssembler,
ca65), C (cc65, oscar64, llvm-mos), Prog8, graphics and sprite editors, SID
playback, disk images, and a source-level debugger on top of VICE (binary
monitor over TCP on 127.0.0.1). It is written in Go with the Gio GUI toolkit
and has hard performance budgets (cold start under 300 ms, under 60 MB RAM
without a project, 0 % CPU when idle) checked in CI.

PageZero is the successor of the C64 Studio plugin for the Untitled 3000
editor.

## Status

Phase F0, milestone M1: a plain text editor with syntax colouring for
BASIC V2 (petcat text) and 6502 assembly. It opens one file given on the
command line, edits it (selection, clipboard, undo/redo, auto-indent) and
saves it with Ctrl+S / Cmd+S, keeping the file's line endings. No
projects, builds or VICE yet.

## Building

Go (the version in `go.mod`) is required. Gio needs a C compiler on macOS
and Linux, and on Linux the Wayland/X11/Vulkan development packages listed
in `.github/workflows/ci.yml`.

```sh
go build -o dist/pagezero ./cmd/pagezero
dist/pagezero game.bas
go test ./...
go run ./tools/bench -bin dist/pagezero   # light-weight budgets
```

The full specification (in Polish, version 1.0) is in
[`docs/spec-pl.md`](docs/spec-pl.md).

## Notes

- C64 ROM images are never part of this repository or any release package.
  PageZero uses the ROMs from the user's own VICE installation.
- No telemetry, no accounts, no background updates without consent.

## Licence

PageZero is free software: you can redistribute it and/or modify it under the
terms of the GNU General Public License as published by the Free Software
Foundation, either version 3 of the License, or (at your option) any later
version (GPL-3.0-or-later). See [`LICENSE`](LICENSE).
