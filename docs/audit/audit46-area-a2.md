# Audit 46, area A2 (build, LSP, coverage, image writers, encyclopedia runner, MCP debug and build tools)

Tree: f28-int at 7f575a76 (branch f70-audit-a2), read-only for product code. Paths are repo-relative. macOS only. The GUI was not launched and no real VICE was used. The sweep was cut by the turn budget, so the "Not checked" list is long.

## Scope and method

- `internal/disk` writers: `writer.go` (D64 layout, BAM, directory), `image.go` limits through the public API, `t64.go`, `tap.go` readers; `internal/build/disk.go` (atomic write, link refusal), `tape.go`.
- `internal/lsp`: `frame.go`, `client.go`, `proc.go`, `flags.go`, the diagnostics path of `manager.go`.
- `internal/coverage/coverage.go`.
- `internal/mcp`: `protocol.go`, `debug.go`, `buildtools.go`, `tools.go` (trust).
- `internal/build`: `build.go` (confine, stale output), `incr.go` (cache folder), `deps.go`, `pack.go`, `zpasm.go` write helper.
- The encyclopedia snippet runner (`internal/ui/encwin.go`, `encRunStep`).

Probes (temporary, deleted before the commit):

- MCP: a mutation loop for 30 s (4.56 million inputs, seeded with initialize, tools/list and calls of read_file, write_file, read_memory, set_breakpoint, build, cancel, batch, bad ids and bad params, plus `..\` and structural characters) against `Server.handle` of a trusted rig with fake VICE and a fake debugger. No panic, no hang, no write outside the project. Note that most mutations die in the JSON parser; the deeper tool code saw fewer inputs.
- Image readers: a Go fuzz target over `disk.Read`, `OpenT64` and `OpenTAP` (with `Entries` and `Export`), seeded with a D64, a short D64, a hand-built T64 and a hand-built TAP, 30 s, 2.4 million executions, no crash. A first run seeded only with the 175 KB D64 looked stuck at 0 executions per second for 20 s; that was the fuzz engine minimising, not a hang (a 20 000-input timed loop of all three readers found nothing over 200 ms, none over 3 s).
- Writer limits through the public API: 144 files of 0 bytes, 144 files of 1 byte, 145 files, 10 files, a file of exactly the capacity (664 blocks, 168 656 bytes), capacity plus 1, capacity minus 1, and 400 zero-byte files on D64, D71 and D81. All read back through `disk.Read` with the right entry count and free blocks (full disk: 0 free; 144 empty files: 520 free). The zero-byte file takes one block, as on a real drive.

## Key findings (read first)

- Totals: BUG 0, PROBLEM 3, PROPOSAL 4.
- The image writers are sound at every limit tested; no finding there except the wrong number in a D81 error text (PROBLEM 1).
- PROBLEM 2 (S): the MCP server runs one tool at a time, so `stop` and `pause` wait behind a `wait_stop` or a `run`.
- PROBLEM 3 (S, by reading): `coverage.Compute` can be made slow by a debug info with many large line ranges.
- Sockets and programs: the MCP server has no listener. `run` starts only the trusted project's own target through the controller; nothing in the tool arguments names a program. LSP programs come from settings only (`lsp/proc.go:27`).

## PROBLEM 1: "directory is full (144 entries)" is also shown for D81 (S)

`internal/disk/disk.go:54` (`ErrDirFull`), returned by `internal/disk/writer.go:117` (`Add`) with `MaxFiles(D81)` = 296 (`writer.go:229`).

Proof (probe): adding 400 files to a D81 writer accepted 296 and then failed with "directory is full (144 entries)". The limit is right, the text is wrong, and it reaches the build problem list through `addDiskError`.

Fix: wrap with the real limit in `Add` (`fmt.Errorf("directory is full (%d entries): %w", MaxFiles(w.format), ErrDirFull)`), keep the sentinel for `errors.Is`. Check the i18n key if the text is translated. Size S.

## PROBLEM 2: MCP tools run one at a time, so `stop` and `pause` queue behind a wait (S)

`internal/mcp/protocol.go:410` (`runTool` takes `s.sem`, capacity 1), `internal/mcp/debug.go:375` (`wait_stop`, up to 30 s) and `:139` (`run`, up to 5 minutes while building).

Scenario: the agent calls `wait_stop` with 30 s to see whether a breakpoint hits, sees it will not, and wants to `pause` or `stop`. A second call waits for the slot. Only `notifications/cancelled` for the first call frees it; many clients send it only on their own timeout. In the same way a `run` of a slow build holds the slot for up to 5 minutes and a `stop` cannot abort it (the code in `run` calls `ctl.Stop()` only after the wait).

Fix: let `stop`, `pause`, `ping`-like read tools (`registers` needs a stopped program anyway) skip the slot, or make the wait tools give the slot back on the arrival of any other call (wake channel). Size S. By reading; the serialisation itself is documented in the comment of `Server.sem`.

## PROBLEM 3: coverage report cost is the product of ranges and address span (S, by reading)

`internal/coverage/coverage.go:176` to `:181`. For each line range the loop walks `lr.Start` to `lr.End` (up to 65 536 addresses). The debug info is bounded by the file the toolchain wrote, but a hostile or broken assembler listing with many ranges of 64 KB each costs ranges times 65 536 steps (100 000 ranges is 6.5 billion steps), on the UI thread if the report is built there. `MaxFiles` and `MaxLinesPerFile` cap the output, not this loop.

Fix: build a prefix maximum per line is not possible, but a per-address "owner" pass is: sort ranges, or cap the total steps (for example stop after 4 million steps and set `Truncated`). Size S. Not proved: I did not build such an info.

## PROPOSAL 1: a failed disk or tape build deletes the last good image (S)

`internal/build/disk.go:23-27` (`os.Remove(output)` before any program is built), `internal/build/build.go:341` (the same for every target). The comment says the removal proves that the current build wrote the file. The cost: a typo in a data file name or one failing program deletes the D64 that worked a minute ago, and the user may be running or comparing it. Atomic write itself is right (`disk.go:151-182`: temp file in the same folder, close, chmod, rename, temp removed on failure; the link and non-regular output are refused first).

Fix: keep the old file until the new one is renamed over; prove freshness with the result (`res.Output` set only on success), not with the absence of a file. Size S.

## PROPOSAL 2: MCP breakpoints have no cap (S)

`internal/mcp/debug.go:259` (`setBreakpoint`), `internal/ide/breakpoints.go:176` (`Toggle`, sorted insert, O(n) per call). Address breakpoints are bounded by 65 536, but file and line breakpoints are not: a file text up to 4096 characters (`maxPathArg`) and a line up to 1 000 000 make an unbounded set, and the file need not exist. An agent loop adds them for ever (each call costs O(n), so n calls cost O(n squared)), and they are given to VICE at the next run.

Fix: refuse above a number (for example 1000) with a clear message; require the file to exist in the project. Size S.

## PROPOSAL 3: `PackFile` writes its output in place and removes the old one first (XS)

`internal/build/pack.go:253` (`_ = os.Remove(r.Out)`, the packer then writes `r.Out` itself) and `:236` (`os.WriteFile(r.Out+".in")`, follows a link, 0600). The only caller found is `internal/packcmp/compare.go:136`, which uses a scratch folder (not checked), so the risk is small. `Build` itself uses a temp file and a rename (`pack.go:144`). Fix: give the packer a temp name and rename on success, as `Build` does. Size XS. By reading.

## PROPOSAL 4: LCOV `SF:` lines trust the path text (XS)

`internal/coverage/coverage.go:254`. The path comes from the assembler's debug info; one with a line break would add a forged record. Paths are normally clean and the consumer is the user's own tool. Fix: skip or escape paths that contain a control character. Size XS. By reading.

## Checked and clean

- Image writer (`writer.go`): directory sectors 1 then interleave 3 on track 18 (up to 18 sectors, 144 entries); first sector of a directory entry set to 0/0 for entries after the first; end-of-chain byte `len+1`; zero-byte file is one block with `sec[1] = 1`; BAM free counts and bits come from the same `used` table as the chains; files never use track 18; chain tracks wrap 17 down, 19 up as DOS does; duplicate names refused after PETSCII mapping; the per-file capacity check and the real layout agree at capacity minus 1, equal and plus 1. D71 and D81 go through `Create`/`AddFile`. Error bytes appended for 35 and 40 tracks.
- Readers: `disk.Read`, `OpenT64`, `OpenTAP` take every size, count and offset from the data, cap the number of items (`maxT64Items`, `maxTapEntry`, `maxTapStore`, `maxTapSeq`), and passed 2.4 million fuzz inputs. TAP post-processing loops are linear.
- LSP framing (`lsp/frame.go`): `Content-Length` is digits only, at most 10 digits, at most 16 MB; two different values are refused; headers are capped at 8 KB all together (the reader buffer is larger so the cap applies first); a bare LF is tolerated; the body buffer grows with the data that arrives, so a lying length does not allocate 16 MB. A frame error closes the connection (`client.go:99`), fails all waiting calls and the manager restarts with back-off. A hung server that stops reading: the writer queue (256) fills, `enqueue` returns `ErrBusy`, and `didChange` closes the client (`manager.go:380`); two missed answers in a row restart it (`manager.go:868`). Panics in handlers fail the connection, not the IDE. Server-sent file URIs are checked by `URIToPath` (file scheme only, host only on Windows, no NUL, 4096 characters) and used only as lookup keys of open documents or for hiding a diagnostic.
- LSP process: program from settings, never from a project; stderr tail capped at 4 KB and 400 characters.
- `compile_commands.json` and `compile_flags.txt`: written atomically (temp file and rename; a link at the target is replaced, not written through). `compile_flags.txt` is not written when anything exists at the name (`Lstat`).
- MCP protocol: line cap 1 MB with a drop-and-answer for a longer line; batches refused; ids must be string or number; duplicate in-flight ids refused; at most 8 pending calls; panic in a tool becomes an error result; cancel works; the end of input drains with a 2 s grace and a 10 s cap, then `Close` shuts VICE (`protocol.go:196`). Every tool except the three info tools goes through `trust()`.
- MCP debug tools: `read_memory` length 1 to 4096 and the range ends at $FFFF; `wait_stop` 1 to 30 s; breakpoint file text goes through `CheckRelPath` after `\` to `/`; step mode is an enum; `run` refuses a second program.
- Cache folder `.pagezero` (`incr.go:343-367`): a link or a file in its place is refused, `.gitignore` made once, cache read capped.
- Dependency scan (`deps.go`): includes are resolved with `Rel` then `Resolve`, so links stay inside the project; the scan reads at most `maxDepScanBytes`; depth capped.
- Encyclopedia runner (`encwin.go:657`): temp folder removed when extract, load or start fails and when the next step replaces it; the job is started without `Trusted`.
- Windows and CRLF in what was read: `\` to `/` in breakpoint files, include names and coverage paths; `URIToPath` drive and UNC forms; `failureText` drops `\r`.

## Not checked

- `internal/build`: `c.go`, `prog8.go`, `mospeed.go`, `trse.go`, `trackmo.go`, `cart.go`, `machinescope.go`, `tiles.go`, `vars.go`, `logo.go`, `check.go` were not read beyond the greps; the Spindle and loader disk paths not run.
- `internal/cart` (CRT writer) and `internal/disk` `t64write.go`, `tapwrite.go`, `rel.go`, `partition.go`, `format.go`: not read; their atomicity depends on the callers, which were not traced (grep shows no direct file writes inside `internal/disk` or `internal/cart`).
- D71/D81 `AddFile` internals and BAM for 40 tracks with error bytes; `image.go` was exercised only through the public API.
- `internal/lsp/manager.go` restart and back-off logic, `hover.go`, `position.go` (UTF-16 offsets with CRLF and astral characters); the clangd download or cache code.
- `internal/mcp/info.go`, `tools.go` schema validation (`decode`, `addr.parse`); read_memory on a running program; `notifications/cancelled` id matching of `1` against `1.0`.
- A FIFO or device named as a source or data file: `deps.go:104` opens it without a regular-file check (`resolve` checks, the entry files may not); not tried.
- Real VICE runs, the GUI, Windows and Linux.
