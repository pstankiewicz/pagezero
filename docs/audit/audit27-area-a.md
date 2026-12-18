# Audit 27, area A (files and editing: saving, outside changes, unsaved work, undo)

Tree: f27-int (branch f43-audit-a), read-only. Paths repo-relative. Probes were temporary tests (`internal/ui/zz_probe_test.go`, `internal/editor/view/zz_probe_test.go`), deleted afterwards. Main code: `internal/ui/unsaved.go`, `internal/ui/tabs.go` (`closeTab`, `askUnsaved`, `saveAllNamed`), `internal/ui/dialogs.go` (`saveDoc`), `internal/ui/commands.go` (`saveAll`), `internal/ui/binview.go` (`saveBin`), `internal/ui/gfx.go` (`saveGfx`), `internal/ui/gfxed/files.go` (`WriteFileAtomic`), `internal/ui/music_sfx.go`, `internal/ui/extdisk.go`.

## Key findings (read first)

- Totals of this audit: BUG 1, PROBLEM 5, PROPOSAL 5. Re-check of audit 26 area A: 2 Fixed, 0 Not fixed, 0 Regressed.
- BUG 1 (S): the three non-text savers (graphics editor, hex tab, disk image) write through `gfxed.WriteFileAtomic`, not through the text pipeline. A symbolic link is replaced by a regular file (the target is not written), and a read-only file is overwritten with no question.
- PROBLEM 1 (M): graphics, hex and disk tabs ignore outside changes: a clean tab goes stale after `git checkout`, and a save over a changed file says "Saved" and loses the outside version (no history either).
- PROBLEM 2 (S): Build and Run (`saveAll`) do not save a dirty graphics or hex tab, so the build uses the old file with no notice.
- PROBLEM 3 (S): "Save all" at quit with a failing Effects save stalls with an empty status line; the reason is only in the Music panel note.
- PROBLEM 4 (S): closing an Untitled tab with "Save" (and `:wq`) saves the file but leaves the tab open.
- PROBLEM 5 (M): a binary or UTF-16 file opened as text is normalised on save (CR bytes change); no warning.
- Multi-caret editing, undo/redo and redo-to-final: a randomised property test found no fault (see "Checked, no issue").

## Re-check of audit 26 area A and area B fixes

Commands: `go test ./internal/ui -run 'TestSave|TestQuit|TestUnsaved|TestVimBang|TestKept|TestExt|TestNoSave|TestNoUnguarded' -count=1`: ok (10 s).

- Audit 26 PROPOSAL 1 (menu Save All skips an Untitled tab and says "Saved"): Fixed. `saveAllCmd` uses `saveAllNamed`; `TestSaveAllCmdUntitledAsksSaveAs` and `TestSaveAllCmdCancelStops` pass. Cosmetic left over: PROPOSAL 3.
- Audit 26 PROPOSAL 2 ("too big for it" omitted binary): Fixed. `save_undo_msg_off` now reads "too big or binary" (`internal/i18n/locales/en.toml`).
- Unsaved registry (`internal/ui/unsaved.go`): works for docs, graphics, disk, hex and Effects; `TestUnsavedBinaryTabAsks`, `TestUnsavedSFXAsksAndSaveAllSaves`, `TestUnsavedSFXDiscardWritesNothing`, `TestUnsavedSFXDroppedOnProjectClose` pass. Quit, close window, Exit, macOS Quit, close folder, open folder and close all tabs all go through `askUnsaved` (grep of callers). The failure path of its `Save` is PROBLEM 3.
- Effects undo (area B fix): `TestSFXUndoRedoKeys` exists and passes in the test group above (not re-probed by hand).
- Audit 25 items (save questions, `:w!`, `saveAll`): the tests listed above pass. Not Regressed.

## BUG

### BUG 1: symlink replaced and read-only ignored when saving graphics, hex and disk tabs (S)

Repro: in a project make `real.bin` and `link.bin -> real.bin`. Open `link.bin` in the hex tab, change a byte, Save. Same with a `.ctm` link in the graphics editor. Separately, open a 0444 `ro.bin`, change a byte, Save.

Evidence (probes in `internal/ui`): hex tab through a link: `saveBin` returns true, `link.bin` is now a regular file, `real.bin` still holds the old bytes `[1 2 3 4]`. Graphics tab through a link: "symlink kept=false", status "Saved". Read-only 0444 hex file: data became `[9 2 3 4]`, no modal, status "Saved". Read-only graphics file: no question, status "Saved". Cause: `gfxed.WriteFileAtomic` (`internal/ui/gfxed/files.go:426`) renames the temp file over `path` and never calls `document.ResolveLink` or checks the permission bits. The text editor does both (`document.WriteAtomic`, `saveAsks`). `saveBin`, `saveDiskModel` and `saveGfx` call it directly. On Windows a read-only attribute makes the rename fail with a raw error instead.

Fix: write through `document.WriteAtomic` (it follows links, keeps the mode, handles the Windows attribute) and ask the same read-only and link-out-of-project questions as `saveAsks`, or share them.

## PROBLEM

### PROBLEM 1: graphics, hex and disk tabs do not notice outside changes (M)

Repro: open `o.bin` in the hex tab, then `git checkout` or another program rewrites it. Focus the window.

Evidence: `extCheckAll` walks `s.docs` only (`extdisk.go:171`). Probe: clean hex tab keeps `[1 2 3 4]` after the file became `ZZZZ`. Edit a byte, change the file again, Save: returns true, file holds the tab's bytes, status "Saved", no question; the outside text is lost. Graphics probe: file replaced by "junk", `saveGfx` writes the editor's version over it, no question. None of these tabs keep local history (`histTrack` is for documents). `writeBlocked` (`tomlguard.go:83`) also ignores dirty hex and disk tabs, so an app write (Save As of a document, an export) over such a file is not refused. Principle 4.5.

Fix: extend the focus check to these tabs: clean tab reloads, dirty tab asks (reload, keep, as `extApply`); and let Save ask when the stat differs. Keep the old file in local history before a write.

### PROBLEM 2: Build and Run do not save dirty graphics and hex tabs (S)

Repro: edit `pic.kla` in the graphics editor (or a hex tab), press F5.

Evidence: probe, a `.kla` tab after `FlipH`: `saveAll()` returns true, the file is byte-identical, the tab is still modified. `saveAll` (`commands.go:345`) covers disk images and documents only. A source with `!binary "pic.kla"` builds with the old picture and no message.

Fix: either save these tabs in `saveAll` (they have a path), or toast "pic.kla has unsaved changes; the build uses the saved file" with a Save and build action. Needs a decision from the owner.

### PROBLEM 3: quit "Save all" with a failing Effects save stalls silently (S)

Repro: Effects edited, the effects folder not writable, File > Exit, "Save all".

Evidence: probe with the folder at 0555: `quit=false`, `status=""`, no modal, `mus.note="Cannot save: access to the file is denied"`. `sfxWork.Save` (`unsaved.go`) calls `sfxSave`, which writes the reason only to `mus.note`, which only the Music panel draws. When that panel is hidden the user clicked Save all and nothing happens. (A missing project does set the status: `sfx_no_project`.) Principle 3.1.

Fix: in `sfxWork.Save` copy `mus.note` to `s.status` on failure (XS), better a toast.

### PROBLEM 4: close tab or `:wq` on an Untitled tab saves but does not close (S)

Repro: new Untitled tab, type, click its close button, "Save", pick a name.

Evidence: probe: after the Save As the file exists, `tabsOf(un)==1`, the tab is still open. `closeTab` (`tabs.go:520`) calls `saveTab` -> `saveDoc` -> `saveAsDoc(od, nil)` with no continuation, unlike `saveAllNamed`, which passes `resume`. `:wq` (`vim.go`) has the same shape (`saveDoc` returns false, the quit is dropped). The user asked to close; they must close again.

Fix: for a document without a path, call `saveAsDoc(od, closeIt)`; the same for `:wq`. Same for an untitled graphics tab (`askSaveGfxAs(t, nil)`).

### PROBLEM 5: binary and UTF-16 files open as text and change on save (M)

Repro: `blob.dat` with bytes `00 01 0D 0A 0D 05 FF FE 00 0D`, or a UTF-16LE file made by PowerShell `>`. Open from the explorer, type one character, Save.

Evidence: `document.Open` has no binary check (`internal/editor/document/document.go:38`); `openPath` routes only known extensions. Probe: after Save the bytes were `78 00 01 0D 0D 05 FF FE 00 0D` (the `0A` is gone: `normalize` made carriage returns the dominant ending). Buffer probe: UTF-16 `61 00 0D 00 0A 00` saved as `61 00 0A 00 0A 00`. Edits are the user's, but nothing says the file is not text. Principle 4.5, 8.3.

Fix: on opening, if the first 8 KB hold a NUL, show a notice with "Open in hex" (the local history already has `localhist.Skip` for this rule); keep the bytes untouched while the buffer is unmodified.

## PROPOSAL

1. Same base name twice in the unsaved question (XS): two `main.asm` in `a/` and `b/` give "2 files have unsaved changes: main.asm, main.asm" (probe). `docWork.Name` uses `doc.Name()`; use `extName` (relative path) when names clash.
2. "Don't save" drops the text with no copy (S): `dropTab` and the quit path do not call `histKeepBuffer`, while a discard on reload does (`ActionDiscard`, `extdisk.go:322`). A mis-click on a danger button on quit loses the work for good. Keep the discarded buffer in local history (needs a new action name or `ActionDiscard`).
3. Save All status names the tab as before the save (XS): `TestSaveAllCmdUntitledAsksSaveAs` expects "Saved: Untitled" for a tab that is now `fresh.asm`. Collect the names after saving.
4. Save As is enabled in graphics, hex and disk tabs and only answers "Only text files can be saved under a new name here." (S): `menu.go:320` gates it on any tab. Disable it with that reason (principle 1.5). A read-only (capped) hex tab then has no way to keep its edits; say so in the reason.
5. Edit > Undo and Redo (S, code reading only, not run in a window): `cmdState` enables them for text tabs even with nothing to undo, and disables them in hex and graphics tabs where Cmd+Z works (`binview.go:529`); the palette command does nothing there (`editorDo` returns for `t.od == nil`). Route the command to the tab kind and use `why_nothing_undo`.

## Checked, no issue

- Randomised property test (300 seeds, 40 random steps each: typing, Return, Backspace, Delete, Tab, Shift+Tab, selection, add caret below, next occurrence, Alt+Up, comment toggle; three carets, mixed LF and CRLF text): undoing every step returns the original text with `Modified()` false, and redoing returns the final text.
- Text editor Save through a link, read-only, outside change, CRLF and mixed endings: covered by existing tests listed above, unchanged.
- Close, quit, switch project, close all tabs: all ask through the registry; a Save As cancelled in the flow stops it.

## Not checked

- Windows and Linux runs (junctions, read-only attribute, case-insensitive paths: `openBin` compares paths as raw strings, so `A.BIN` and `a.bin` could open two tabs; not tried).
- Polish text; screenshots; the native macOS quit path with a real window.
- Disk image tab save probes (same code as hex, `diskModel.save`).
- Local history restore followed by Save and Undo.
