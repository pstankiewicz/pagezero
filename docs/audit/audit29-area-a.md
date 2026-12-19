# Audit 29, area A (files and editing: saving, outside changes, unsaved work, undo)

Tree: f27-int (HEAD 72b14092, branch f45-audit-a), read-only. Paths repo-relative. Probes were temporary tests (`internal/ui/zz_probe29a_test.go`, `internal/ui/gfxed/zz_probe29_test.go`), deleted afterwards. Main code: `internal/ui/extdisk.go` (`extApply`, `extBlocksSave`, `reloadDoc`), `internal/ui/binguard.go`, `internal/ui/filereload.go`, `internal/ui/vim.go`, `internal/ui/unsaved.go`, `internal/ui/gfxed/editor.go` (`Modified`), `internal/gfx/core.go` (`UndoDepth`), `internal/localhist/localhist.go` (`Skip`).

## Key findings (read first)

- Totals of this audit: BUG 2, PROBLEM 3, PROPOSAL 1. Re-check of audit 28 area A: 12 of 12 Fixed (2 BUG, 5 PROBLEM, 5 PROPOSAL), 0 Not fixed, 0 Regressed. The 12 fixes pass their tests (`go test ./internal/ui -run 'TestReload|TestNotText|TestSaveAllCmd|TestSFX|TestGfxBinaryRange|TestOpenBinOn'`: ok).
- Follow-up asked for (a DIRTY text tab whose file turns binary on disk): NOT safe. After "Keep mine" a save overwrites the binary file with no question, and the toast never says the disk file is binary. The replaced bytes are not kept in local history either (history skips content with a NUL). This is BUG 1.
- BUG 1 (S): dirty text tab, file turns binary outside, "Keep mine", Save: the binary file is replaced silently and cannot be recovered.
- BUG 2 (S): every graphics editor (charset, sprite, bitmap, tile map) compares the undo depth with the depth at the last save. Save, Undo, then draw something else: the depth is the same, `Modified()` is false, the tab looks clean, and close tab, Save All, quit and Build skip it. Data loss.
- PROBLEM 1 (S): `:e!` on a dirty text tab whose file is now binary drops the edits (history cleared, no history copy).
- PROBLEM 2 (S): a graphics tab that cannot reload (file replaced by a bad one) shows the raw Go error and does not say the tab still shows the old picture.
- PROBLEM 3 (XS): `:e!` on an Untitled tab prints nothing.
- PROPOSAL 1 (XS): `:w link` and `:saveas link` onto the open file under another spelling give a confusing message.
- Checked without fault: map keyboard strokes (one undo step per stroke), dirty-to-text conversions, Save All after a question, Effects bank pipeline, Reload from Disk command, one tab per file.

## Re-check of audit 28 area A

- BUG 1 (text tab turns binary on disk, reloaded as text): Fixed for clean tabs. `reloadDoc` (`extdisk.go:379`) calls `document.NotText` again, sets `doc.NotText` and the read-only flag, clears the history and shows the not-text notice; every reload path goes through it. `TestReloadTextTurnedBinaryIsReadOnlyAndKeepsBytes`. The dirty-tab variant is open: see BUG 1 below.
- BUG 2 (Effects Save replaces an unparseable file): Fixed. `sfxSave` asks before replacing a bad file (`f.bad`, `replaceOK`), and says whether history keeps the old file. `TestSFXUnparseableFileIsNeverReplacedSilently`, `TestSFXQuitSaveAllAsksForBadFileAndContinues`.
- PROBLEM 1 (non-text tab not re-checked): Fixed. A non-text tab follows the disk both ways (binary to binary, binary to text becomes editable, `:e!`). `TestReloadNonTextTabFollowsTheDisk`.
- PROBLEM 2 (Effects save ignores read-only, outside change, text tab): Fixed. The bank is a `binSubject` (`sfxSubject`), shares `binSaveAsks` and the focus check; a text tab of the same file is covered by `guardedWriteFile`. `TestSFXSaveAsksReadOnlyOutsideChangeAndKeepsEOL`, `TestSFXCleanBankFollowsOutsideChange`.
- PROBLEM 3 (menu Save All and `:wall` stop after a question and say "Saved"): Fixed. `saveAllCmd` wraps the walk in `extResume`; the status lists only what was saved. `TestSaveAllCmdContinuesAfterReadOnlyQuestion`.
- PROBLEM 4 (`:w name` and `:saveas` on a non-text tab): Fixed. Both return the not-text notice naming the file; nothing is written. `TestNotTextTabRefusesWriteCopiesAndDisablesSave`.
- PROBLEM 5 (`!binary` range tab writes with no read-only question and no history copy): Fixed. `binRangeSave` uses the shared pipeline. `TestGfxBinaryRangeAsksReadOnlyAndKeepsHistory`.
- PROPOSAL 1 (Save and Save As enabled on non-text tab): Fixed, both disabled with `why_notext_save`. Same test as PROBLEM 4.
- PROPOSAL 2 (`:wq` on an unchanged non-text tab cannot quit): Fixed (`vim.go` wq branch). Same test.
- PROPOSAL 3 (two tabs of one file by spelling): Fixed. `openBin` and the graphics open use `sameFile` (`binview.go:73`, `gfx.go:364,472`). `TestOpenBinOnLinkAndTargetIsOneTab`.
- PROPOSAL 4 (effects file takes the focused document's line ending): Fixed. `sfxCRLF(path)` reads the file's own ending. Same test as PROBLEM 2.
- PROPOSAL 5 (no Reload from Disk command): Fixed. `file.reload` in `internal/ui/filereload.go`, with a disabled reason, a question for dirty tabs, history copy of the dropped text. `TestReloadFromDiskCommand`, `TestReloadFromDiskHexTab`.

## BUG

### BUG 1: a dirty text tab whose file turns binary: "Keep mine" then Save overwrites the binary file silently (S)

Repro: open `inc.asm` (CRLF), type a line (tab dirty). Another program replaces the file with bytes that hold a NUL (`41 42 00 0D 0A ...`, or UTF-16 from PowerShell `>`). Focus the window. A toast says "inc.asm changed outside the editor, and the tab has unsaved edits." with "Reload" and "Keep mine". Choose "Keep mine". Press Save.

Evidence (probe): after "Keep mine" the status is "Kept your version of inc.asm.", `NotText=""`, read-only false. `saveDoc` returned true, no modal, status "Saved", and the file became `"; mine\r\none\r\ntwo\r\n"`; the binary bytes are gone. Cause: `extApply` (`extdisk.go:330`) never looks at `document.NotText(r.data)` for a dirty tab; "Keep mine" sets `od.ext.sig = r.now`, so `extBlocksSave` (`extdisk.go:437`) sees a file in step and lets the save through. The copy that "Reload"-side code makes does not help here either: `localhist.Skip` refuses content with a NUL in the first 8192 bytes, so `s.histKeep(r.path, r.data, ActionOutside)` keeps nothing for a binary file and no history copy of the binary exists (UTF-16 has NULs too). Without the focus check (Save before the window got focus) the Save asks the normal "File changed on disk" question; its text (`ext_save_newer_msg_off`) says "too big or binary for it" in general words but not that this file is now binary.

Fix: (1) in `extApply`, when the tab is dirty and `NotText(r.data) != ""`, use a different toast text ("inc.asm is now a binary file on disk (not text), and the tab has unsaved edits. Keep mine would replace the binary file.") and a flag `od.ext.diskBinary`; (2) `extBlocksSave` asks whenever the flag is set, whatever the stat says, with a message that says the disk file is not text and will not be kept in history; "Keep mine" sets the flag, not the in-step stat; (3) the Save As alternative should be named in the question. Size S. Test next to `TestReloadTextTurnedBinaryIsReadOnlyAndKeepsBytes`: dirty tab, binary outside, Keep mine, `saveDoc` must ask and the file must stay.

### BUG 2: a graphics tab edited after an Undo past the saved point looks clean (S)

Repro: open a charset, draw one stroke, Save (Cmd+S). Cmd+Z the stroke. Draw a different stroke elsewhere. The tab shows no modified mark; close it, or Save All, or quit, or press F5.

Evidence (probe, `internal/ui/gfxed`): charset: saved at depth 1, Undo, draw at another pixel: depth 1, `Modified()` false, glyph `20 00 ...` against the saved `80 ...`. Tile map (keyboard stroke on the map): saved at depth 1, Undo (`Modified()` true, correct), paint the next cell: depth 1, `Modified()` false, cell (1,0) set and cell (0,0) cleared. Cause: `Editor.Modified` is `e.h.UndoDepth() != e.savedDepth` (`gfxed/editor.go:358`) and `UndoDepth` is `trimmed + len(undo)` (`internal/gfx/core.go:326`): a new edit after an undo returns to the old number. The text buffer (`clean = -1` when the saved state becomes unreachable, `buffer.go:172`), the hex document (`hex.go:211`) and the disk image (`savedPos = -1`, `disktab.go:302`) all handle this; the graphics core does not. Audit 28 area A said "true after a branch"; its probe did not Undo past the saved point and draw there.

Effect: `tab.modified()` and `gfxWork.Dirty()` are false, so closing the tab, quitting, switching project, Save All and Build (which reads the file from disk) do not see the work. The user has to press Save on a tab that looks clean. All graphics kinds share the core, so charsets, sprites, bitmaps and maps are affected. Also the `!binary` range tab uses `ed.Modified()` as its "write waits for an answer" flag.

Fix: give `Core` a generation like the buffer: when a new edit truncates the redo list and `savedDepth > len(undo)` of that moment, `Editor` must mark the saved point unreachable (`savedDepth = -1`). Cheapest: `Core` exposes a counter that increases when redo is dropped; `Editor.MarkSaved` stores the depth and `Modified` returns true when the redo list was cut below the saved depth. Size S. Test: save, Undo, new stroke, `Modified()` true, for charset and map.

## PROBLEM

### PROBLEM 1: `:e!` on a dirty text tab whose file turned binary drops the edits (S)

Repro: type in `inc.asm`, replace the file outside with bytes that hold a NUL, `:e!`.

Evidence (probe): status is the not-text notice; the buffer shows the binary bytes read-only; undo length 0 (`reloadDoc` clears the history when `why != ""`); local history holds no entry. `vimReload` (`vim.go:513`) does not call `histKeepBuffer` as the toast answers, `extBlocksSave` and the Reload command do. For a normal `:e!` the reload is one undo step (so Undo gets the text back); for the binary case nothing is left. Principle 4.5.

Fix: `vimReload` calls `s.histKeepBuffer(od, localhist.ActionDiscard)` when the tab is dirty, as `reloadDocCmd` does. Size XS. Test with a dirty tab and a NUL file.

### PROBLEM 2: a graphics tab that cannot reload shows a Go error and not that it still shows the old file (S)

Repro: open `f.64c`, replace it outside with `garbage not a charset`, focus the window.

Evidence (probe): status "Cannot open f.64c: gfxfile: .64c: length is 21 bytes, expected [2050]"; `g.ed` is the old editor (no reload). The Go error text and the package prefix reach the user (principle 2.5). The message does not say the tab keeps the old picture, and the Save that follows asks "File changed on disk" (correct and safe). Applies to every `binExtApply` reload failure (`binguard.go`, the `b.reload()` error branches).

Fix: a message "f.64c changed outside the editor, but the new file cannot be read as a charset (length 21 bytes, expected 2050). The tab still shows the old version; Save would replace the file." with a second action "Open as hex". Size S (one template plus the gfxfile error mapped to a size and kind).

### PROBLEM 3: `:e!` on an Untitled tab does nothing and says nothing (XS)

Repro: `:enew` or File > New, `:e!`.

Evidence (probe): status stays empty. `vimEdit` (`vim.go:494`) requires `od.doc.Path != ""` and returns silently otherwise. Principle 3.1. The File > Reload from Disk command gives the right reason ("Nothing to reload: this tab has no file on disk."); `:e!` should say the same text.

Fix: `else { s.status = s.tr.T("why_reload_none") }`. Size XS.

## PROPOSAL

1. `:w other-spelling` of the open file (XS): with a symlink to the tab's own file, `:w link` says "E13: File exists (add ! to override): inc.asm.lnk" and `:w! link` says "inc.asm.lnk is open with unsaved changes: save or close it first". The data is safe (the guard refuses), but the file is the tab's own. `vimWrite` and `vimSaveAs` compare `p == od.doc.Path` as strings (`vim.go:560`); use `sameFile`, so that `:w link` is a plain `:w` and a case variant on Windows or macOS (`INC.ASM`) also is. Not run on Windows.

## Checked, no issue

- Map keyboard editing, probe in `internal/ui/gfxed`: Space on the map puts one tile as one undo step; undo restores the cell; redo works. Cmd+Z during a held Space did not corrupt the history in the probe (the stroke ended at release, depth stayed consistent). Escape drops a rectangle (tests of audit 28 B).
- Clean text tab, file turns binary: read-only, bytes untouched on Save, "Open as hex" toast (`TestReloadTextTurnedBinaryIsReadOnlyAndKeepsBytes`). Same for the app's own write over the file (`docReloaded`). UTF-16 and UTF-32 cases reload both ways.
- Dirty text tab, file turns binary, with no focus check before the Save: the Save asks "File changed on disk" and "Reload" works (probe). Only the "Keep mine" path (BUG 1) loses.
- UTF-8 BOM, CRLF and a CRLF file without final newline round-trip (probe: BOM kept as the first character, CRLF kept after an edit).
- Gfx tab dirty, outside change: the Save asks (probe: modal shown, outside bytes kept until the answer).
- Quit, close project, open folder and close folder all go through `askUnsaved`; every editor (text, graphics, hex, disk, Effects) is in `unsavedItems`. Save All walks questions and continues (tests).
- Symlink save through `:w` of a link to the file in the project: the guard refuses a write under a dirty tab and names the file.
- Vim `:w`, `:w!`, `:wq`, `:x`, `:wall`, `:wqall`, `:saveas`, `:e!` by code reading: `:w!` only skips the read-only question (by design, commented); a not-text tab refuses write and saveas and lets `:wq` quit when unchanged.

## Not checked

- Windows and Linux runs (junctions, read-only attribute, case-insensitive paths, PowerShell UTF-16 files, the Windows rename error).
- Polish text of the messages named here (they would be new keys; existing ones read well).
- Disk image tab Save As, tape images, the Effects bank with an open text tab of the same file in a window (code reading only: `guardedWriteFile` blocks it).
- Whether `localhist.Skip` on the first 8192 bytes only (a NUL after that offset) lets a binary file into the history; BUG 1 holds for NULs in the first 8192 bytes.
- A Space key release lost when the window loses focus mid-stroke (Gio may not send it); not simulated.
