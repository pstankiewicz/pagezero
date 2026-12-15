# Audit 10, area A (onboarding, projects, settings, Tools, explorer/tabs, editing, find/rename, help, encyclopedia, themes/language, palette, hints, folding)

Tree: main e7364920 (branch f22-audit-a), read-only. Paths repo-relative.
Tests run: `go test ./internal/i18n ./internal/ide ./internal/tutorial ./internal/editor/...` ok (vim 68 s); `go test ./internal/ui -run 'Settings|Start|Trash|Recent|Rename|Palette|Explorer|Fold|Tab|Enc|MRU|RawErr|Tools|XT|Find|Hint|Delete|Toml|Audit9'` ok (34 s, no flake). With PZ_SHOTS (synthetic data, temp dir outside the repo): `TestTabSwitcher|TestUXRestShots|TestUXAudit|Shots` ok, 550 PNG. Viewed: dark-pl-encyclopedia-800, light-en-encyclopedia-1280, dark-pl-menubar600, dark-en-900-settings, dark-pl-900-tools, dark-pl-hint-800. Limited budget: most shots not viewed. No VICE.

## Key findings (read first)

- Audit 9 area A: the PROBLEM and both PROPOSALs are Fixed. Regressed: 0. Not fixed: 0. Neighbouring behaviour (Encyclopedia wheel scroll and scroll bar, info columns auto-hide) works and has tests.
- Totals of this audit: BUG 0, PROBLEM 0, PROPOSAL 4.
- PROPOSAL 1 (S): Polish multi-delete wording. The label for a multiple selection is `explorer_items = "elementy: {{.Count}}"` (`internal/i18n/locales/pl.toml:528`), and it is pasted into sentences as `{{.Name}}`. Results: "Usunąć elementy: 3 na stałe?" (:530), "Przywrócono elementy: 3" (:536), "Cofnij usunięcie: elementy: 3" (:2326, double colon). Fix: make the label a noun phrase that fits every sentence, such as "zaznaczone (3)" ("Usunięto zaznaczone (3)", "Cofnij usunięcie: zaznaczone (3)"), or add Polish plural forms for "element" and use "3 elementy / 5 elementów".
- PROPOSAL 2 (S): the 40-character floor for the info columns is low. In `pagezero-dark-pl-hint-800.png` (800 px, explorer open) the info columns are still on and show nothing for that row, yet the text area is about 41 characters wide, so `;` comments and `!byte` lines are cut. `minCodeCh = 40` (`internal/editor/view/info.go:43`). Fix: raise it to about 60 (a typical commented asm line), so the columns hide at 800 px with the explorer open. The Settings row "Address and cycles in the gutter" (`en.toml:2244`) also gives no sign that the columns are hidden on purpose when narrow; the manual says it (`docs/manual.md:551`) but the row does not. Optional: add "(hidden when the window is narrow)" to the row hint.
- PROPOSAL 3 (S): the explorer paragraph of `docs/manual.md:2462-2466` is one very long run of text, and it says the same thing twice: "`Edit > Undo Delete` lists the last ten deletes, newest first" and later "`Edit > Undo Delete` does the same for the last ten deletes, newest first". Fix: drop the second sentence and split the paragraph into a short list (trash, Undo, unsaved tabs, multi-select, Windows notes).
- PROPOSAL 4 (S): the Undo Delete list label for a multi-item delete is "3 items (src)" or "elementy: 3 (src)" (`internal/ui/explorer_undolist.go:19-28`, entry name from `internal/ui/explorer.go:893`). The folder is that of the first item only, so the label is wrong when the items came from different folders. Fix: for an entry with more than one folder (`len(e.dirs) > 1`) skip the folder suffix, or write "(several folders)".

## Re-check of docs/audit/audit9-area-a.md

- PROBLEM 1 Encyclopedia result list: no wheel scroll, no scroll bar: Fixed. `internal/ui/encwin.go:843-851` registers `pointer.Scroll` on the list rect and moves `listTop` with a remainder (`listAcc`); `fitList` (`encwin.go:244-255`) follows the selection only when `w.sel != w.listSeen` and clamps the offset; `refilter` resets `listSeen` (so a new search fits again); the thin scroll bar is drawn when rows exceed the view (`encwin.go:871-879`). Shots 800 (pl) and 1280 (en light) show the bar and 9 and 11 rows. Test `internal/ui/encwin_test.go` (+30 lines) passes. Manual updated (`docs/manual.md:~1205`). Small edge, not counted: after a panel resize the selection can be out of view until it moves.
- PROPOSAL 1 info columns hide when narrow: Fixed. `internal/editor/view/info.go:43-52` (`minCodeCh`, `infoFits`) and `internal/editor/view/view.go:683-693` (`infoOff`, gutter shrinks, `visCols` computed after). `infonarrow_test.go` passes. Shot menubar600: gutter shows line numbers only, code gets the room; 1280 shows "12 bytes" as before. Setting is untouched. See PROPOSAL 2 above about the threshold.
- PROPOSAL 2 Polish "zatrzymaj" vs "wstrzymaj" for Pause: Fixed. `pl.toml:2639` ("Najpierw wstrzymaj program"), `:3939`, `:4022` ("Wstrzymaj go"). Also `status_debug_stopped_plain` now "wstrzymano" in both locales (`pl.toml:90`, `en.toml:90` "paused"). Remaining "Zatrzymaj" strings (`cmd_stop`, `dbgbar_stop`, `tb_machine_busy`) mean Stop, not Pause: correct.
- Audit 8 leftovers: still fine (Tools note, Encyclopedia ellipsis and panel height verified again in the shots: "Przerwania rastra: pod…", about 13 article lines at 800x600).

## New items

PROPOSAL 1 to 4: see Key findings.

Also seen, not counted (behaving as intended): multiple selection delete (`internal/ui/explorer.go:516-720`): one question with count and first 6 names, nested selections dropped, one grouped Undo (`groupUndo`), `Enter` no longer confirms when changes are lost for good (`def: !lost`), tabs of every kind reopen on Undo. The "Open pagezero.toml" toast now jumps to the key named by a validation issue (`internal/ui/tomlguard.go:122-160`, one linear pass over lines, input capped at 1 MiB). Disabled dock buttons carry their reason in the accessible name (`internal/ui/dockbtn.go:83-90`) and the profiler shows the reason as text (`internal/ui/profile.go:311-316`). Ellipsis "…" is now used consistently in en and pl strings.

## Checked, no issue

- i18n sync (en/pl), Polish checks and tutorial menu-name guard: pass.
- Encyclopedia list: wheel remainder is consumed on each event, so no drift at the ends; the scroll zone does not steal the article's wheel (separate rect); the bar thumb has a 16 dp minimum.
- Info columns: `infoOff` is reset each layout, so widening the window brings them back (tested both ways); no code reads `infoW()` before the layout decides.
- Settings dialog (en 900): sections, hint line and Close fit; Tools window (pl 900): filter, required/other sections, licence and key line, actions readable.
- Hint toast (pl 800): readable, buttons clear.
- Menu bar at 600 px: "…" overflow button present.
- `tomlFieldLine` stays linear and needs no regex; Windows CRLF is trimmed (`TrimSuffix "\r"`).
