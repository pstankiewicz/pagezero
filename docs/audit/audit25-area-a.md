# Audit 25, area A (re-check of audit 24 area A; save pipeline, editing and saving core)

Tree: f27-int (branch f41-audit-a), read-only. Paths repo-relative. Probes were temporary tests in `internal/ui` (`zz_probe_test.go`), deleted afterwards; the `.Save()` probe in `commands.go` was reverted. Main code: `internal/ui/savechecks.go`, `internal/ui/dialogs.go` (`saveDoc`), `internal/ui/commands.go` (`saveAll`), `internal/ui/extdisk.go` (`saveAllThen`, `extResume`), `internal/ui/tabs.go` (`askUnsaved`, `closeTab`).

## Key findings (read first)

- Totals of this audit: BUG 0, PROBLEM 1, PROPOSAL 2. Re-check of audit 24 area A: 5 Fixed, 0 Not fixed, 0 Regressed.
- PROBLEM 1 (S): "Save all" in the unsaved-changes dialog (quit, close all tabs, switch project) does nothing visible when an Untitled tab is dirty. `saveAll` (`commands.go`) skips documents without a path; `askUnsaved` then sees `unsavedNames()` still non-empty and neither quits nor asks. Probe: `src/irq.asm` edited plus a new Untitled tab with text, `askUnsaved(then)`, answer "Save all": `irq.asm` is written, status "Saved", the dialog is gone, `then` did not run, the Untitled tab stays dirty, no Save As prompt, no message. The user clicked Save all on a quit and the window just stays. Nothing is lost, but ux-principles 3.1 (feedback) and 4.5 (the flow carries on or says why) are not met. Fix: in the quit flow open Save As for the Untitled tab (then continue), or tell "Untitled needs a name" in a toast with a Save As action.
- PROPOSAL 1: `:w!` on a read-only file still asks "Read-only file ... Save anyway?" (probe: link out of the project, 0444 target, `vim.Command{Name:"write", Bang:true}`: modal, nothing written before the answer). A Vim user expects `!` to force it. Safe as it is; only a surprise for Vim users.
- PROPOSAL 2: `TestNoSaveOutsideSavePipeline` matches the receiver names `doc` and `x.doc` only. `d := od.doc; d.Save()` in a new function would pass. Speculative; the probe of a plain `od.doc.Save()` is caught.

## Re-check of audit 24 area A

Commands: `go test ./internal/ui -run 'TestSave|TestNoSave|TestNoUnguarded|TestGuard|TestKept|TestExt' -count=1`: ok.

- BUG 1 (Save All, Build/Run, Apply, `:wqall`, quit "Save all" bypass the save questions): Fixed. `saveAll` calls `saveDoc` for each modified tab and stops at the first question or error. Probes with two links to read-only files outside the project, both edited:
  - Quit dialog, "Save all": question "Save l1.asm?", Yes, question "Save l2.asm?", Yes, then `then` runs; both files written, both tabs clean.
  - Cancel at the first question: `then` does not run, no second question, both files unchanged, both tabs still modified (Cancel stops the whole Save All).
  - Build shape (`saveAllThen(f)` with `f` calling it again, as Build/Run/Apply do): first call stops with the question, each Yes re-runs the flow from its start, the flow completes after the second Yes. Call sites of `saveAllThen`: Build/Run, Apply, machine change, pack, packer compare, drive code, `:wall`, `:wqall`.
  - `:wqall`: same two questions, then the tabs close. `:wq` and `:w` go through `saveDoc`.
  - `:w!` with a name goes through `guardedWriteFile`; `:w!` without a name goes through `saveDoc` (PROPOSAL 1).
  - Gfx tab linked to a document: `saveGfx` calls `saveDoc`.
- PROBLEM 1 (broken link shows `document:` text in `guardedWriteFile` users): Fixed. `osErrText` maps `ErrBrokenLink` and `ErrTooLarge` to `err_link_missing` and `err_file_too_large` (`errtext.go`); `TestGuardedWriteErrorsArePlain` covers both. The editor Save still says `save_broken_link` with a Save As action.
- PROPOSAL 1 (three questions in a row): Fixed. A save with 2 or 3 reasons asks one question "Save X?" with one line per reason (order: link, read-only, overwrite of an outside change) and one Save button (`TestSaveThreeReasonsOneQuestion`). Answers stick once per tab (`linkOK`, `roOK`, `reloadAt` reset).
- Wording follows local history: `save_multi_undo` against `save_multi_undo_off` and `save_undo_msg` against `save_undo_msg_off` by `histKeeps` (`TestKeptPromiseFollowsLocalHistory`). Fixed.
- `TestNoSaveOutsideSavePipeline`: probe `_ = od.doc.Save()` added to `testUltimate` in `commands.go`: the test fails with "commands.go:testUltimate calls Document.Save directly". Reverted. Fixed (PROPOSAL 2 above for a narrow gap).
- `saveAll` resets `reloadAt` and records history through `saveDoc`: `TestSaveAllResetsReloadMark` passes; mixed-ending notice, read-only and undo questions also appear in Save All. Fixed.

## Fresh sweep of the editing and saving core

All probes on the demo project, tab on `src/irq.asm` unless noted.

- Rename with a dirty tab (`os.Rename` then `renamePath`): the tab follows to the new path, stays modified, Save writes the new file with the text, the old path is not recreated.
- File deleted outside, tab dirty: `ext.gone` set, status says the tab keeps the text and Save asks before it writes again; `saveDoc` returns false with a modal, the file is not written before the answer. Build with that tab (`saveAllThen` shape): question "File is gone", the answer writes the file and the flow completes once.
- Undo across save: edit, Save, Undo (tab modified), Save (disk equals the original, no question), Redo (modified), Save (disk has the edit). No spurious "Overwrite outside change".
- Split view of one file: edit in one view, `unsavedNames` lists the file once, closing one view does not ask and the document stays open, Save writes the text.
- Large file, 5 MB, 100k lines: open 3.5 ms (to first return), Save 14 ms first, 9 ms later (with history, symbols, git and check after-steps), `saveAll` dirty 8 ms, `extCheckAll` 17 us. No UI stall over 100 ms. Scrolling was not driven (no GUI).
- Build with dirty tabs: covered by the Build-shape probe above.

## Checked, no issue

- A stale answer after the tab is closed: `saveQuestion` checks `hasDocument`.
- Cancel button has no action function by design (the modal closes itself); the probe harness must not call it.
- Own saves still raise no "changed outside" notice (repeated Save of the 5 MB file).

## Not checked

- Windows (junctions, read-only attribute) and Linux runs; real network shares.
- Polish text on screen; screenshots of the questions.
- Local history restore (`histRestore`) followed by Save and Undo (not probed this round); scrolling and rendering a 5 MB file in the real window.
- Polling of the Git panel after save; `saveDiskModel` and `saveBin` with questions (those tabs have no link or read-only questions).
