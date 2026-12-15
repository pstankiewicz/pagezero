# Audit 9, area C (graphics, SID/music, disk/tape, Git, tools, Lua, machine selector, TOML errors, Undo Delete, Recycle Bin, raw error guard)

Worktree, branch f21-audit-c at main a5124977 (after the audit 8 fixes and the 1.4.0 prep). Read-only (git status clean before the report).
Diff deae5e10..a5124977 (41 files) read for the area.
Tests run, all green: `go test ./internal/ui/... ./internal/ide ./internal/project ./internal/gitrepo ./internal/tools ./internal/i18n ./internal/music`.
`GOOS=windows go vet ./internal/ide ./internal/ui` clean. Screenshot tests run with PZ_SHOTS into a temp dir (own window, synthetic data, EN and PL);
looked at c64-en/pl-900-tiles, c64-pl-1280-tiles, c64-pl-1280-import, c64-pl-900-sid-playing, sid-6-error, sid-7-narrow, disk-3-polish,
pagezero-dark-pl-git, pagezero-dark-pl-selector, pagezero-dark-pl-tools, pagezero-dark-pl-confirm-unsaved-800. VICE not started.
Windows items are by reading only: "unverified".

## Key findings (read first)

Totals of this audit: BUG 0, PROBLEM 3, PROPOSAL 8.

- All BUG, PROBLEM and PROPOSAL items of audit 8 area C are Fixed, except PROBLEM-3 (tile usage line, Partly) and PROPOSAL-1 (Partly). No regression found.
- PROBLEM-1 (both OS, wrong selection semantics): Shift or Ctrl/Cmd click selects several explorer rows (`e.multi`, explorer_disk.go:334-366), but
  Delete (explorer.go:485-488) and the context menu (explorer.go:756) act on `e.sel` only. With five rows highlighted, Delete asks about and
  deletes one file (the last clicked), and the other four stay highlighted. Fix: when `len(e.multi) > 1` and the row is in it, delete all
  (one modal naming the count, dirty check over every path, one Undo Delete entry per item or one grouped entry), or at least refuse with a status
  ("Select one item to delete"). Effort M (S for the refusal).
- PROBLEM-2 (both OS, PL and EN): the import-picture dialog still shows raw Go decoder text. gfx_import.go:266-270 stores the error of
  `convert.Decode`, :1001 draws `s.osErrText(d.loadErr)`, and `osErrText` returns `err.Error()` for anything that is not a file error. A text file or a
  damaged PNG gives "convert: unrecognised or damaged image: image: unknown format"; a big picture gives "convert: image 8000x6000 exceeds the limit
  (...)" (internal/gfx/convert/decode.go:53-90). English with a package prefix in a Polish dialog. Fix: sentinel errors in `convert`
  (ErrFormat, ErrTooBig with the limits, ErrEmpty) and keyed messages `gfx_import_err_format`, `gfx_import_err_big`. Effort S-M.
- PROBLEM-3 (low, doc and behaviour differ): Undo Delete reopens only text tabs. `openPathsUnder` (explorer.go:660-672) loops over `s.docs`, so a picture,
  disk or hex tab that was open (even a clean one) is not reopened after Undo, while docs/manual.md:2463 says "Undo also reopens the tabs the delete
  closed". Fix: build `open` from `s.groups()` tabs with `t.path()` (as `dirtyPathsUnder` now does) and reopen with `s.openPath`. Effort S.
- Windows: the audit 8 freeze risk (`findRecycleAnyDrive` reading every drive) is fixed by reading: only DRIVE_FIXED drives are listed.

## Re-check of audit 8 area C

- BUG-1 unsaved graphics, disk and hex tabs not warned on delete: Fixed. `dirtyPathsUnder` (explorer.go:583-604) walks `s.groups()` tabs with
  `t.path()` and `t.modified()`, deduplicated by `PathKey`. The modal adds `explorer_delete_unsaved_lost` when a dirty path has no text doc
  (explorer.go:558-563); "don't ask" is ignored while anything is dirty (explorer.go:541, 547). Tests: trash_fix_test.go:144 (disk tab, folder), :54.
  Residual: PROBLEM-3 above (tabs not reopened), PROPOSAL-1 (default button).
- PROBLEM-1 `findRecycleAnyDrive` blocks on slow drives: Fixed by reading (unverified on Windows). trash_windows.go:139-168: `fixedDrives()` uses
  GetLogicalDrives and GetDriveTypeW == 3, which does not touch the media; network, removable and optical drives are skipped. Still on the click handler,
  but only local fixed drives are read, each limited to 64 recent `$I` files.
- PROBLEM-2 raw OS text in import dialog and music: Fixed for the OS text. gfx_import.go:1001, music.go:791 and :1134 now go through `s.osErrText`; the three
  allowlist lines are gone from rawerr_test.go. Residual: decoder text (PROBLEM-2 above); music.go:1134 and `osErrText` (errtext.go:50) still print
  `err.Error()` for non-file errors, which is by design for parser texts.
- PROBLEM-3 tile/map usage line clipped at 900 px: Partly fixed. The usage line is now `In use: {{.B}} B, chars, tiles` (en.toml:3648) and clipped with `textW`
  (tiles.go:464, widgets.go:89-107). The bytes figure is visible, but at 900 px the tile count is still cut: EN "In use: 1304 B, 84/84 chars, 77/…", PL
  "Użyte: 1304 B, znaki 84/84, ka…" (shots c64-en-900-tiles, c64-pl-900-tiles). At 1280 it fits. Cosmetic now: PROPOSAL-4.
- PROBLEM-4 Polish disk shot used the English menu: Fixed. disk_shot_test.go:68 uses `applyLanguage(pl)`; disk-3-polish shows the Polish menu bar (Plik, Edycja,
  Budowanie...) and a two-row toolbar without clipping.
- PROBLEM-5 PL plural in `explorer_delete_unsaved`: Fixed. pl.toml:525 is now "otwarte pliki z niezapisanymi zmianami: {{.Count}} (np. X)", and the Undo
  promise says "Jeśli system pozwala na Cofnij usunięcie, przywróci ono pliki tekstowe ze zmianami". The wording is a little heavy ("na Cofnij usunięcie") but correct.
- PROBLEM-6 `askIsShownOrQueued` dedupes by label only: Fixed. gfx.go:608-625 also compares the button labels; a full queue now refuses the new question and says
  so (`ask_overflow_ignored`, gfx.go:589-598). Test audit8b_test.go:62, :77.
- PROPOSAL-1 "Deleted X permanently": Partly. `finishDelete(..., permanent)` (explorer.go:705-716) says "Deleted X permanently" after the user answered the
  app's own "trash not available" question (test trash_fix_test.go:176). Not covered: Windows after Yes to the shell's nuke warning and the
  "moved but not found in the bin" case (trash_windows.go:71-90 returns `nil, nil`), where undo is nil, no toast is shown, and the status is the plain
  "Deleted X". Kept as PROPOSAL-2.
- PROPOSAL-2 toast "Open pagezero.toml" only for TOML errors: Fixed. commands.go:189 `isTomlErr` (tomlguard.go:132-136); test prjmsg_test.go:140.

## New PROBLEMs

- PROBLEM-1 Delete ignores the multi-selection: see Key findings. explorer.go:485-488 (key), explorer.go:756 (context menu); `e.multi` is set in
  explorer_disk.go:334-366 and read only by drag and drop (explorer_disk.go:378-386). Severity medium (the user sees N rows selected, N-1 survive and the
  modal names one file; no data lost beyond what the modal says). Effort M.
- PROBLEM-2 Raw decoder text in the import dialog: see Key findings. Effort S-M.
- PROBLEM-3 Undo Delete does not reopen picture, disk or hex tabs: see Key findings. Effort S.

## PROPOSALs

- PROPOSAL-1 Delete modal with lost changes: the default button is still "Move to the trash" (explorer.go:546 `def: true`) even when the modal says the changes
  of a picture, disk or hex tab are lost. Enter confirms the loss. Make Cancel the default when the lost line is shown, or offer "Save and move to the trash"
  for those tabs (`t.save` exists for all kinds). Effort S.
- PROPOSAL-2 (carried over) Windows after the shell nuke warning, and "not found in the bin": say "Deleted X, no Undo" when `undo == nil && err == nil`
  (explorer.go:527-532, `trashToast` returns silently at explorer.go:703). Today the user sees "Deleted X" and finds no Undo. Effort S.
- PROPOSAL-3 Edit > Undo Delete of... lists only the item name (explorer_undolist.go:9). Two deletes of `main.asm` from different folders look the same. Add the
  folder (`e.dir` relative to the project) as a second column or "main.asm (src)". Effort S.
- PROPOSAL-4 Tile/map editor at 900 px: the usage line still loses the tile count (see re-check) and the live hint `gfx_live_tiles_hint` (tiles.go:1508-1510) is
  cut in Polish ("...Mapa nie jest wy…" in c64-pl-900-tiles), dropping "the map is not sent". Wrap the line, or shorten ("Znaki: adres; kolory: RAM kolorów + nr znaku;
  mapa nie jest wysyłana."). Effort S.
- PROPOSAL-5 Polish Git terms are mixed in one panel (pagezero-dark-pl-git): tab "Stash" but button "Usuń schowek…" (pl.toml:2782, 2887); "Scal…" (pl.toml:2888) against "Merge"
  in the pull dialog (pl.toml:2829); "Amend: wył." (pl.toml:2790) is a loanword with a short Polish form ("Popraw: wył."). Pick one form each. Effort S.
- PROPOSAL-6 Three-dot ASCII "..." in 23 UI strings (en.toml:243, 246, 336, 1503, ..., 2320 `menu_undo_delete_list`) where the rest of the UI uses "…". Replace with "…". Effort S.
- PROPOSAL-7 macOS and Linux trash (trash_unix.go:60-64, 88-91): every failure of `os.Rename` becomes `ErrNoTrash`, i.e. "The trash is not available here. Delete permanently?".
  A project on an external drive (another file system) asks this for every delete, and a read-only parent folder gets it too, then fails with a permission error.
  Use the volume's own trash (macOS `<vol>/.Trashes/<uid>`, XDG `<mount>/.Trash-<uid>`), and map EACCES/EPERM to `ErrInUse` or a permission error instead. Effort M.
- PROPOSAL-8 A validation error of pagezero.toml (not a syntax error) opens the file at line 1: `tomlErrPos` (tomlguard.go:114-127) knows a line only for `prj_syntax`.
  For an issue with a `Field` like `targets[0].output`, jump to the table or key. Effort M, low value.

## Checked and fine

- Machine selector (machine_sel.go): items greyed by `machineChoice`, a busy note at the top, TOML refusal through `tomlFailed` with the toast; PL menu shows "Maszyna", "Uruchamiaj na", "Narzędzia i emulatory…".
- Tools dialog (xtools.go): the scan note now sits at the right, after 400 ms (test f20a_test.go:54); "Klucz w pliku ustawień" in PL; list, filter and actions fit at 1280.
- Lua scripts (scripts.go:403-470): output goes to Problems, a document changed during the run gets `script_doc_changed`, failures name the Problems panel. No finding.
- Git panel (PL 1280): Fetch, Pull, Push and Odśwież in one row; destructive actions (discard, drop stash, delete branch or tag, abort, rebase, submodule remove) all confirm with a danger button and Cancel as default.
- Disk tab (PL): toolbar wraps to two rows, keys line and sizes fit. Delete of an image entry has no modal but Cofnij exists (diskcmd.go:321-343).
- SID player (PL 900, EN 1280): panels fit, the error for a non-SID file shows in the player bar and the status bar (sid-6-error); register column is cut at the window bottom at 900 px, scrolling by design.
- Raw error guard: rawerr_test.go keys by site text; no new sites in the diff.
- Undo Delete stack: `undoRetryable` keeps the entry for ErrExists, ErrPermission and ErrInUse; text restore still works (trash_fix_test.go:80).
- Windows by reading: `ErrCancelled` only returned from the trash path; `fixedDrives` lazy-loads kernel32 and handles a zero mask; `GOOS=windows go vet` is clean.
