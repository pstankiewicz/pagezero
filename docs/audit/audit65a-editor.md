# Audit 65A: editor core and surroundings

Branch `f158-audit65a` from `f28-int` at `81dd5a4f` (Merge f157-drivelink),
2026-12-24. Broad audit of the code editor and the code around it. Audit 65B
ran at the same time on other areas.

Method: I read the code paths, then confirmed each finding with a targeted
probe test or an exact trace. The probe tests were deleted afterwards, as the
task asked. The coordinator stopped the audit early, so several areas are
not covered; they are listed at the end.

Totals: 2 bugs (B), 3 problems (P), 3 improvements (R).

## Bugs

### R65A-B1 Deleting whole lines moves the line markers to the wrong line

- Where: `internal/ide/breakpoints.go:374-388` (`ShiftedLine`, also used by
  `Bookmarks.Shift` at `internal/ide/bookmarks.go:240`). The same rule is in
  `internal/editor/view/fold.go:503-538` (`shiftFolds`) and
  `internal/editor/view/sticky.go:91`. The cause is in the data
  `internal/editor/buffer/buffer.go` (`replace`, the `Edit` struct) gives
  them.
- Scenario: lines `l1..l5`, with bookmarks on lines 2 and 3. Delete line 2 as
  a whole, meaning the range `[LineStart(1), LineStart(2))`. Vim `dd` does
  this (`lineSpan` in `internal/editor/vim/exec.go:377`), and so do a
  selected full line plus Delete and Shift+Down from column 0 plus Cut. The
  buffer reports `{Line:1 Col:0 Removed:1 Inserted:0 LineStart:false}`.
  `ShiftedLine` keeps line 2, because `line <= first` is true. It drops line
  3, because `line <= first+Removed` is true.
- Probe result: the bookmark of the deleted line `l2` now sits on `l3`. The
  real bookmark of `l3` is gone, and the status line says one bookmark was
  removed with the deleted lines.
- Impact on breakpoints: a breakpoint on a deleted line moves silently onto
  the next statement. The breakpoint that was really on that statement,
  with its condition and log message, is lost.
- Impact on folds: a collapsed fold that starts right after the deleted line
  is dropped and opens.
- Fix:
  - Give `buffer.Edit` a `WholeLines` flag, set in `replace` when `Col == 0`,
    the removed text ends in `\n`, and the inserted text is empty or ends in
    `\n`.
  - Handle the flag in `ShiftedLine`, `shiftFolds` and the sticky scopes:
    - lines before `first` stay;
    - lines `first .. first+Removed-1` are the deleted ones;
    - lines from `first+Removed` on move by `Inserted-Removed`.
  - Add regression tests in `internal/ide` (bookmarks and breakpoints after a
    `dd`-style edit) and in `view` (a fold after a deleted line stays).

### R65A-B2 Edits made of several spans drop every marker between the first and the last span

- Where: `internal/editor/view/find.go:331-360`. `ReplaceSpans` merges all
  replacements into one `rawEdit(first, last, merged)`. The edit it reports
  therefore covers every line between the first and the last span.
- Callers:
  - Rename Symbol: `internal/ui/rename.go:290`.
  - The reload after an outside change: `internal/ui/extdisk.go:430`. This
    is one span from the first to the last differing byte, so it has the
    same effect.
  - Local history restore: `internal/ui/localhist.go:657`, which replaces
    the whole buffer.
- Probe result: text `old\nb\nc\nd\nold\n`, Rename Symbol `old` to `new`.
  The buffer reports `{Line:0 Removed:4 Inserted:4}`. `ShiftedLine` then
  drops the bookmarks and breakpoints on lines 2-5, and `shiftFolds` drops
  the folds there, even though only lines 1 and 5 changed.
- The same happens when a file changes outside the editor in two places
  (git checkout, pull, a formatter, another editor). Every bookmark,
  breakpoint (with its conditions) and fold between the two changes goes.
  Undo does not bring them back.
- Fix:
  - `ReplaceSpans`: inside the `BatchSel`, apply the replacements one by one
    from the last to the first, as `ReplaceAll` already does below
    `maxStepwise`. Keep the merged edit only above `maxStepwise`.
  - `reloadDoc`: make a bounded line diff (common prefix and suffix, then
    per-hunk spans; `internal/gitdiff` may have a usable one) and pass the
    hunks to the fixed `ReplaceSpans`.
  - Local history restore: the same hunk diff, so that unchanged lines keep
    their markers.
  - Regression tests: a two-place rename keeps a bookmark between the
    places, and a two-hunk outside change keeps a breakpoint between them.

## Problems

### R65A-P1 Find and Replace in Files ignore unsaved buffers

- Where: `internal/ui/findfiles.go:137` (`search.Start` reads only the
  disk), `replaceInFiles` at `:470` and `replaceHit` at `:546`.
- The search reads the files on disk, so:
  - Text typed into an open tab and not saved yet is not found.
  - Replace All edits only the open buffers whose disk file had a hit. An
    open buffer that has the pattern only in unsaved text keeps the old
    name, which is easy to miss in a project-wide rename.
  - The confirmation counts the disk matches.
  - Hit lines and columns point into the disk text, so in an edited buffer
    a click lands on the wrong line, and a single Replace says "the match is
    gone".
- The manual (`docs/manual.md:3895-3935`) does not say this.
- Fix: give `search.FilesOptions` an overlay (absolute path to LF text) of
  the modified open documents, taken on the UI thread when the search
  starts, and search it instead of the disk file. Otherwise, at least say it
  in the manual and in the confirmation ("N open files have unsaved changes
  that are not searched").

### R65A-P2 `docByPath` stats every open document for every result file on the UI thread

- Where: `internal/ui/findfiles.go:453-467`, called per result file in
  `askReplaceInFiles` (`:441`) and `replaceInFiles` (`:478`), and per
  replace in `replaceHit` and `replaceFileHits`.
- Cost: up to 5000 result files times (1 + open documents) `os.Stat` calls
  on the UI thread. With 30 tabs that is about 155k stats, which takes
  seconds on a network share or a slow disk. This breaks UX rule 3.2: the UI
  thread never waits on the disk.
- Fix: stat the open documents once per call into a map keyed by
  `ide.PathKey`, falling back to `os.SameFile` only on a key miss. Or carry
  the open-doc match in the search result.

### R65A-P3 Renaming or moving an open file does not change its language

- Where: `internal/ui/renamefollow.go:261-268` (`followTabs`). It updates
  `od.doc.Path` but never `od.doc.Lang`, `od.doc.HL` or `setLanguage`.
- Probe: open `notes.txt` (plain text), rename it in the explorer to
  `notes.asm`. The tab stays plain text: no highlighting, completion, hover
  or diagnostics until it is closed and opened again. The reverse rename
  keeps the old language's features on a `.txt` file.
- Save As already handles this (`afterSaveAs`, `internal/ui/dialogs.go:258`).
- Fix: in `followTabs`, when `lang.ForPath(np).Name != od.doc.Lang.Name`, do
  what `SaveAs` and `afterSaveAs` do (new Lang and HL, then `setLanguage`
  and `LexAll`). Add a test for the rename `.txt` to `.asm`.

## Improvements

### R65A-R1 Partial move failure: the error status is overwritten

- Where: `internal/ui/explorer_move.go:41-50`.
- When some dragged entries fail to move (for example a folder and a file
  inside it are both selected), the error status is overwritten at once by
  `moveToast`. The user sees only "Moved N items".
- Fix: when `failed != nil`, add the failure count and the first error to
  the toast text, as the trash toast does with `trashNote`.

### R65A-R2 Path rename: byte slicing after a case-insensitive key match

- Where: `internal/ui/renamefollow.go:40`.
- `filepath.Join(to, p[len(from)+1:])` slices `p` by the byte length of
  `from` after a match that ignores case. On macOS and Windows a path whose
  case differs from `from` in letters whose lower and upper forms differ in
  byte length (for example `İ`) gets a wrong cut. This is rare.
- Fix: cut by the length of the matching prefix of `p` itself, for example
  by comparing element by element.

### R65A-R3 Bookmark navigation keys on a real Mac are not confirmed

- The owner reported in the coordinator session that setting bookmarks works
  but moving between them does not.
- Next/Previous Bookmark are Cmd+Alt+Shift+] and [ on a Mac
  (`internal/ide/keymap.go:314-315`). They rely on the patched Gio naming the
  key by its key code (`keymap_macpunct_test.go`). The handover lists the
  Mac Shift chords as unconfirmed.
- `stepBookmark` and `Bookmarks.Next` look correct in code: I traced
  wrapping, an empty set and the place itself.
- I could not confirm the cause without the GUI. Suggestions:
  - Ask the owner whether Go > Next Bookmark from the menu works.
  - If it does, the chord does not reach the window. Consider a
    second default chord without Shift punctuation, such as F2 and
    Shift+F2 as in JetBrains, after the free-key check.

## Areas checked without findings

- Buffer: the piece table, CRLF/CR normalisation and Encode, undo
  merge/batch/`BatchSel`/`JoinSince`, the saved-state index across trim and
  redo, and the undo byte cap.
- `document.Open` and `Save`: the size cap and the not-text detection.
  `fsutil.WriteAtomic`: the hard-link and owner in-place path and the
  rollback of `WriteSet`.
- Outside change detection (`extdisk.go`): stamps, coarse mtime hashing, the
  keep/reload toasts, and the questions before a save over a newer or
  vanished file.
- Explorer file operations (`internal/ide/files.go`): no root escape through
  `..` or symbolic links, a case-only rename, a folder into itself, and no
  overwrite on Move.
- Project path checks (`internal/project/paths.go`).
- Bookmark store: sort, Next, Restore validation and MoveFiles.
- Save As over an open file (`guardSaveAsBefore`).
- Replace in Files on disk: root checks, links, read-only files, mixed line
  endings, and undo checksums.
- The output parser of external tools (`internal/toolchain/parse.go`): caps
  on lines, line length, message, file name and numbers.
- The fuzzy matcher of the palette: bounded at 32 x 512 steps.

## Not covered (stopped early)

- Multi-cursor editing in the view beyond `ReplaceAll` and `ReplaceSpans`;
  the Vim mode (`internal/editor/vim`).
- Fold computation (`internal/editor/fold`), wrap, and large-file rendering.
- Completion, hover, signature and diagnostics providers
  (`internal/langedit`, the LSP bridge).
- The build pipeline itself (`internal/build`) and the default assembler
  integration.
- Local history internals (`internal/localhist`, `internal/ui/localhist.go`).
- The references panel, symbol rename planning (`internal/ide/symrename.go`)
  and the internals of tab and split-group lifecycle (`tabs.go`
  close/drop/MRU).
- An i18n key sweep of this area. The keys looked at had both locales and
  plural forms.
