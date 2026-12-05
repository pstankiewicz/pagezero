# Test data of the external providers

Everything here is synthetic. The files were written by hand after the
documented formats; none of them was produced by the tool it is named after.
They are small on purpose and describe one invented program (`main` at
`$080d`, 39 bytes, and `bump` at `$0834`, 20 bytes; `fake_test.go` builds the
machine code that matches).

| File | Models | Documented in |
| --- | --- | --- |
| `cc65/main.dbg` | the file `ld65 --dbgfile` writes (C lines with `type=1`, `_name` scopes, labels) | `internal/debuginfo/ld65.go` |
| `oscar64/main.dbj` | the JSON file `oscar64 -g` writes (`memory`, `functions` with `lines`) | `internal/debuginfo/oscar64.go`, `docs/c-compilers.md` |
| `prog8/main.asm` | the 64tass source prog8c generates, with its `; source: file:line` comments (`@SRC@` stands for the folder of the entry) | `internal/debuginfo/prog8.go` |
| `prog8/main.lines.lst` | the 64tass listing with `--line-numbers` | `internal/debuginfo/tass.go` |
| `mospeed/main.dbg` | the file `MoSpeedCL -generatesrc=true` writes next to the program (`<n>\t.$<hex addr>\t<assembly>`, with `LINE_<n>:` labels); the program is `mospeedImage` in `fake_test.go`, for the BASIC source of `mospeed_test.go` | `internal/toolchain/mospeed.go` |

llvm-mos has no file here: its ELF file with DWARF is built by
`internal/debuginfo/elftest`.

The tests run the test binary under the names of the tools (see
`fake_test.go`), so the command lines, the temporary folder, the caps, the
timeout and the line mapping are tested without the real tools. The real
tools are tested only when `PAGEZERO_PREVIEW_TOOLS=1` is set and the tool is
installed (`real_test.go`).
