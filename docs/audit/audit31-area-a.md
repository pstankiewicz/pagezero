# Audit 31, area A (files, editing, build/run basics; focus: the help example path)

Tree: f27-int (HEAD dcd54c6e, branch f47-audit-a), read-only. Paths repo-relative. macOS only; Windows and Linux were not run. Probes were temporary tests (`internal/vice/zz_probe31a_test.go`, `internal/ide/zz_probe31a_test.go`, `internal/localhist/zz_probe31a_test.go`), all deleted afterwards. Real VICE (x64sc 3.x from Homebrew, `-sounddev dummy`, `PAGEZERO_VICE_TESTS=1`) was used in the foreground.

## Key findings (read first)

- Totals of this audit: BUG 0, PROBLEM 2, PROPOSAL 2. Re-check of audit 30 area A: 7 of 7 Fixed, 0 Not fixed, 0 Regressed.
- PROBLEM 1 (S, probed with real VICE): the help example (INC) pasted into an empty `src/main.asm` now has `* = $c000` and builds without errors, but F5 does not start it. The PRG loads at $C000 and has no BASIC stub, so VICE autostart types `RUN` on an empty BASIC: the screen shows `READY. / RUN / READY.`, memory at $C000 holds the program, the counter byte stays 0 (the code never ran). PageZero reports "Running in VICE." with no warning, no Problems entry, no hint (SYS 49152). A dead end with no message. Even if it ran, the INC example has no visible effect.
- PROBLEM 2 (S, probed): a binary safety copy can be dropped by the 1/5 binary share right after it is made. With `history.max_mb = 5` a 1.5 MB binary file replaced by Save As, `:w!` or Replace gets `AddSafe` returning true, and then zero versions remain (the share is 1 MB). The questions promise "keeps a copy". Only for small `max_mb` (below 5 times the file size, so under 10 for the largest 2 MB file); the default 200 gives 40 MB.
- RAM 107.8 -> 114.3 MB: no code merged since 9c422d30 holds memory per file or per project (details below). Most likely noise of the macOS lifetime peak; not proven, the bench was not run (it starts the app).
- Everything else in the area re-checks clean: `:qa!`, range tab close, `:wq!`, reload wording, safety copies on every write, Effects save point, mixed EOL status.

## Re-check of audit 30 area A

All seven fixes read in the diff (`git diff 9c422d30 HEAD`) and their tests in `internal/ui/audit46a_test.go` pass (`go test ./internal/ui -run 'Audit46|QaBang|ReadOnly|Sfx'`).

- BUG 1 `:qa!` hang: Fixed. `vimDropAll` counts and calls `keepDiscarded(s.unsavedDirty())` first (`internal/ui/vim.go:441`). Test `TestVimQaBangTerminatesAndKeepsText`.
- BUG 2 range tab close with a waiting write: Fixed. `tab.modified()` returns `ed.Modified()` for `bin != nil` (`internal/ui/tabs.go:43`). Test `TestCloseRangeTabWithWaitingWriteAsks`.
- PROBLEM 1 `:wq!` read-only question: Fixed (`vim.go:311`). Test `TestVimWqBangSkipsReadOnlyQuestion`. `:x!` shares the branch.
- PROBLEM 2 reload wording: Fixed (`status_reloaded_disk`, `status_reloaded_dropped`; `filereload.go`, `vim.go:541`). Test `TestReloadWordingIsUserInitiated`.
- PROBLEM 3 safety copy on every write over a binary file: Fixed (`histKeepFileMode(..., true)` in `guardWriteBefore`, `guardedWriteSet`, `guardSaveAsBefore`, `binWrite`; `AddSafe`). Test `TestWritesOverBinaryFileKeepCopy` covers `:saveas!`, `:w! name`, guarded write; the GUI Save As (`dialogs.go:238`) goes through the same `guardSaveAsBefore`. See new PROBLEM 2 for the remaining hole.
- PROBLEM 4 Effects bank save point: Fixed (`sfxUI.saved`, `music_sfx.go`). Test `TestSFXUndoToSavedBankIsClean`.
- PROPOSALs: binary share (Fixed, `binaryShare = 5` in `internal/localhist/localhist.go`; see PROBLEM 2), full queue (Fixed, `AddSafe` writes at once), mixed EOL status (Fixed, `status_saved_mixed_eol`; test `TestSaveMixedEOLStatus`).

## The help example path (INC into an empty main.asm)

1. Insert/copy: `insertHelpExample` (`internal/ui/helpref.go:268`) puts the example with `OriginLines` ("* = $c000" for ACME; `org` for DASM; none for ca65) when the text above the caret has no origin, and strips it when it has one (`StripOrigin`). The assistant's own "no start address" warning is merged into the assembler's single error. `go test ./internal/helpref ./internal/problems` pass.
2. Build: the example `* = $c000 / inc lo / bne skip / inc hi / skip rts / lo !byte 0 / hi !byte 0` builds with ACME in the IDE rig: `Diagnostics=[] Errors=0 Warnings=0`.
3. Run (F5): the controller treats the result as a watched machine-code run (`controller.go:984`). `startOptions` (`controller.go:1317`) looks for a BASIC `SYS` line; with none, `HasStartAddr` is false and VICE gets a plain `-autostart`/monitor autostart of the PRG. Real VICE, three ways (command line, command line with `-autostartprgmode 1`, monitor autostart after launch with injection): identical result. Bytes at $C000 are `ee 09 c0 d0 03 ee 0a c0 60 00 00`, so the program is loaded and `lo` (at $C009) is still 0. Screen text: `READY.` then `RUN` then `READY.`. The CPU never jumped to $C000. In the IDE rig the status stayed `kind=7 (running) running=true`, no diagnostics, no runtime events, for 15 seconds.
4. What the user sees: "Running in VICE." and a blank BASIC screen with `RUN` typed. They must know to type `SYS 49152` themselves. Dead end, not data loss.

### PROBLEM 1: Run of a machine code PRG with no SYS line starts nothing and says nothing (S)

Repro: new project, empty `src/main.asm`, F1 on `inc`, Insert example, F5. Evidence above. Fix options (cheapest first): (a) for a machine-code PRG whose load address is not the BASIC start and has no SYS line, after the autostart set PC to the load address through the monitor (`RegistersSet`) or type `SYS <load>`; (b) at least a Problems warning/status "No BASIC stub: loaded at $C000, not started. Add `basicupstart`/a SYS line or type SYS 49152" (the packer already says this in `pc_no_entry`, so the text exists in spirit); (c) offer a help example variant with a stub. Test: a real-VICE test that asserts the counter byte is 1 after Run. Size S for (b), S-M for (a). The example also has no visible effect (it only changes two bytes), so a new user cannot tell it ran; consider a visible example for INC (for instance increment and store to $D020).

### PROBLEM 2: a binary safety copy is dropped when it is larger than the binary share (S)

Repro (probed in `internal/localhist`): `Open`, `SetLimits(Limits{MaxMB: 5})`, `AddSafe(key, "a.bin", 1.5 MB with a NUL, ActionReplace)` returns true; after `Wait()` `Versions(key)` is empty, because `pruneAllLocked` drops binary copies while `binSize() > limit/binaryShare` (1 MB here) and the new copy is the oldest binary. Same with the share filled by other files: the copy just promised can be the one that goes (it is the newest, so only when it alone exceeds the share). The confirm questions then promise a copy that does not exist. Fix: never drop the copy added by the current job in the share loop (skip `j.now` entries), or raise the share to `max(limit/binaryShare, MaxFileBytes)`. Test: `MaxMB: 5`, AddSafe of 1.5 MB keeps one version. Size S. Impact is small (non-default `max_mb` under 10), but it is a promise that fails silently.

## PROPOSAL

### PROPOSAL 1: help examples that run (S)
INC, DEC and similar opcode examples change memory only; Run shows nothing. Examples with a visible result (border colour, a character on screen) and a `basicupstart`/SYS line would make "Insert example, F5" show something. Depends on PROBLEM 1.

### PROPOSAL 2: bench RAM noise (XS)
The bench RAM numbers move by 6 MB between verifies with no merged cause (see below). Run the bench three times on 9c422d30 and on f27-int, same machine, and compare before treating it as a regression. Do not change how the bench measures (rule): only repeat it.

## RAM 107.8 -> 114.3 MB with a 50-file project

Looked at `git diff --stat 9c422d30 HEAD -- internal` (30 non-test files, 605 insertions). Checked for per-file or per-project state:

- Effects `sfxUI.saved`: one string for the whole app (the Effects bank text, a few KB), not per file, and only set when the Effects window opens. No effect on a project bench.
- Local history (`AddSafe`, binary share, `histSaveAs`, `histRestoreBinary`): nothing held in memory per file; the store keeps its index on disk and loads directories only on prune/open. The prune loop builds a transient `all` slice; `binSize()` is recomputed per loop turn (CPU, not retained). The bench does not write history.
- History panel (`saveAsBtn`, `saveAsReq`): constant size.
- Tile bars scroll (`gfxed/tiles.go`, `chrome.go`): per open tile editor, not per project file.
- Palette keywords (`cmdKeywords`) and `fuzzy.go` `fold`: computed per query, no cache.
- zpasm start address (`noPCSeen`, `noAddr` map): per assembly run, transient.
- `mcassist.checkOrigin` and `helpref.HasOrigin`/`withOrigin`: scan per analysis or per page, transient. `helpref` examples are built on demand.
- Locale `.toml.z` files grew by 7 to 130 bytes.

Conclusion: no code candidate. The macOS "lifetime peak" depends on GC timing and background analysis workers, so a few MB of variance between two single runs is plausible. Not proven; verifying needs repeated bench runs, which start the app (not done here by rule).

## Fresh sweep, checked without fault
- `:qa!`, `:wq!`, `:x!`, `:w!`, `:saveas!` paths read in the diff; tests exist for `:qa!`, `:wq!`, `:saveas!`, `:w! name`.
- Build/Run saves all editors through `saveAllThen`/`saveAll` over `unsavedItems` (`commands.go:346`); a question or error stops the flow and the answer resumes it.
- Local history dedupe: two identical safety copies in a row produce one version (probed).
- Binary Restore and Save As of a version read the bytes at run time, keep the current file first and refuse the open file for Save As (code reading).

## Not checked
Binary Restore onto a file with a dirty open text tab (code reading says `guardWriteBefore` refuses; not run); `:wqall` and `:qa!` with gfx/hex/disk tabs dirty (the tests use text tabs); Windows and Linux; symlink `:wq` spelling; the bench itself.
