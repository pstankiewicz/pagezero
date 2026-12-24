# Audit 65E: application shell

Branch `f164-audit65e` from `f28-int` (`ea599e6f`, "Merge f159-fix65a").
Read-only audit. Probes were temporary tests (`zz_probe65e_test.go` in
`internal/settings` and `internal/ui`), run alone with `-run`, and deleted
before this commit. No GUI was started, `tools/verify` was not run, and the
full `./internal/ui` suite was not run. The coordinator stopped the audit
early, so the report is partial. The areas that were not covered are listed
at the end.

Classes: B = bug (data loss, a wrong result, a crash), P = problem (a UX
rule break, a misleading message, a gap that will bite), R = remark.

Totals: 2 B, 6 P, 4 R.

## Bugs

### R65E-B1: a one-line settings edit can make settings.toml unreadable, and every setting falls back to the defaults without a message

`internal/settings/edit.go:218-257` (`setTableKey`), `:167-210`
(`editSettingsText`).

`setTableKey` finds a table only when its header line, trimmed, is exactly
`[table]`, optionally followed by a comment (line 226). It finds a key only
when the name before `=` is the bare key. When the file is valid TOML but the
table or the key is written another way, the function appends a second
`[table]` (or a second key), and the result is no longer valid TOML. Probed
with `SetEditorMinimap` on files that `Load` accepts:

- a UTF-8 BOM before the first table (`"\ufeff[editor]\n..."`), which Windows
  Notepad before 1903 and PowerShell 5 `Out-File -Encoding utf8` write:
  "Key 'editor' has already been defined";
- `[ editor ]` (spaces inside the brackets, valid TOML): the same error;
- `["editor"]` (a quoted table name): the same error;
- `editor.minimap = false` at the root (a dotted key): "Key 'editor.minimap'
  has already been defined";
- `editor = { minimap = false }` (an inline table): "Key 'editor' has already
  been defined";
- `"minimap" = false` inside `[editor]` (a quoted key): the key is defined
  twice.

`editSettingsText` writes whatever `f` returns. Only `editTrust`
(`trust.go:201-213`) refuses to edit a file that does not parse, and it checks
the input, not the output. So "Trust Project Folder", a tool path from the
Settings dialog, the theme, the language and every toggle can all break the
file in the same way.

The probe ran in the window, with a real config folder. The file
`"\ufeff[editor]\nminimap = false\n\n[ui]\ntheme = \"solarized-dark\"\n\n[trust]\nfolders = [<project>]\n"`
loads, and the project is trusted. Then View > Minimap was run once. The file
became `...[trust]\nfolders = [...]\n\n[editor]\nminimap = true\n`, and
`Load` failed with "line 10: Key 'editor' has already been defined". After
the next snapshot reload (`hwRefresh`, `internal/ui/hardware.go:66-71`, which
puts `settings.Default()` in place of a file that fails to load), the window
had `Trusts(project) == false` and `UI.Theme == ""`. The status line was
empty. At the next start every setting is the default (see R65E-P1): no
trusted folders, so builds that need trust, git and project scripts are
refused. Tool paths, the VICE path, ROMs and the Ultimate host are gone too.
The text of the file is still there, but the user cannot see that the cause
is a duplicate table, and every later toggle says "Saved." while it changes
nothing.

Fix:

1. In `editSettingsText`, after `f`, parse the result with `Parse`. When the
   input parsed and the output does not, write nothing and return an error.
   This is the general guard, and it covers every writer.
2. In `setTableKey`, skip a leading BOM. Compare headers with the spaces
   inside the brackets removed and a quoted name unquoted. Compare key names
   unquoted.
3. When the table is defined as a dotted root key or an inline table, return
   an error ("edit this key in the settings file") and do not append.

Regression tests: one per case above, each checking that `Load` succeeds
after the edit and that the value changed (or that a clear error came back
and the file is unchanged).

### R65E-B2: Go to File keeps the first project's file list after another folder is opened, and never sees new files

`internal/ui/palette.go:141-152` (`ensureIndex`); the index is built once in
`internal/ide/quickopen.go:35`.

`ensureIndex` replaces the index only when
`s.pal.idx.Root != root && !s.pal.idx.Started()`. An index that has been
opened once has started, so it is never replaced. Nothing else resets
`s.pal.idx` (grep: the only assignment is line 147). Probe (harness, real key
events):

1. Open the demo project, press Cmd+P and wait for the index.
2. Create `newfile.asm` in the project, press Cmd+P and type "newfile": 0
   results.
3. Open another folder with `zzother.asm` (`openFolderPath`). The explorer
   root is the new folder, but `s.pal.idx.Root` is still the demo project.
   Typing "zzother" gives 0 results, and typing "util" lists
   `src/lib/util.asm` of the old project.

`paletteRun` joins the hit with `p.idx.Root` (`palette.go:283-293`), so Enter
opens a file of the project that is no longer open. The breadcrumbs file
picker (`internal/ui/crumbs.go:345`) and the palette modes
(`palmodes.go:549`) read the same stale index. The user cannot fix this
without restarting.

Fix: in `ensureIndex`, replace the index when `idx.Root != root`. Also drop
it (start a new one when the palette next opens) when the explorer tree
changes: a file is created, renamed or deleted, or the folder is refreshed.
A tree generation counter compared on each palette open is enough. Tests:
the probe above, as two regression tests (folder switch, and a file created
after the index was built).

## Problems

### R65E-P1: a settings file that does not load is not reported at start; the manual says it is

`internal/ui/ui.go:471` (`if set, err := deps.LoadSettings(); err == nil`,
nothing on the error path), `cmd/pagezero/main.go:117` (language),
`internal/ui/hardware.go:66-71` (snapshot reload falls back to
`settings.Default()` silently), `internal/ui/music.go:288-298`
(`loadSettingsFile`, used by the Settings dialog).

The manual (`docs/manual.md:1121-1124`) says that a wrong value "makes the
whole file invalid and the program says which key". The program says it only
when a build or a run reads the settings (`status_settings_error`,
`internal/ui/commands.go:476-479`). At start, the theme, the language, the
editor toggles and the trusted folders are the defaults with no message. The
Settings dialog shows the defaults as if they were the file's values, and
each toggle answers "Saved.". This breaks ux-principles 3.1 and 2.5 (name the
thing and the next step). It also hides R65E-B1.

Fix: when the first load fails, show one sticky error toast, "settings.toml
cannot be read: <first line>. Open it to fix the line.", with an action that
opens the file (the existing `settingsOpenFile`). Show the same text as the
note of the Settings dialog while the file is unreadable, and say "Not saved:
the settings file has an error" instead of "Saved." for writes into a file
that does not parse.

### R65E-P2: a panic in any background job says "The project package job failed."

`internal/ui/project_pack.go:29-50` (`s.bg`).

`s.bg` is the shared background helper, with 31 callers (the settings
dialog load, trust, language, music, local history, gametests, xray, the
toml follow, the settings writer and more). Its recover sends
`status_pack_failed`, "The project package job failed.", whatever the job
was. The panic value and stack are dropped: they reach neither `crash.log`
nor the Output panel. For the Settings dialog (`settingsReload`,
`settings_dialog.go:271-286`), `st.loaded` then stays false and every value
row answers "Settings are still loading." until the dialog is reopened.

Fix: give `bg` a generic text ("A background task failed; details are in
the Output panel.") or a per-caller label. Write the panic and its
`debug.Stack()` to the Output panel and append it to `crash.log`. Let a
caller pass an `onPanic` so the Settings dialog can show an error note and
not stay "loading".

### R65E-P3: Polish (and English) counts without plural forms

`internal/i18n/locales/pl.toml` and `en.toml`. About 50 Polish messages put
`{{.N}}` (or `.Count`, `.Files`, `.Lines`) before a fixed genitive plural
noun and have no `_one`/`_few`/`_many` group. Examples where N really is 1
or 2 to 4:

- `lint_done` (`internal/ui/toollint.go:101`): "1 hints" / "1 podpowiedzi";
- `problems_more` (`internal/ui/panel.go:223`): "2 problemów";
- `status_pack_imported` and `status_pack_exported`
  (`project_pack.go:324`): "1 files" / "1 plików", "3 plików";
- `tbl_clipped`: "1 values did not fit";
- `disk_rel_created`: "2 rekordów";
- `disk_imported_some`, `sid_hv_count` and `sfx_frames`: the same kind.

This breaks ux-principles 2.2. Fix: turn each into a plural group through
`pluralWith`, and add a locale test that flags `{{.N}} <noun>` outside a
plural group, with an allow-list for the "N z M" and "N s" constructions.
The list of the 50 candidates comes from a scan of `pl.toml` for
`{{.(N|Count|Files|Lines|Done|Total)}} <lower-case word>` outside groups.
Some are fine, because N is fixed or the text reads "N of M".

### R65E-P4: closing the Encyclopedia deletes the folder of a run that is still building or starting

`internal/ui/encwin.go:178-191` (`closeEncyclopedia`, `cleanEncRunDir`),
`:659-697` (`encRunStep`).

"Run" extracts the step into a temporary folder and starts an asynchronous
job (`s.ctl.Start`). Closing the Encyclopedia (Escape) calls
`cleanEncRunDir` at once. A second Run removes the previous folder too
(line 692). The job may still be building, or VICE may still be starting and
not yet have read the `.prg`. The run then fails with a missing-file error
that names a temporary path, or VICE shows "cannot autostart". Problems
entries and stop locations point to a folder that is gone. This is a trace,
not probed: it needs VICE.

Fix: remove the folder only when the controller is idle (keep a list of
folders to remove, and remove them in `poll` once the job has ended), and at
exit as now.

### R65E-P5: the session file has no size cap on save, but a file over 4 MB is refused on load

`internal/ide/session.go:600-632` (`SaveSession`), `:388-408` (`LoadSession`,
`MaxSessionSize = 4 << 20`).

The per-item caps allow a session far above 4 MB: 24 workspaces, 64 tabs
each, 2000 folds per tab, and 2000 breakpoints with conditions and log
messages of up to 1000 bytes. `MarshalIndent` puts every fold number on its
own indented line, about 10 bytes each. `SaveSession` writes whatever
results. At the next start `LoadSession` refuses it, `ui.go` keeps an empty
session without a message, and the next save overwrites the file. All open
tabs, bookmarks, breakpoints, hidden hints and the "don't ask" answers are
lost. This is rare, but the loss is silent and total.

Fix: write compact JSON (`json.Marshal`). In `SaveSession`, drop the oldest
workspaces (by `Updated`) until the data fits under `MaxSessionSize`. Add a
test that fills the caps and checks that the saved file loads.

### R65E-P6: crash.log is never mentioned in the window, and two running copies share it

`internal/crashlog/crashlog.go:25-60`; no reference in `internal/ui` or
`internal/ide`.

The manual (`docs/manual.md:8011`) tells the user that a crash leaves its
stack in `crash.log`. The window never says, at the next start, that the
last run crashed and where the log is, so the log is found only by someone
who has read that paragraph. When two copies of PageZero run, the first one
to exit cleanly sees an empty file and removes it while the second still has
it open as its crash output. On macOS and Linux, a crash of the second copy
then goes into a deleted file and is lost.

Fix: at start, when `crash.log` exists and is not empty, show one info toast
("PageZero closed unexpectedly last time. The details are in crash.log.")
with a "Show" action that opens the file. Remove the file on a clean exit
only when it was created by this process and is still empty, and use a
per-process file name (`crash-<pid>.log`, merged at the next start) so that
two copies do not share it.

## Remarks

- R65E-R1: the IDE window does not remember its size, position or maximized
  state (`internal/ui/ui.go:587` always uses `windowWidthDp` and
  `windowHeightDp`). The VICE window is remembered (`vice-window.json`).
  This is a missing feature, not a bug. It is the owner's call whether to
  add it.
- R65E-R2: a disabled palette command is reported by concatenation,
  `it.title + ": " + it.reason` (`internal/ui/palette.go:247`). ux-principles
  2.1 asks for one template with named fields.
- R65E-R3: after `setTableKey` edits a CRLF file, the edited line ends in LF
  and the other lines keep CRLF, so the line endings are mixed. TOML accepts
  this, but the file shows as mixed in an editor. Keep the file's line ending
  for the new line.
- R65E-R4: `settingsOpenFile` (`internal/ui/settings_dialog.go:687-704`)
  calls `os.Stat`, `MkdirAll` and `WriteFile` on the UI thread (ux-principles
  3.2). It also creates an empty file on any `Stat` error, not only on a
  missing file.

## Checked and found sound

- New Project: `templates.ValidateName` (separators, edge dots and spaces,
  Windows device names) and `CreateWith` (only an empty or new folder, `O_EXCL`
  writes, `Inside` checks, undo on failure). `@NAME@` is substituted only
  into `name = "..."` in `pagezero.toml`, with a name that cannot hold a
  quote.
- Opening a missing or unavailable folder from the recent list, and the last
  session folder at start (`shell.go:984-1020`, `ui.go:557-561`).
- Trusted folders: canonical paths, case folding, prefix siblings, refusal
  of disk roots, and refusal to edit an unparsable file (`trust.go`).
- i18n: the EN and PL key sets match, and the placeholders match apart from
  the `_one` forms of plural groups, which Polish needs.
- Settings writes are queued in order, survive a panic, and are flushed on
  close (`settings_writer.go`).
- The encyclopedia step extraction (`encyclopedia/extract.go`): no overwrite,
  no escape from the folder, undo on failure.
- No update check and no URL opening: nothing goes to the network.

## Not covered (the audit was stopped)

- The Settings dialog, category by category: each row's key, its disabled
  reason, both locales, narrow layouts.
- The command palette modes beyond Files and Commands (Symbols, Line,
  Address, Refs) and the MRU ranking.
- The in-window and native macOS menus: shown keys against real bindings,
  the state updates (only read, not probed; `nativemenu_test.go` is large).
- Themes and fonts: the contrast tests in `internal/theme` were not rerun or
  reviewed.
- The manual viewer, F1 help, tutorials and the example library; the
  Encyclopedia beyond Run and Open step.
- Welcome and empty states, and toasts beyond `notify` and the caps (a
  progress toast can be dropped by the 12-toast cap; not probed).
- Startup with an unreadable (permission denied) settings, keymap or session
  file. Startup cost.
- Migration between versions: the session `Version` check resets the whole
  session on a mismatch; the effect on a downgrade was not traced.
- Docs against code, beyond the two mismatches above (manual 3.4 settings,
  `crash.log`).
