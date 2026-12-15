# Audit 7, area A (onboarding, projects, settings, Tools, explorer/tabs, editing, find/rename, help, encyclopedia, themes/language, palette, hints, folding)

Tree: main f459ce6f, detached worktree audit7, read-only. Paths are repo-relative.
Tests run (all ok): `go test ./internal/i18n ./internal/tutorial ./internal/ide ./internal/extools`; `go test ./internal/ui -run 'Settings|Start|Trash|Recent|Rename|Palette|Explorer|Fold|Tab|Encyc|Enc|MRU|RawErr'`; with PZ_SHOTS (pagezero-dark and nord, en and pl, synthetic data): `TestUXRestShots|TestUXBarShots|TestUXAudit|TestUXMsgShots`. Images looked at: pagezero-dark-pl-1280-tools.png, pagezero-dark-pl-1280-settings.png. Scratch: scratchpad/audit7/a/ (332 PNG). No shot test covers the new Ctrl+Tab overlay (see PROBLEM 2). No VICE started. Limited tool budget: the 300+ other shots were not all viewed.

## Key findings (read first)

- Audit 6 area A: all 5 PROBLEMs fixed (4 fully, 1 partly) and 2 of 3 PROPOSALs fixed. Regressed: 0.
- Totals of this audit: BUG 0, PROBLEM 4, PROPOSAL 4.
- PROBLEM 1 (S): Polish has a third spelling of the word sprite. The "duszek" strings are gone (0 left), but `internal/i18n/locales/pl.toml:3424,3511,3512` now say "sprajta/sprajty" while the rest says "sprite'a/sprite'y". The owner decision is: keep "sprite". Fix: change these 3 lines to "sprite'a" / "sprite'y".
- PROBLEM 2 (S): the new Ctrl+Tab overlay (`internal/ui/tabswitch.go`) has logic tests (`internal/ui/tab_mru_test.go`) but no screenshot test, so nobody has seen it drawn (EN/PL, narrow window, 8+ tabs, long titles, modified dot). Fix: add one shot to `uxrest_shot_test.go`.
- PROBLEM 3 (S): accusative of "sprite" is written as an animate form ("sprite'a") in 8 places where the noun is inanimate: strict Polish wants accusative = nominative ("Inicjuje sprite", "Usuwa sprite"). Lines in the list below. Genitive uses ("Bit sprite'a", "bez sprite'a") are right. Fix: edit the 8 strings. See the language section.
- PROBLEM 4 (S): Tools window pl still shows "(sprawdzam...)" in the title and "sprawdzam..." on every row while the scan runs (shot `pagezero-dark-pl-1280-tools.png`). Audit 6 PROPOSAL 3 not done. Fix: show the last known state or a spinner glyph, and keep rows without the word until the first result.
- All raw OS error sites of audit 6 PROBLEM 2 are now wrapped (`osErrText`), and `internal/ui/rawerr_test.go` guards `.Error()` and `"Err": err` uses. The ROM name is translated (`xt_name_vice_roms`, `internal/i18n/locales/pl.toml:3766`).

## Re-check of docs/audit/audit6-area-a.md

PROBLEMs
- 1 BASIC rename refusals only in the status bar: Fixed. `internal/ui/rename.go` `refuseRename` (about line 295 on): refusal of the typed name reopens the New-name strip with the reason under the field and the name kept (`s.ask` + `gfx.ask.hint`); other refusals are a `toastWarning` with the "Replace in Files" action for dialect and sigchars; `renameUnsupported` also uses a toast with action. Test `rename_test.go` extended. This also fixes PROPOSAL 2.
- 2 Raw OS errors in the Polish UI: Fixed. `findfiles.go`, `filedrop.go`, `language.go`, `guide.go`, `gitmarks.go`, `noproject.go`, `newproject.go`, `settings_dialog.go` now use `s.osErrText(err)`. Guard: `internal/ui/rawerr_test.go` (`rawErrorUses`, `rawErrorArgUses`). Not re-checked each site in `gfx.go`, `memmap.go`, `exwin.go`, `encwin.go`: the guard test passes, which counts bare uses per file.
- 3 Ctrl+Tab without visual switcher: Fixed. `internal/ui/tabswitch.go`: overlay of up to 8 recent tabs, shown after 250 ms or from the second press, Enter or Ctrl release keeps, Escape returns, timer fallback `mruWalkWindow` when the window never reports Ctrl; manual `docs/manual.md:2476`. New problem: no shot (PROBLEM 2 above).
- 4 "C64 ROMs (from VICE)" in English: Fixed (`xt_name_vice_roms`, shot shows "ROM-y C64 (z VICE)").
- 5 "duszek" vs "sprite": Fixed for "duszek" (0 hits in `internal/`), but "sprajt" appeared: PROBLEM 1 above.

PROPOSALs
- 1 Fold All Comments chord in menu/manual: not rechecked (low value); carried over as note.
- 2 Keep the rename dialog open on a hard refusal: Fixed (see PROBLEM 1 above).
- 3 Tools window "checking" wall: Not fixed (PROBLEM 4 above).

## New items

PROBLEM 1 (S). "sprajt" forms. `internal/i18n/locales/pl.toml:3424` `calc_sprite` ("wskaźnik sprajta"), `:3511` `hexgfx_sprites` ("obraz: sprajty (F2)"), `:3512` `hexgfx_sprites_mc`. Fix: "wskaźnik sprite'a", "obraz: sprite'y (F2)", "obraz: sprite'y wielokolorowe (F2)".

PROBLEM 2 (S). No screenshot of the Ctrl+Tab overlay. Fix: a shot test with 10 tabs, one modified, a long name, at 1280 and 600 px, en and pl. Also add a test that Escape and Enter are not swallowed when no walk is under way (the filters in `mruKeyFilters` are registered only while `mruSw.on`; ok by reading, but untested).

PROBLEM 3 (S). Polish inflection of "sprite" (native-level read). Correct and fine: genitive "sprite'a/sprite'ów" (Bit sprite'a, Zestaw sprite'ów, wskaźników sprite'ów), nominative plural "sprite'y", locative "w sprite'ach", instrumental "ze sprite'em / sprite'ami" (`basic_kw_detect`, `basic_kw_check`). Ungrammatical or colloquial (accusative of an inanimate noun written as animate), all in `internal/i18n/locales/pl.toml`:
  - `:1271` "Pokazuje sprite'a (MOB)" -> "Pokazuje sprite (MOB)"
  - `:1273` "Inicjuje sprite'a" -> "Inicjuje sprite"
  - `:1332` "Przesuwa sprite'a (MOB) widocznego" -> "Przesuwa sprite (MOB) widoczny"
  - `:1337` "Usuwa sprite'a (MOB) z ekranu" -> "Usuwa sprite (MOB) z ekranu"
  - `:1355-1357` area, `basic_kw_mob` (TSB) "usuwa sprite'a" -> "usuwa sprite"
  - `basic_kw_mobcol` "ustawia kolor sprite'a" is genitive and fine.
  - `:2533` "Nakładka idzie na sprite'a wielokolorowego" -> "Nakładka idzie na sprite wielokolorowy"
  - `:3340` "jeden zapis na sprite'a" -> "jeden zapis na sprite"
  Also check the same pattern in the manual and `docs/spec-pl.md` (spec-pl still holds "duszek/sprajt" forms; it is the Polish original, so only report). One more oddity: `gfx_mux_place` "{{.N}}: sprite {{.Sprite}} na Y {{.Y}}" is fine; `gfx_mux_line` "{{.Sprites}} sprite'ów" is wrong for 1..4 only if the number is small: Polish needs "2 sprite'y", "5 sprite'ów" (plural by number). `internal/i18n/locales/pl.toml` `gfx_mux_line`, `gfx_mux_summary` ("najwyżej {{.Max}} sprite'ów w linii", "{{.Over}} przedziałów") and `gfx_import_sheet_result` use the genitive plural for every N: values 2-4 (and 22-24) should be "sprite'y". Fix: reword with a colon ("Sprite'y w linii: {{.N}}") or use the plural helper if i18n has one. Effort S.

PROBLEM 4 (S). See Key findings (Tools "sprawdzam..." wall).

PROPOSAL 1 (S). Tools detail pane shows an internal key as text: "Ustawienie: vice.c64" (`pagezero-dark-pl-1280-tools.png`). A user does not know it is the settings key. Fix: say "Ustawienie w pagezero.toml: vice.c64" or label "Klucz ustawienia" and let it be copied.

PROPOSAL 2 (S). `Edit > Undo Delete` (`internal/ide/commands.go:355`, `internal/ui/menu.go:411`) has no key. Normal for a rare command, but the palette is the only quick route besides the toast. Fine: only note. The stack is in memory (10 items), so after a restart the item is only in the OS trash; the manual (`docs/manual.md:2462`) should say so in one sentence. Effort S.

PROPOSAL 3 (S). Settings dialog hint line (pl shot): "Enter, spacja lub dwuklik zmienia wartość; strzałki w lewo i w prawo przełączają." Reads well. Settings row "Ogranicz animacje: jak w systemie (tak)": the "(tak)" in parentheses is cryptic; say "jak w systemie (włączone)" to match the other rows ("włączony/wyłączony"). Also "włączony" for a feature (Tryb Vim, Minimapa) is fine, but "Ogranicz animacje" uses "tak". Mixed on/yes wording: one S edit.

PROPOSAL 4 (S). Overlay discoverability: the switcher is shown only while Ctrl is held; the Tab right-click menu and View menu could list `Next Recent Tab` with the Ctrl+Tab key (done in the keymap; not verified in the menu because no shot). Check in the PROBLEM 2 shot.

## Checked, no issue

- Tests pass: i18n sync (en and pl), keymap collisions in both presets, tutorial menu names guard.
- Polish UI of Settings (Wygląd, Edytor, Język, Motyw) and Tools (Wymagane przez ten projekt, Pozostałe narzędzia, buttons Zainstaluj przez Homebrew, Wskaż..., Otwórz stronę, Sprawdź ponownie) reads well; "Narzędzia i emulatory" matches the menu "Narzędzia".
- `Undo Delete` titles are translated and carry the name ("Cofnij usunięcie: {{.Name}}", `pl.toml:2314-2315`).
- Language switch while debugging now re-describes the debug status (`internal/ui/language.go`).
