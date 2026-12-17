# Audit 24, area A (re-check of audit 23 area A; save questions, guarded writers)

Tree: f27-int (branch f40-audit-a), read-only. Paths repo-relative. Probes were temporary tests in `internal/ui` (`zz_probe_test.go`), deleted afterwards; the sfxSave allowlist probe was reverted. Main code: `internal/ui/savechecks.go` (`saveAsks`, `saveQuestion`, `saveFailed`, `mixedNotice`), `internal/ui/dialogs.go` (`saveDoc`), `internal/ui/commands.go` (`saveAll`), `internal/ui/guardwrite.go`, `internal/editor/document/document.go`.

## Key findings (read first)

- Totals of this audit: BUG 1, PROBLEM 1, PROPOSAL 1. Re-check of audit 23 area A: 7 Fixed, 0 Not fixed, 0 Regressed (BUG 1 of audit 23 is fixed for Save but not for Save All, see New BUG 1).
- BUG 1 (M): Save All, Build/Run, Apply, `:wqall` and the "Save all" button of the unsaved-changes dialog (quit, close window) bypass every new save question. `saveAll` (`commands.go:342`) calls `d.doc.Save()` directly; only the single-tab Save goes through `saveDoc` and `saveAsks`. Probes (project demo, tab on `src/lnk.asm`, a link to a file outside the project, mode 0444, edited):
  - `saveAll()`: returns true, no modal, the outside file (read-only attribute) now holds `; mine\nshared\n`. The link question and the read-only question never appear.
  - Undo past a reload, then `saveAll()`: no modal, disk gets the old text; the "Overwrite outside change" question never appears.
  - Mixed-ending file (`a\nb\r\nc\n`), `saveAll()`: disk `Za\nb\nc\n`, no "Mixed line endings" toast.
  - A failed write in `saveAll` shows the plain "Cannot save X: <os text>" status with no "Save As" action and no folder-or-file wording (`saveFailed` is not used). Local history `histBeforeSave`/`histTrack`, `gitSaved`, `symSaved` and the other `saveDoc` after-steps are skipped too.
  - `saveAll` never clears `od.reloadAt`. Probe: outside change, focus (reload), edit, `saveAll()`, Undo twice, Save: the modal "Overwrite outside change" appears although the file holds the user's own text (nothing outside to overwrite). Wrong question after a save.
  Effect: the same file asks before it is written with Cmd+S and does not ask with F5 (Build/Run saves all) or at quit; a user who learns "writing outside the project always asks" is wrong exactly on the common path. Fix: make `saveAll` call `saveDoc` for each modified tab (and stop at the first question, with `ext.then` resuming from the start as it does for "File changed on disk"); `saveDoc` already does the history and the after-steps.
- PROBLEM 1 (S): a link to a missing file is shown with an internal error text by every `guardedWriteFile` user. Probe: `src/dead.asm` is a link to a missing file; `guardedWriteFile` returns `document: the link points to a missing file`, and `binExport`, `sfxSave` and `rtWrite` print it through `osErrText` as "Cannot save dead.asm: document: the link points to a missing file". The `document:` prefix is a Go error, which `docs/ux-principles.md` (rule 5, no Go errors in the UI) forbids, and there is no way out named. The editor Save has the right text (`save_broken_link`: "...link to a missing file (target). Use Save As to pick another place."). Fix: map `document.ErrBrokenLink` in `osErrText` to a plain sentence.
- PROPOSAL 1: one Save of a read-only file reached through a link out of the project, after an Undo past a reload, asks three questions in a row (Link leaves the project, Read-only file, Overwrite outside change); with an outside change on a dirty tab a fourth, "File changed on disk", can follow (probe shows three, the third being "File changed on disk" when the tab was edited instead of undone). No loop, nothing lost, each asked once per tab, answers stick (`linkOK`, `roOK`, `reloadAt`). It is correct but heavy; a single question listing the reasons would do. Speculative about how often the combination occurs.

## Re-check of audit 23 area A

Commands: `go test ./internal/ui -run 'TestSave|TestReload|TestNoUnguarded|TestExt|TestGuard|TestVim|TestRoutinesWrite|TestSfx|TestBinExport' -count=1`: ok.

- BUG 1 (Save replaces a symlink): Fixed for `Document.Save` (WriteAtomic follows the link, keeps it, writes the target; `TestSaveThroughLinkInsideRoot`). Link inside the root: no question. Link outside the root: one question per tab and target (`linkOK`), "Link leaves the project", the save carries on after Yes. Broken link: status `save_broken_link`, no modal. For `guardedWriteFile` users (`binExport`, `sfxSave`, `rtWrite`, tests in `linkwrite_test.go`): inside the root the link stays and the target is written; outside the root the write is refused with the status "outside the project", no question and the target unchanged (stricter than Save, deliberate and told); broken link: PROBLEM 1. Save All: BUG 1.
- PROBLEM 1 (reload collapses carets): Fixed. `reloadDoc` restores every caret and selection moved by the change (`TestReloadKeepsCarets`).
- PROBLEM 2 (folder not writable shows the file text): Fixed in `saveDoc`: `saveFailed` says "Cannot write to folder X: ... Use Save As to pick another place." and a file that is not writable says so; both raise an error toast with a Save As action. Not fixed in `saveAll`: BUG 1.
- PROPOSAL 1 (undo past a reload): Fixed in `saveDoc`: question "Overwrite outside change" with the text that the version is in local history; once per reload (`reloadAt`). Not in `saveAll`: BUG 1.
- PROPOSAL 2 (read-only file saved silently): Fixed in `saveDoc`: "Read-only file ... Save anyway?" once per tab (`roOK`). Not in `saveAll`: BUG 1.
- PROPOSAL 3 (`TestNoUnguardedWriters` per function): Fixed. The allowlist is `file:func` with an exact count and a reason; a stale entry fails. Probe: a direct `os.WriteFile` added in `sfxSave` fails the test ("sfxSave writes files directly"); reverted. `TestNoUnguardedWritersCatchesExtraCall` covers an extra call in an allowlisted function. A guarded write replaced by a direct one in the same count would still pass (not reported, speculative).
- PROPOSAL 4 (mixed endings said nothing): Fixed in `saveDoc`: toast "Mixed line endings were saved as LF." once per tab (`TestSaveMixedEndingsNotice`). Not in `saveAll`: BUG 1.

## Fresh checks (question sequence)

- Read-only file, link outside the project, after Undo past a reload, Save (probe, 0444 target): Link leaves the project, then Read-only file, then Overwrite outside change; each Yes saves again and reaches the next question. After the third answer the file holds the undone text, the tab is clean, no loop, no lost text. Cancel at any step leaves the tab modified and the disk unchanged. Same sequence for an edited tab with an outside change: link, read-only, "File changed on disk"; disk `; mine\nshared\n`. PROPOSAL 1.
- Save All across several such files and quit with such files dirty: the questions do not appear at all, BUG 1.
- Save All continuation: `saveAllThen` resumes after "File changed on disk"; with the new questions it would need `saveQuestion` to be reachable from `saveAll`, which it is not (BUG 1). Single-tab `:wq` continues after each new question (`saveQuestion` restores `ext.then`).

## Checked, no issue

- A stale answer after the tab is closed: `saveQuestion` checks `hasDocument` before it saves.
- A second Save after "Save anyway" and "Save to it" does not ask again on the same tab and target.
- Own saves still raise no "changed outside" notice.

## Not checked

- Windows (junctions, read-only attribute, reparse points) and Linux runs; real network shares.
- Polish text on screen; screenshots of the new modals.
- `vimWrite` and `:w!` against a link out of the project or a read-only file (not probed this round).
- Redo after a reload.
