# Audit 53, area B (memory, leaks and start-up cost)

Branch f90-audit-b from f28-int (e550e845). Read-only except this file. No GUI run. `tools/bench` was not run: load average was 53 (limit 20). Numbers below are Go heap numbers from headless rig tests (`internal/ui` harness, `runtime.MemStats`, `-memprofilerate=1` heap profiles), not process RSS. Probe tests (`zz_probe53b_*_test.go`) were deleted before the commit.

## Totals

B53-B (bugs): 0. B53-P (problems): 5 (M 2, S 3). B53-R (proposals): 2. No leak found: the three UI soak tests pass and every probe cycle plateaus.

## Method

- Start-up: heap after `runtime.GC()` before and after `newState` plus 5 frames; heap profile (inuse_space) of the same.
- 50-file project: `soakProject` (the soak and bench shape), open folder, open all 50 files in tabs, `assistFresh` on each doc, settle; heap after GC, after visiting every tab, and after close.
- Leaks: `go test ./internal/ui -run TestSoak` (project open/edit/close x30, big file split/vim/find, panels git/settings/help/tutorial); own cycles for Build+Run+Stop with the fake VICE (60 cycles); 15 panels opened and closed twice; xray 8 rounds; 4 project open/close cycles with git.
- Per-file cost: 1 MB asm file open/close; 4000-line files of 40, 200 and 1000 columns scrolled through.
- Undo: 200000 one-byte `Other` edits in `buffer.Buffer`.
- GC: `MemStats` Sys/Idle/Released on the 50-file project at GOGC 100 (default), 50 and 25; `debug.FreeOSMemory`.
- Idle timers: grep of every `NewTicker`, `NewTimer`, `AfterFunc` outside tests.

## What the numbers say first

The Go heap is small next to the process. Empty window after first frames: 3.6-3.8 MB live (1.25 MB before `newState`). 50 files open: 16.5 MB live. The bench shows 71 MB and 108-110 MB RSS, so about 66 MB (empty) and 92 MB (project) sit outside live Go heap: Metal and frameworks, GPU textures, the Go heap that was freed but is still mapped, stacks, binary pages. A fix inside the live heap cannot save more than a few MB; the biggest measured lever is how much freed heap the runtime keeps (B53-P1).

## Findings

### B53-P1 No GC tuning: freed heap stays mapped, peak is double the live heap (M)

`grep -rn "SetGCPercent\|SetMemoryLimit\|FreeOSMemory\|GOGC" cmd internal tools` finds nothing outside tests. With the 50-file project (live heap 16.3 MB after GC) the Go heap that is mapped and not returned to the OS (HeapSys minus HeapReleased) was:
- default GOGC 100: 37.4 MB (HeapSys 43.2, HeapInuse 33.6 before the forced GC, 15 GCs during open).
- GOGC 25: 25.8 MB (HeapSys 31.2, 54 GCs during open). Saves about 11.6 MB.
- GOGC 50: 36.7 MB (HeapSys 43.2), no gain in the single run; peak is set by large transient buffers (file reads, copies), not by the percent.
- `debug.FreeOSMemory()` after the project is settled: 37.4 -> 25.7 MB (-11.7 MB), one GC, no steady-state cost.
The bench reads a macOS lifetime peak (see `budgets.toml`, `internal/procstat`), so `FreeOSMemory` lowers the later RSS but not the peak. A lower GOGC or a soft `debug.SetMemoryLimit` lowers the peak. The test process also holds test data, so the absolute numbers are an upper bound; the difference between settings is the point. Scenario: open a 50-file project; the 108-110 MB figure includes this slack.
Fix: set `debug.SetGCPercent(25..50)` once the first frame is drawn (start-up cost stays unchanged), and call `debug.FreeOSMemory()` after project open settles and after a project closes (once, not periodic, so idle CPU stays 0). Expected saving 8-12 MB at the project budget. Cost: 3.6x more GC cycles while a project loads (CPU for about a second); measure with `tools/bench` before and after, key latency p99 included. Not done here (read-only audit; the bench was not run).

### B53-P2 Undo budget counts text bytes, real cost is about 210 bytes per change (M)

`internal/editor/buffer/undo.go:39` (`maxUndoBytes = 64 << 20`) and `buffer.go` (`undoBytes += len(removed) + len(ins)`). Probe: 200000 one-byte edits of kind `Other` (not merged) kept `undoBytes` = 200000 (0.19 MB counted) and used +40.4 MB of live heap = 212 bytes per edit (a `change` struct plus two slices, a `group`, and the pieces). At the cap's own accounting a buffer could hold about 33.5 M such edits, about 7 GB, before the oldest step is dropped. Realistic path: Replace All with 100000 matches, Vim `.` repeats, multi-caret edits (up to 16384 changes in one group, `maxMergedChanges`): each is cheap in counted bytes and expensive in memory; the cap is per buffer, so 50 buffers multiply it. Not a leak (freed on close; soak passes), but the 64 MiB promise is wrong by two orders for small edits.
Fix: count a fixed overhead per change (`undoBytes += len(removed) + len(ins) + 128`, and per group), so the cap means real memory. Expected: a one-byte-edit history stops at about 64 MiB real instead of GBs. No saving on normal sessions.

### B53-P3 Gio glyph path caches hold 5.5-5.7 MB after the first screens, never shrink (S)

Heap profile after opening 50 files and after closing everything (4 cycles): 5.72 MB of 11.9 MB retained is `gioui.org/internal/ops.WriteMulti` called from `text.(*shaperImpl).Shape` (path ops of shaped runs), plus `toGioGlyphs` 0.53 MB and the lru nodes 0.4 MB. Source: `third_party/gioui.org/text/lru.go:166` `maxSize = 1000` entries per cache (path, bitmap, layout), counted in entries, not bytes. After a 50-tab session and a close of everything, 13.1-13.2 MB stay live against 3.8 MB at start (flat across 4 cycles: 13.15, 13.04, 13.14, 13.15, so a plateau, not a leak). Scrolling a 4000-line file adds 3.6-6.1 MB (40/200/1000 columns) and the growth did not scale with line width, so the editor's per-token runs keep entries small; a long-line worst case was not built.
Fix (optional): lower `maxSize` for the path cache to about 400 (a screenful is about 300 runs) or evict by bytes. Expected saving 2-3 MB; risk of re-shaping every frame when a screen holds more runs than the cap (check the key-latency bench). Lower priority than P1.

### B53-P4 First use of some panels keeps 0.3-1.9 MB for the session (S)

Open then close, retained after close, in a project window (first round only; second round +0.00 MB for all but xray):
- tutorials list: +1.85 MB (2.03 MB in a second probe), held after the panel is hidden.
- xray: +1.10 MB first time (1.79 MB in the second probe, including `vicii.NewMachine` 616 KB kept after close), then +0.57 MB in round 1, then stable (8 rounds: +0.000 MB).
- vars +0.47, settings +0.45, music +0.43 and +0.28, scratchpad +0.36, preview +0.36, help +0.37, flow +0.33, git +0.31.
Total of these first-use costs: about 7 MB of live heap (heap 4.1 -> 11.9 MB over the 15 panels), most of it Gio glyph caches that the panel's text fills (see P3), the rest panel state. All are one time and flat afterwards, so the soak budgets hold; they matter for the "lifetime peak" because a user who opens everything pays all of them.
Fix: free `vicii.Machine` and the tutorial list when the panel hides (about 1-2 MB); the glyph part follows P3.

### B53-P5 Open file keeps its read buffer, git base, and a per-request copy (S)

1 MB asm file: heap 3.83 -> 6.89 MB (+3.07 MB), back to 3.94 MB after close. Profile: `io.ReadAll` in `internal/editor/document/document.go:79` 1.03 MB (the piece-table original, expected), `buffer.newlines` 0.69 MB (line index, 0.7 byte per byte), and a second 1.03 MB `bytes.growSlice` from `buffer.Bytes()` / `Slice` in `internal/ui/gitmarks.go:96` (`string(od.doc.Buf.Slice(0, n, make(...)))`: two copies, a `[]byte` and then a `string`) held while a request is pending or as the base. `conflictsOf` (`internal/ui/conflict.go:36`) also calls `buf.Bytes()` but only on a version change (cached).
Saving: one of the two copies in `gitRequest` (use `unsafe`-free `strings.Builder` sized once, or write the piece table into a `strings.Builder`), 1 byte per byte of file for the files open at the same time: 0.4 MB for the 400 KB bench project, 1 MB per 1 MB file. Small; listed because it scales with large files, and the base text per tracked file is kept up to `gitdiff.MaxBytes` (8 MB each, `internal/gitdiff/diff.go:23`).

### B53-R1 Locale and help data: strings alias the inflated source (S)

`internal/i18n/i18n.go:47` `zdata.String(l.z)` inflates 351 KB (en) and the parsed map values are substrings of it, so the whole text stays alive (profile: `zdata.String` 344 KB + `parseMessages` 320 KB = 0.66 MB for English, doubled when Polish is the UI language and English is read as the fallback at `baseLocked`). With the project open `zdata.String` is 0.78 MB (helpref, memdoc add theirs). Saving about 0.3-0.4 MB (clone the values or parse into one interned arena and drop the source), and for Polish about 0.7 MB. Fonts are parsed eagerly (about 1.1 MB: `findTableBuffer` 0.43, glyf 0.59), already tuned; `boldFaces` reuses the linked data.

### B53-R2 Idle timers are all conditional (no finding)

`NewTicker` and recurring `AfterFunc` sites (`ide/vicecomfort.go:120` 5 s window poll, `ide/heatgfx.go:167`, `debugger/rewindvice.go:344`, `scripts/run.go:250`, `ide/profile.go:333`) run only while VICE, a debugger session, a script or a profile runs and stop on exit; the tutorial memory poll (`ui/tutorial.go:325`) is a one-shot. No timer was found that wakes in a plain idle window. Idle fps/CPU was not measured (bench skipped, load 53).

## Leak checks that passed (numbers)

- `TestSoakProjectOpenEditClose` (30 cycles, 50 files, git): heap 13268.6 -> 13421.5 KiB, trend +640 B/cycle, goroutines 3 -> 2, fds 6 -> 5.
- `TestSoakEditorBigFileSplitVimFind` and `TestSoakPanelsGitSettingsHelpTutorial`: PASS (119 s for the three on a loaded machine).
- 4 project open/close cycles with git, own probe: heap after close 13.15, 13.04, 13.14, 13.15 MB.
- 60 Build+Run+Stop cycles with the fake VICE: heap 4.095 MB at cycle 5, 4.136 MB at cycle 60 (+41 KB, +0.75 KB/cycle, flat from cycle 50), goroutines 2 throughout.
- 15 panels opened and closed twice: round 2 adds 0.00 MB except xray (+0.57 MB, then 0.000 for 8 more rounds).
- Bounded caches seen in code: `wcache` 4000, `rowCache` 64, `cDirs` 64, local history index 1 MB (`localhist.go:73`), Gio lru 1000.

## Not checked

- Process RSS, startup time, idle CPU, binary size: `tools/bench` was skipped (load average 53 > 20). The P1 saving is a Go-heap estimate and must be confirmed with the bench.
- Metal/GPU textures, the native menu bar and framework memory (the 66 MB outside the Go heap).
- Real VICE soak (`TestRealSoakRunAndDebugSessions` needs a VICE install), debugger sessions, Music/SID player with real audio, MCP, LSP processes, language-server memory (separate processes).
- Graphics editors' undo (32 MB cap) and large Koala/sprite projects; symbol index (`symidx`) on a large project beyond the 50-file shape; a worst case of 1000 long coloured runs in the Gio path cache.
- Windows and Linux memory (Mesa llvmpipe adds about 70 MB, see `budgets.toml`).
