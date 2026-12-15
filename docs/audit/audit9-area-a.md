# Audit 9, area A (onboarding, projects, settings, Tools, explorer/tabs, editing, find/rename, help, encyclopedia, themes/language, palette, hints, folding)

Tree: main a5124977 (branch f21-audit-a), read-only. Paths repo-relative.
Tests run: `go test ./internal/i18n ./internal/ide ./internal/tutorial` ok; `go test ./internal/ui -run 'Settings|Start|Trash|Recent|Rename|Palette|Explorer|Fold|Tab|Enc|MRU|RawErr|Tools|XT|Find|Hint'` ok (37 s, no flake). With PZ_SHOTS (synthetic data, temp dir outside the repo): `TestTabSwitcher|TestUXRestShots|TestUXAudit|Shots` ok, 550 PNG. Viewed: dark-pl-encyclopedia-800, dark-pl-900-tools, dark-pl-noproject (1280), light-en-noproject (1280), dark-pl-confirm-delete-800, dark-pl-menubar600, light-en-help-800, dark-en-hint-800. Limited budget: most shots not viewed. No VICE.

## Key findings (read first)

- Audit 8 area A: all 3 PROBLEMs and the 2 PROPOSALs that were fixable are Fixed (3 PROBLEM Fixed, PROPOSAL 1, 2, 3 Fixed). Regressed: 0. Not fixed: 0.
- Totals of this audit: BUG 0, PROBLEM 1, PROPOSAL 2.
- PROBLEM 1 (S): the Encyclopedia result list cannot be scrolled with the mouse wheel and has no scrollbar or count (`internal/ui/encwin.go:~815-835`). The rows register only `pointer.Press`; the first visible row follows the keyboard selection (`first = w.sel - per + 1`). At 800x600 about 9 rows fit, so a mouse user sees only the first 9 entries of an unfiltered list and gets no sign that more exist. Fix: add `pointer.Scroll` on the list rect that moves an offset (clamped), draw the shared thin scrollbar, and let `first` follow the selection only when the selection moves.
- PROPOSAL 1 (M): the editor info columns (address, cycles, bytes; `internal/editor/view/info.go:38-48`) have a fixed width and are never hidden when space is short. In `pagezero-dark-pl-menubar600.png` the explorer (240 px) plus gutter plus info columns leave about 150 px (about 19 characters) for code; at 800 px about 340 px. Fix: hide the info columns automatically when the text area would be below about 40 characters (keep the setting as is), or collapse the explorer below 700 dp (today `expNarrowDp = 600`, `internal/ui/explorer.go:1050`).
- PROPOSAL 2 (S): Polish wording is half switched from "zatrzymaj" to "wstrzymaj" for Pause. The button and the state now say "Wstrzymaj" / "Wstrzymano" (`pl.toml:474,2641,4024,2653-2655`), but the messages that tell the user what to do still say "zatrzymaj": `pl.toml:2633` (dbg_target_running), `pl.toml:3929` (status_rewind_running), `pl.toml:4012` (dbg_mem_ro_running). English says "Pause" in all three. Fix: use "Wstrzymaj program" in those three strings (the status bar "Zatrzymano" at `pl.toml:29` is the ended session: keep).

## Re-check of docs/audit/audit8-area-a.md

- PROBLEM 1 flaky `TestFolderWithoutProjectOffersToml`: Fixed. `internal/ui/startscreen_test.go:203-208` now waits for `!st.Busy` as well. Test run clean in the full area run.
- PROBLEM 2 Tools title "(sprawdzam…)": Fixed. `internal/ui/xtools.go:42,779-789`: the title is drawn alone; the note is drawn at the right end only after `xtCheckingDelay` (400 ms) and a repaint is scheduled with `op.InvalidateCmd`; `scanSince` is set in `xtRecheck` (line 341). A quick scan shows nothing. Not seen in a shot (scan finished in the harness); logic read only.
- PROBLEM 3 Encyclopedia titles cut without ellipsis: Fixed. `internal/ui/encwin.go:~690-705` `ellipsizeW` (binary search, cached `textW`) is used at line ~834; shot `pagezero-dark-pl-encyclopedia-800.png` shows "Przerwania rastra: pod…", "Odtwarzacz muzyki w p…". Full title is shown in the article heading once the row is selected, so no tooltip is needed.
- PROPOSAL 1 "Klucz ustawienia: vice.c64": Fixed. `en.toml` `xt_licence` now "Key in the settings file", pl "Klucz w pliku ustawień" (shot dark-pl-900-tools shows it).
- PROPOSAL 2 start-screen hints low contrast on the selected row: Fixed. `internal/ui/startscreen.go:189-192` uses the primary on-accent colour; shots dark-pl and light-en 1280 show readable "⇧⌘N" on the blue row.
- PROPOSAL 3 Encyclopedia panel height at 800x600: Fixed. `internal/ui/encwin.go:678-689` `encPanelHeight` takes 60% below 650 dp; shot shows the article with about 13 lines (was 4).
- Audit 7 leftovers: "sprajt" still 0 hits; Ctrl+Tab overlay tests still pass.

## New items

PROBLEM 1, PROPOSAL 1, PROPOSAL 2: see Key findings.

Also seen, not counted (already in the audit-8 changes, behaving as intended): the delete question for dirty tabs now lists the lost-changes warning for picture, disk and hex tabs (`internal/ui/explorer.go:555-565`, shot confirm-delete-800 reads well); permanent delete says so in the status (`explorer.go:712-716`); a failing project load shows the "Open pagezero.toml" button only for TOML errors (`internal/ui/tomlguard.go:133`, `commands.go:189`).

## Checked, no issue

- i18n sync (en/pl) and tutorial menu-name guard: pass.
- `isTomlErr` covers both `toml.ParseError` and `*project.ValidationError` (the type `Load` returns), so a bad `pagezero.toml` still gets the button.
- Start screen (pl 1280, en light 1280): wording, icons, selected-row focus ring fine.
- Hint toast (en 800): readable, buttons clear, does not cover the Problems status.
- Help/memory-cell panel (en 800): fits, Encyclopedia link and close button present.
- Menu bar at 600 px collapses into the "…" overflow button; File to Tools reachable.
- `ellipsizeW` cost: a few cached measurements per cut row per frame, within the `wcache` limit.
