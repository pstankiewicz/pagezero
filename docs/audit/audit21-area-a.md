# Audit 21, area A (re-check of audit 20 area A; outside changes to open files)

Tree: f27-int (branch f37-audit-a), read-only. Paths repo-relative. Probes were temporary tests in `internal/ui` (`zz_probe_test.go`), deleted afterwards. Main code: `internal/ui/extdisk.go`.

## Key findings (read first)

- Totals of this audit: BUG 1, PROBLEM 1, PROPOSAL 3. Re-check of audit 20 area A: 4 Fixed, 0 Not fixed, 0 Regressed.
- BUG 1 (S): Vim `:saveas name` (and `:w name` on an untitled document) does not call `extTrack` (`vimSaveAs` in `internal/ui/vim.go`; the dialog Save As does). The document's stat stays that of the old file. Probe (`inc.asm` open, `vimSaveAs` to `new.asm`, type a character, window focus): a toast "new.asm changed outside the editor, and the tab has unsaved edits." with a "Reload (lose my edits)" button, and the next Save asks "File changed on disk". Nobody changed anything. No data is lost (the question defaults to Cancel, history keeps the text), but it is a false conflict on a file the user just wrote. Clean tab: status "new.asm changed outside the editor and was reloaded." Fix: call `extTrack(od)` (and `histTrack`, which is also missing there) after `SaveAs` in `vimSaveAs`.
- PROBLEM 1 (S): the same false notice after every write the app does to an open clean file. `docReloaded` (`internal/ui/tomlguard.go`; callers: tile export, outfile, toml follow, toml guard) and `vimReload` (`:e!`) reload the buffer but do not call `extTrack`. Probe (clean `inc.asm`, app-style `os.WriteFile`, `docReloaded`, focus): status "inc.asm changed outside the editor and was reloaded." although the tab already had the text. A file written by an export, or `touch` alone (probe: rewrite with equal text and a newer mtime), gives the same status. Principle 3.1 asks for true feedback; a message that cries "outside" after the app's own action trains the user to ignore the real one. Fix: `extTrack` in `docReloaded` and `vimReload`; in `extApply`, when the bytes read equal the buffer, adopt the new stat and say nothing.

- PROPOSAL 1: when a clean or dirty tab's file is gone, look in the same folder for a file with the same size and mtime (an outside rename) and offer "Follow to <name>"; today the tab says "(deleted)" for a rename too.
- PROPOSAL 2: after the "File changed on disk" or "File is gone" question is answered with a save, continue the flow that asked (quit, close tab, Save All then build). Today the user repeats the quit or close.
- PROPOSAL 3: when the stat differs, compare the bytes with the buffer (equal: adopt the stat, no notice); that also covers file systems that round mtime. A same-size, same-mtime outside rewrite is still missed (probe); a content hash on focus for small files would close it.

## Re-check of audit 20 area A

Commands: `go test -race ./internal/ui -run 'TestExt|TestFlowOpenAfterDelete|TestRenameReachesEveryPathHolder|TestRename' -count=1`: ok (7 s). Probes listed below.

- PROBLEM 1 (outside change never noticed): Fixed. Window focus runs `extCheckAll` (stat of every open file off the UI thread, in `s.bg`).
  - Clean tab, outside edit (newer mtime): reloaded with status "changed outside the editor and was reloaded"; cursors kept (only the differing span is replaced). A second check says nothing.
  - Dirty tab, outside edit: sticky toast with "Reload (lose my edits)" and "Keep mine"; Reload keeps the edits in local history (`histKeepBuffer`); Keep mine sets the stat and saves later without a question. Five focus events give one toast and one local-history entry ("Changed outside"), no duplicates (probe).
  - Outside delete: tab titled "(deleted)", toast "deleted or renamed outside". Save then asks "Save as new file here?" and writes nothing before the answer (`TestExtDeleteThenSaveAsks`). The file coming back (git checkout): clean tab reloads and loses the mark (probe); dirty tab keeps the toast and the mark until Keep mine or Reload (probe).
  - Outside rename: see PROPOSAL 1.
  - Save over a newer file asks "File changed on disk" with Reload / Overwrite / Cancel (default Cancel); the file is untouched until the answer (`TestExtSaveOverNewerFileAsks`).
  - Guards: `extBlocksSave` is called from `saveDoc`, `saveAll`, `gitSaveDocs` and `saveGfx` (graphics link), read in code; same-text disk models and binary tabs are not text files.
  - Own saves never flagged: probes with an LF file, a CRLF file (save, focus: no toast; disk keeps CRLF; an outside CRLF edit reloads with EOL kept and the next save writes CRLF again), and save through the dialog and `saveDoc`. The stat is taken after the write, so a formatter that only edits the buffer is the same case. There is no autosave. Not flagged: `saveDoc`, Save All, git save, graphics link, Save As.
  - Stat granularity: the stat is `mtime + size`. Probe with `os.Chtimes` to a 2-second-rounded time after an own save and then an edit: the toast and the Save question DO appear (a file system that reports a different mtime later than at write time gives a false conflict). Reverse probe: outside rewrite with the same size and the same mtime: not seen. Both are PROPOSAL 3.
  - No wakes while idle: `TestExtIdleAsksForNoFrame` passes; the check runs on focus only; `extCheckAll` skips when one check is running.
- PROBLEM 2 (Debug to Here not a rename holder): Fixed. `internal/ui/renamefollow.go` has "debug here" (moves `oneShot.file`, lists it); `TestRenameReachesEveryPathHolder` passes.
- PROBLEM 3 (flow list after delete): Fixed. `staleAfterDelete` rebuilds or marks stale the flow graph and X-ray; `openFileLine` says "deleted or moved" for the memory map and coverage; `TestFlowOpenAfterDeleteExplainsAndMarksStale` passes.
- Deleted-file explanations: the tab suffix, the toast and the Save question all say "deleted or renamed outside the editor" and say what Save does; Polish strings exist for all 17 `ext_*` keys (read).

Totals of the re-check: 4 Fixed (outside change, Debug to Here, flow after delete, explanations), 0 Not fixed, 0 Regressed. The new code has one BUG and one PROBLEM (above).

## Judgement of the known open notes

- (a) Outside rename reported as delete: not a PROBLEM. The wording says "deleted or renamed", the text stays in the tab, Save asks first and writes only on "Save as new file". Probe: status and `gone` mark as described; the old name is not recreated before the answer. PROPOSAL 1.
- (b) A Save blocked by the question stops save-then-close and quit: nothing is lost, so not a PROBLEM. Probe (dirty doc, outside change, `askUnsaved` then Save All): the "File changed on disk" question appears; Overwrite saves ("Saved", buffer clean, disk has the user's text); the quit does not continue (`then` is dropped) and the app stays open; the user quits again and the unsaved question is gone. Close tab, Save: same, the tab stays open after Overwrite. Cancel keeps everything. Don't save is a third way out. PROPOSAL 2.
- (c) Diff views and other titled docs not watched: not a PROBLEM. `extWatched` excludes `gitDiff`, `cmpBase`, `prg` and titled documents, which have no file of their own to save; a diff is a snapshot and the git panel owns its refresh (`gitOnFocus` also runs on focus; I did not probe a stale diff).
- (d) 50 open tabs plus focus: fine. Probe (50 files of 8000 lines): `extCheckAll` on the UI thread costs about 20 microseconds (it builds the job list; stats and reads run in `s.bg`). With all 50 files changed outside, the worst frame while the results were applied was 67 ms, one frame, once; local-history writes go to the store's queue (`MaxQueueBytes` bounds it). No wake while idle.
- (e) The same file in two split views: fine. Probe (split right, second view caret at the end, outside change shortens the file from 50 lines to 1): one document, one reload, caret of the second view clamped (6 of 6), two frames drawn without a panic. Dirty case: one toast, not two.

## Checked, no issue

- Own rename keeps mtime and size, so a renamed open file is not flagged (the tab follows by path; sig equal).
- Reload as one undo step through `ReplaceSpans`; `SetEOL` keeps CRLF files CRLF.
- Toast key `ext:<path>` means one toast per file for repeated focus events.
- A stale result (the document moved on, closed or renamed during the background check) is dropped in `extApply` (`hasDocument`, path, sig and gone compared).

## Not checked

- Real network and FAT file systems (only emulated with `os.Chtimes`); Windows and Linux (macOS only); Polish text on screen (keys read, not rendered); the button layout of the "File changed on disk" question in a narrow window.
- A stale git diff tab after an outside change; the tomlfollow and tile export callers of `docReloaded` individually (the helper was probed).
- Save All with several dirty files where the second one is also newer (code read: the loop stops at the first question).
