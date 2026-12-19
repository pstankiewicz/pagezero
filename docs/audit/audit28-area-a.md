# Audit 28, area A (files and editing: saving, outside changes, unsaved work, undo)

Tree: f27-int (HEAD 0dee6ee4, branch f44-audit-a), read-only. Paths repo-relative. Probes were temporary tests (`internal/ui/zz_probe*_test.go`, `internal/ui/gfxed/zz_probe_test.go`), deleted afterwards. Main code: `internal/ui/unsaved.go`, `internal/ui/binguard.go`, `internal/ui/extdisk.go` (`reloadDoc`), `internal/ui/vim.go`, `internal/ui/shell.go` (`saveAllCmd`), `internal/ui/music_sfx.go` (`sfxSave`), `internal/ui/gfx_src.go` (`binLink`), `internal/editor/document/document.go` (`NotText`), `internal/ui/gfxed/kbd.go`.

## Key findings (read first)

- Totals of this audit: BUG 2, PROBLEM 5, PROPOSAL 5. Re-check of audit 27 area A: 11 Fixed (1 BUG, 5 PROBLEM, 5 PROPOSAL), 0 Not fixed, 0 Regressed. The known open point is confirmed and is BUG 1 and PROBLEM 1 below.
- BUG 1 (S): a text tab whose file becomes binary on disk (UTF-16 from PowerShell `>`, a NUL byte) is reloaded as plain text and is NOT marked non-text. The next edit and Save rewrite the bytes (CR and CRLF are normalised). Cause: `reloadDoc` never updates `NotText` and the read-only flag.
- BUG 2 (S): the Effects panel Save (and so Build, F5, Save All, quit) replaces `music/effects.sfx` with the default bank when the file did not parse. The user's hand-written file is gone, with no question.
- PROBLEM 1 (S): the reverse of BUG 1. A non-text tab keeps showing the old bytes after an outside change or `:e!`, says "changed outside the editor and was reloaded", and stays read-only for good when the file turns into text.
- PROBLEM 2 (S): the Effects save has none of the save safety: read-only file, change on disk since load, a text tab of the same file saved meanwhile. It overwrites silently.
- PROBLEM 3 (XS): menu Save All and `:wall` stop after the first save question (read-only, link, newer file) and say "Saved". The other dirty files stay unsaved.
- PROBLEM 4 (S): `:w name` on a non-text tab writes a normalised copy and says it is written; `:saveas name` shows the raw Go error "document: the file is not text".
- PROBLEM 5 (S, code reading): a graphics tab edited in a `!binary` range writes to the file at every commit with no read-only question and no local history copy.
- Keyboard pixel drawing: undo, redo, modified flag and stroke end checked by probe; no fault (see "Checked, no issue").

## Re-check of audit 27 area A

Command: `go test ./internal/ui -run 'TestUnsaved|TestCloseUntitled|TestVimWq|TestDontSave|TestCloseTabDont|TestSaveAll|TestNotText|TestEditUndo|TestHex|TestGfx|TestBuild|TestWriteBlocked|TestSave|TestQuit' -count=1`: ok.

- BUG 1 (symlink and read-only ignored by graphics, hex, disk saves): Fixed. All three go through `binSaveAsks` and `binWrite` (`internal/ui/binguard.go`), which use `document.ResolveLink` and `document.WriteAtomic`. `TestHexSaveKeepsSymlink`, `TestGfxSaveKeepsSymlink`, `TestHexSaveReadOnlyAsksOnce`.
- PROBLEM 1 (outside changes ignored by those tabs): Fixed. `extCheckAll` also runs `binJobs`; clean tabs reload, dirty tabs ask, Save over a newer file asks, the old file goes to local history. `TestHexCleanTabFollowsOutsideChange`, `TestHexDirtyTabAsksAndSaveOverChangedFileAsks`, `TestGfxCleanTabReloadsAndDirtySaveAsks`, `TestWriteBlockedCountsDirtyHexTab`.
- PROBLEM 2 (Build and Run skip graphics and hex tabs): Fixed. `saveAll` walks the registry. `TestBuildSavesDirtyGfxAndHexTabs`, `TestBuildStopsWhenBinarySaveNeedsAnswer`.
- PROBLEM 3 (Effects save failure silent at quit): Fixed. `sfxWork.Save` calls `saveFailNotice`. `TestUnsavedSFXSaveFailShowsReason`.
- PROBLEM 4 (close tab and `:wq` on Untitled do not close): Fixed. `TestCloseUntitledSaveClosesTab`, `TestVimWqUntitledSavesAndCloses`.
- PROBLEM 5 (binary and UTF-16 open as text): Fixed on open, with a gap on reload (BUG 1, PROBLEM 1). `document.NotText` makes the buffer read-only, `Save` and `SaveAs` return `ErrNotText`, a toast offers "Open as hex". `TestNotTextFileOpensReadOnly`.
- PROPOSAL 1 (same base name twice): Fixed. `TestUnsavedNamesTellSameNamesApart`.
- PROPOSAL 2 ("Don't save" leaves no copy): Fixed. `TestDontSaveKeepsTextInHistory`, `TestCloseTabDontSaveKeepsText`.
- PROPOSAL 3 (Save All names the old tab name): Fixed. `TestSaveAllStatusListsNewName`.
- PROPOSAL 4 (Save As in graphics, hex, disk tabs only answers a refusal): Fixed. `binSaveAs` and `diskSaveAs` save under a new name and the tab follows the file. `TestHexSaveAsFollowsNewFile`.
- PROPOSAL 5 (Edit > Undo and Redo ignore hex and graphics tabs): Fixed. `TestEditUndoStateFollowsTab`, `TestEditUndoStateGraphicsTab`.

## BUG

### BUG 1: a text tab that turns binary on disk is reloaded as text and a later save rewrites the bytes (S)

Repro: open `t.dat` (text, CRLF). Another program rewrites it as `AB 00 0D 0A CD 0D EF 00 01 0A` (a NUL, CRLF, a lone CR). Focus the window (the tab is clean and reloads). Type one character, Save. The same happens with a UTF-16 file written by PowerShell `>`, `git checkout`, or an export over the file.

Evidence (probe): after the focus check `NotText=""`, `ReadOnly=false`, status "t.dat changed outside the editor and was reloaded.", buffer `AB 00 0A CD 0A EF 00 01 0A` (every CR turned into LF in memory). After `Save` the file holds `78 41 42 00 0A CD 0A ...`: the `0D` bytes are gone and there was no question. With `docReloaded` (an app write over the file, `internal/ui/tomlguard.go:61`) the same: buffer `n 00 p 0A`. Cause: `reloadDoc` (`internal/ui/extdisk.go:371`) only replaces text and line endings; `document.Open` is the only place that sets `Document.NotText` and `Buf.SetReadOnly`. All reload paths (`extApply`, the "Reload" answers, `:e!` in `vimReload`, `reloadFromDisk`) go through `reloadDoc`. This is the "text file that becomes binary and is reloaded" case of the task.

Fix: in `reloadDoc` compute `document.NotText(nt.Bytes())` first. If non-empty, set `od.doc.NotText`, make the buffer read-only, drop undo, show `notTextNotice` (with "Open as hex") instead of "reloaded". Keep the previous text in local history (it already is: `ActionOutside`). Size S. Add a test next to `TestNotTextFileOpensReadOnly`.

### BUG 2: Effects Save replaces an unparseable `effects.sfx` with the default bank (S)

Repro: `music/effects.sfx` has a syntax error (hand edit, merge conflict markers). Open the Music panel, Effects tab: it shows the problem line and one default `effect1`. Change anything (volume), then Save, Save All, F5 or quit with "Save all".

Evidence (probe): `problem="music/effects.sfx: line 1: expected '.' or '=', but got 'i' instead"`, `effects=1`; after `saveAll()` returned true, no modal, the file started with `format = "pagezero-sfx 1"` and held only `effect1`. The user's text is gone. `sfxOpen` (`internal/ui/music_sfx.go:130`) falls back to the default bank when `Parse` fails and `sfxSave` never looks at `f.problem`. The local history may hold a copy (`guardedWrite` keeps the file it replaces when the history is on); not checked, and the user is not told to look there. Build (F5) saves it with no question, because the registry saves a dirty bank.

Fix: while `f.problem` is set, `sfxSave` and `sfxWork.Dirty` must not write over the file: ask "The file has an error and Save replaces it with this bank. Replace?" (keeping the old file in history, saying so), or make the bank read-only with an "Open the file" action. Size S.

## PROBLEM

### PROBLEM 1: a non-text tab is not re-checked after an outside change or `:e!` (S)

Repro: open `b.dat` (`61 00 62 0A`, read-only, notice shown). Replace it outside with `hello\n` (or with other binary bytes). Focus the window. Also `:e!`.

Evidence (probe): after the focus check the buffer still holds `a 00 b 0A`, `NotText="nul"`, `ReadOnly=true`, status "b.dat changed outside the editor and was reloaded." A second outside change: buffer unchanged again. `:e!` prints nothing and changes nothing. `reloadDoc` skips the text swap when `b.ReadOnly()` (`extdisk.go:374`) but still marks the tab saved and in step. Result: a wrong message and a stale view; a file that became plain text can only be edited after closing and reopening the tab. No loss (the tab cannot be saved), so this is not a BUG. It shares the fix of BUG 1: decide `NotText` again at every reload, make the buffer writable when the text is clean, and say "reloaded" only when it was. Size S (same change).

### PROBLEM 2: Effects Save ignores read-only files, outside changes and a saved text tab (S)

Repro: (a) `chmod 444 music/effects.sfx`, edit the bank, Save. (b) Load the panel, change `effects.sfx` outside (git checkout), edit the bank, Save. (c) Open `effects.sfx` as a text tab, edit and save it, then Save in the panel.

Evidence (probe, a and b): read-only: `saveAll()` true, no question, file overwritten. Outside change: after `extFocus` and a bank edit, Save wrote the bank over "OUTSIDE", note "Saved music/effects.sfx.", no modal. `sfxOpen` reads once per project session (`f.loaded` is reset only by `sfxReset`), and `extCheckAll` does not know the bank. Text and graphics tabs ask in all three cases (principle 4.5). (c) from code reading, not run.

Fix: give the bank a `binFile`/`binSubject` (it has a path and a content hash), so it shares `binSaveAsks` and the focus check; a clean bank reloads, a dirty one asks. Size M.

### PROBLEM 3: menu Save All and `:wall` stop after a question and still say "Saved" (XS)

Repro: two dirty tabs, the first a read-only file, the second plain. File > Save All. Answer "Save" to the read-only question.

Evidence (probe): first file written, second file still dirty (`nop` on disk), status "Saved", no modal. `saveAllCmd` (`internal/ui/shell.go:1175`) calls `saveAllNamed` without `extResume`, so `s.ext.then` is nil when `saveQuestionFn` takes it, and the answer cannot continue the walk. Its own comment says the answer "carries on with the remaining files". Quit, close all and Build do wrap the walk (`askUnsaved`, `saveAllThen`). Not bisected whether this is a regression of the audit 26 fix.

Fix: `s.extResume(func() { s.saveAllNamed(done) })` in `saveAllCmd`, as `askUnsaved` does. Add a test with a read-only first file. Size XS.

### PROBLEM 4: `:w name` on a non-text tab writes a changed copy; `:saveas` shows a raw error (S)

Repro: open `b.dat` (`61 00 62 0D 0A 63 0D 64 0A`), `:w copy.dat`, then `:saveas copy2.dat`.

Evidence (probe): `copy.dat` holds `61 00 62 0A 63 0A 64 0A` (CR bytes normalised) and the status says `"copy.dat" written`. `:saveas` gives "Cannot save copy2.dat: document: the file is not text" (a Go error text, principle 2.5). Save As from the menu is refused with the proper notice, so the flows disagree. `vimWrite` calls `Buf.Encode` and `guardedWriteFile` directly (`internal/ui/vim.go:556`) and `vimSaveAs` maps the error with `osErrText`.

Fix: in `vimWrite` and `vimSaveAs` return `notTextNotice` when `od.doc.NotText != ""`, as `saveAsDoc` does (the user can copy the file in the explorer). Size S.

### PROBLEM 5: a graphics tab on a `!binary` range writes every change with no read-only question and no history copy (S, code reading)

Repro: in source, `!binary "spr.bin",64`, open the graphics editor at the caret (`editBinary`), draw. Make `spr.bin` read-only first to see the missing question.

Evidence (code reading, not run in a window): `ed.OnCommit` calls `binLink.sync` -> `source.WriteBinary` (`internal/gfx/source/binary.go:311`) -> `writeAtomic(real, ..., fi.Mode().Perm())`. It keeps the mode and renames over the file, so on macOS and Linux a 0444 file is replaced without a word (on Windows the raw rename error reaches the status line). `histKeepFile` is not called, so the file's previous bytes are not in local history, and the first write already happens at the first stroke. The same file open in a hex tab is handled by the outside check. It is the one writer left outside the shared safety of `binguard.go` (audit 27 BUG 1 was the same shape). The "changes are saved at once" design is stated in the status text `gfx_saved_binary`.

Fix: ask the read-only question once per tab (`roOK`), keep one history copy of the file before the first write of a tab session, and say it once ("saved at once to spr.bin"). Size S.

## PROPOSAL

1. Save and Save As stay enabled on a non-text tab and only show a notice (XS): `cmdState("file.save")` and `file.saveAs` return enabled with an empty reason (probe). Principle 1.5: disable them with the reason from `notTextMsg`, or leave and say "Open as hex" in the reason.
2. `:wq` and `:x` on a non-text tab cannot quit (XS): the status line shows the not-text notice and the tab stays. Vim users expect `:wq` of an unmodified read-only file to quit; let it quit when there is nothing to save (`:q` works).
3. Two tabs of the same file by different spelling (S): `openBin` and the graphics `openGfxFile` compare paths as raw strings (`internal/ui/binview.go:73`, `gfx.go:364`), unlike `openFile` which uses `os.SameFile`. `link.bin` and `real.bin`, `A.BIN` and `a.bin` (Windows, macOS) open two tabs. The outside check keeps them from losing data, but the user sees two "different" tabs and answers newer-file questions. Use `sameFile`. Not run on Windows.
4. The effects file takes its line ending from the focused document (XS): `sfxSave` uses `s.doc.Buf.EOL()` (`music_sfx.go:395`). Saving the bank while a CRLF source is focused turns the whole file CRLF in a project that is LF. Keep the file's own ending, as `reloadDoc` does for text.
5. No "Reload from disk" command (M): reloading a clean or dirty tab by choice exists only as Vim `:e!` and as the answer to an outside-change toast. Principle 1.1 says a feature that only exists as a key is not done. A `file.reload` command (palette, File menu, disabled reason for Untitled) that calls `reloadDoc` after `histKeepBuffer(ActionDiscard)` would also be where the BUG 1 fix is exercised by hand.

## Checked, no issue

- Keyboard pixel drawing, probes in `internal/ui/gfxed`: a Space stroke is one undo step; Delete clears one pixel as one step; Cmd+Z during a held Space does nothing and the stroke ends normally at release (the history is not corrupted, only no feedback; the mouse behaves the same); after release Undo, Undo, Redo x3 return the glyph to its states; `Modified()` is false at the saved point after Undo and Redo, true after a new branch, and true after a branch that returns to base. A save during a held stroke writes the last committed state, and the stroke makes the tab modified at its end.
- Unsaved registry: docs, graphics, hex, disk and Effects all in `unsavedItems`; Save all at quit, `saveAllNamed` and close tab paths ask in order and stop on a question; Untitled closes after Save As.
- Text editor: symlink, read-only, newer file, CRLF, lone CR files, Latin-1 bytes, a form feed, DEL and ESC bytes, a CRLF file without a final newline round-trip byte for byte after an edit; a mixed file is made uniform with the existing notice (`mixedNotice`).
- Hex tab opened from the not-text notice follows outside changes through `binJobs`.

## Not checked

- Windows and Linux runs (junctions, read-only attribute, case-insensitive paths, PowerShell UTF-16 files); the Windows rename error of PROBLEM 5.
- Polish text of the messages named here (they use existing keys).
- Whether local history holds the replaced file in BUG 2 and PROBLEM 2 (a guarded write keeps it when the history is on; not read back).
- A Space key release lost when the window loses focus mid-stroke (Gio may not send it); not simulated.
- Disk image tab Save As and tape images.
