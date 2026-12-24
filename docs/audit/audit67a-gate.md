# Audit 67A: release gate for 1.9.0, editor and shell (regression only)

Branch `f175-audit67a`, from `f28-int` at `3521a495` (Merge f174-musicflake).
Scope: what changed since `v1.8.0` in the editor and the application shell.
This is a regression-only check, not a fresh sweep: undo-restored markers
(`buffer.Stash`, `internal/ui/markstash.go`, fold stashes), MoveLines and the
Move/Duplicate Line commands and keys, Find in Files on unsaved buffers,
`gitdiff.Spans`, settings edits (`internal/settings/edittable.go`) and the
settings load error UI, the Go to File index, per-process crash files,
plural forms, the session size cap and damaged session, window size and
position restore (with the Gio placement patch), the Git panel menus and new
operations (Clone cleanup), Encyclopedia temp folders, the idle dock
auto-close, the macOS key code fix and the Linux xkb naming patch.

Totals: 1 bug (B), 3 problems (P), 6 remarks (R).

Probes were temporary tests (deleted). No GUI was started.

## Bugs

### R67A-B1: Linux: AltGr chords are renamed after the key's base symbol, so Ctrl+\ and other AltGr shortcuts stop working on AZERTY, Nordic and Swiss layouts

`third_party/gioui.org/app/internal/xkb/shortcut.go:25` (`shortcutSym`),
called from `third_party/gioui.org/app/internal/xkb/xkb_unix.go:169`.

The patch is meant to name a **Shift**-level key by its level 1 symbol.
But `shortcutSym` only checks that the current symbol differs from level 1
and that Ctrl, Alt or Super is held. AltGr (ISO_Level3_Shift, Mod5) is not
one of the modifiers Gio reports (`Modifiers()` reads Control, Shift, Mod1
and Mod4 only). So a level 3 (AltGr) symbol typed with Ctrl is renamed too.

Failure scenarios (Ctrl is the only reported modifier):

- French AZERTY: `\` is AltGr+8, level 1 of that key is `_`. Ctrl+AltGr+8
  was named `\` in 1.8.0 and fired Split Right (Ctrl+\). Now it is named `_`
  and fires nothing.
- Swedish, Finnish, Norwegian, Danish: `\` is AltGr on the key right of 0
  (level 1 `+`). Ctrl+AltGr+that key is now `Ctrl++`.
- German: `]` is AltGr+9. Ctrl+AltGr+9 is now `Ctrl+9`.

Probe (pure function, deleted): `shortcutSym('\\', '_', ModCtrl)` gives
`_`; `('\\', '+', ModCtrl)` gives `+`; `('[', '(', ModCtrl)` gives `(`;
`(']', '9', ModCtrl)` gives `9`. The test table has no AltGr case. The
CHANGELOG says the patch was written without a Linux build. These layouts
are not in the test table.

Fix: rename only when the key's active level is the Shift level. In
`DispatchKey`, pass `xkb_state_key_get_level(state, kc, layout) == 1` (or at
least require `ModShift` in `mods`) and leave level 2 and up (AltGr) alone.
Add table cases for `('\\', '_', ctrl)`, `('\\', '+', ctrl)` and
`(']', '9', ctrl)`, each expecting the current symbol to stay. Update the
note in `PAGEZERO.md` and the patch file.

## Problems

### R67A-P1: Settings dialog on an unreadable settings.toml: word wrap, video standard and SID chip change in the app while the dialog says "Not saved"

`internal/ui/settings_dialog.go:625` (`s.look.wordWrap = mode`), `:473` (the
same for the backward step), `:610` (`s.emuSetVideo(v)`) and `:694`
(`s.emuSetSID(v)`), before `settingsWrite` (`:320`), which refuses while
`st.broken != nil`.

The R65E-P1 fix makes `settingsWrite` refuse every change while the file
does not load. But these three rows apply their side effect before calling
it. Failure: `settings.toml` has a duplicate table, the user opens Settings
and toggles Word wrap. New tabs now wrap (`s.look.wordWrap` "" to "on",
probe-confirmed), while the row still shows the old value and the note says
"Not saved: settings.toml cannot be read (line 4)…". With the SID chip, the
running built-in machine switches chips, but the row and the file do not.
The next press computes the same value again, so the row never moves.

The toggles that go through `saveSetting` (Vim, minimap, inlay and the
others) are consistent: their write fails and they revert.

Fix: apply the side effect only when `settingsWrite` returned true. Move
`s.look.wordWrap = …`, `emuSetVideo` and `emuSetSID` after a successful
`settingsWrite` (for example, in the `if s.settingsWrite(...)` branch at
`:716` and at `:474`). Add a test like `TestSettingsDialogOnAnUnreadableFile`
for setWrap and setSIDModel that checks `s.look.wordWrap` and the emulator
SID stay unchanged.

### R67A-P2: macOS: Quit (Cmd+Q, File > Exit, Dock Quit, logout) saves the window position read at the last focus or resize, not where the window is

`internal/ui/nativemenu.go:114` (`nmBeforeQuit`: `saveSession` with no
`windowRead`). Compare `internal/ui/ui.go:643` and `:650`: the position is
read only on a `ClosingEvent` or a `ConfigEvent`.

Gio has no move event on macOS (`os_macos.m` has no `windowDidMove`). On a
Mac the normal quit is `nativeTerminate`, which never gets a
`ClosingEvent` or a `DestroyEvent`. Failure: the user drags the window to
the other monitor while it keeps the focus, then presses Cmd+Q. The session
keeps the frame from the last focus change, and the next start opens the
window where it was before the drag. That case is exactly the feature's
promise ("opens at the size and the place it had when it was closed").
Closing with the red button works (ClosingEvent).

The same quit path also skips `settingsFlush`, `histFlush`, `cleanRunDir`
and `cleanEncRunDir`, which run only in the `DestroyEvent` branch
(`ui.go:631-636`). That part was already true in 1.8.0, so it is not a
regression. But the new CHANGELOG line for the Encyclopedia ("removed once
that run has ended, and at exit") is not true for a Mac quit.

Fix: keep a `func()` that reads the placement (set in `Run` beside
`closeWindow`), and call it at the start of `nmBeforeQuit`. Check on a Mac
that `Window.Run` does not block inside the terminate reply. Also call
`cleanEncRunDir` and `cleanRunDir` there, and give `settingsFlush` and
`histFlush` a bounded wait, as the `DestroyEvent` branch does.

### R67A-P3: CHANGELOG (Unreleased) contradicts itself on two new features

`CHANGELOG.md:21` says "The position is left to the system (the toolkit
cannot set it)". The next entry (`:22`) says the window opens at its old
place. `CHANGELOG.md:80` says "Undo brings the text back, not the marks". The
entry for f163 (Editor: Undo puts back the bookmarks, breakpoints and folds)
says the opposite. Both stale lines come from an earlier step of the same
work.

Fix: delete entry `:21`, and delete the last sentence of `:80` (or replace
it with "Undo puts them back, see below").

## Remarks

### R67A-R1: A crash trace is lost when a new run gets the same process id; empty crash files of killed runs are never removed

`internal/crashlog/crashlog.go:81` skips `crash-<own pid>.log`, and the
`O_TRUNC` open that follows empties it. If a crashed run's pid comes back
(PIDs are reused quickly on Windows, and under a PID namespace such as
Flatpak, Snap or a container the pid can be the same on every run), its
trace is truncated without being merged. Probe (deleted): a non-empty
`crash-<pid>.log` gave `crashed=false`, an empty `crash.log` and the file
truncated to 0 bytes. Also, an empty `crash-N.log` of a run that was killed
(force quit, `kill -9`) is never removed, so they pile up in the config
folder. Fix: collect the own-pid file too (no file of this process exists
yet). Remove empty `crash-*.log` files older than some days, or those whose
pid is not running.

### R67A-R2: A failed Clone may remove a folder it did not make (time-of-check race)

`internal/gitrepo/ops.go:311`. `Clone` checks that `dest` does not exist,
then runs `git clone`, and on failure runs `RemoveAll(dest)`. If something
makes `dest` between the check and git's own check (a second clone, the user
in Finder), git refuses with "already exists and is not an empty directory",
and the cleanup deletes that folder. The window is milliseconds wide. Fix:
create `dest` with `os.Mkdir` first, which is exclusive. `git clone` accepts
an empty existing folder. Remove only a folder this call made.

### R67A-R3: A second damaged session overwrites the first session-damaged.json

`internal/ui/shell.go:837`. `os.Rename` replaces an existing
`session-damaged.json`. A transient read error (permission, a file locked
by antivirus on Windows) also counts as damage, and the session is moved
aside. Only the newest copy is kept. The manual does not mention
`session-damaged.json` or the session size cap (only the CHANGELOG does),
which goes against ux-principles 1.6. Fix: add a numbered or timestamped
name, keep at most N. Treat only a parse error as damage. Add one line to
the manual's Session item.

### R67A-R4: The PaletteMRU doc comment now sits on the Window field

`internal/ide/session.go:262-265`. The new `Window` field was put between
the `PaletteMRU` comment and its field, so `go doc` shows the palette text
for `Window`. Move the field above the comment.

### R67A-R5: A Polish count with no plural group that the locale test does not see

`pl.toml` `prof_total_sampled`: `{{.Cycles}} cykli` has no plural group
(`Cycles` is not in `countNames` of `plural_count_test.go`, while the other
new messages do use `[[Cycles:…]]`). Low impact (sampled cycle counts are
large). Fix: use `[[Cycles:cykl|cykle|cykli]]`, and add `Cycles`, `Lines`
and `Frames` to `countNames`.

### R67A-R6: A settings key's trailing comment is dropped on edit; a dotted root key with a multi-line array refuses a valid edit

`internal/settings/edittable.go:121` and `:136` replace the whole key line,
so `language = "en" # mine` loses the comment. When the only `editor.*`
root key is a multi-line array (`editor.x = [` … `]`), a new key is
inserted after its first line (`rootLast = i`, `:144`). The result does not
parse, and the guard refuses the edit (EditWouldBreak) instead of making
it. Neither writes a broken file. Fix: keep the text after the value when
it starts with `#`. Set `rootLast` to `valueEnd(lines, i)`.

## Checked and found right

- `buffer.Stash`: stashes are taken only inside listeners, an edit with
  stashes never merges into the previous group, Undo restores after its own
  change's text is back (later changes of the group undone first), Redo
  restores the stashes its undo took, and `undoBytes` adds and subtracts the
  same `stashBytes` (Edit adds, Undo subtracts `g.bytes()` before clearing
  `undone`, Redo adds after setting it). A Deleting merge into a stash group
  restores against the text before the first change, which is the text
  Undo gives back. `JoinSince`, `BatchSel` and `mergeSel` keep the changes
  separate. `markStash` and `foldStash` hold the document or editor weakly.
  `Bookmarks.Add` and `Breakpoints.PutBack` skip a line that has a marker
  again.
- `ShiftedLine` for `WholeLines` (with Inserted 0, less than, equal to and
  more than Removed) and `Moved`.
- Move/Duplicate Line keys: in both presets, Local where they must be. The
  keymap line tests pass.
- Find in Files: an unsaved buffer is searched in its LF text and paired by
  index with the document it came from (`ffDocs` checks that the document
  is still open at that path). `stopFiles` clears the document references.
- `gitdiff.Spans` checks its result with `apply` and falls back to one span.
- Settings edits: the `Parse` guard writes nothing that does not load.
  `Validate` is pure (no file checks), so a valid file is never refused
  because of its environment. Quoted, spaced and dotted keys, the BOM, CRLF
  and inline tables are handled. `ensureSettingsFile` uses O_EXCL.
- The Go to File index is rebuilt after a tree change (`treeGen`) and after
  a root change.
- Session cap: `encodeSession` stays within `MaxSessionSize` or fails and
  writes nothing. The current workspace comes first and is trimmed inside.
- Window restore: `ClampWindow` and `PlaceWindow` (half-overlap rule, title
  bar kept on screen). X11 close goes through WM_DELETE_WINDOW, so it reads
  the position, and Windows sends a ConfigEvent on a move.
- Encyclopedia temp folders are retired while a run is active and swept by
  `poll`.
- Locale key sets: EN and PL have the same 5726 keys.
- Targeted tests pass: `internal/i18n`, `internal/settings`,
  `internal/crashlog`, `internal/search`, `internal/editor/buffer`,
  `internal/gitdiff`, and the Window, Session, keymap line and Mac
  punctuation tests in `internal/ide`.

## Not covered

- B1 is shown on the pure function, with the layouts' level symbols taken
  from their xkb definitions. No Linux machine was used.
- P2 was traced in the code. No Mac GUI run was made (rule: never launch the
  GUI).
- Git panel menus and new operations beyond the Clone cleanup and Rename to
  the same name: audits 64B and 66B covered them, and only the f171 diff
  was re-read here.
- Idle dock auto-close and the macOS key code fix were audited in 64B. They
  were re-read here, not probed.
