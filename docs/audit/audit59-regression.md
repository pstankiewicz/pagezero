# Audit 59 regression check (before release 1.7.0)

Scope: everything merged on f28-int since v1.6.0 (`git log --first-parent --merges
v1.6.0..f28-int`, 121 files, +13244 lines). Regression-only. Read-only: no product code
changed; probes (`zz_probe59_*`) were removed. Branch f106-audit59 from f28-int
(36f520c4).

## Totals

- BUG: 0
- PROBLEM: 2
- PROPOSAL: 4
- Data loss found: none
- Release blocker: no

## Tests run

- `go test -race` of internal/c64emu, internal/emu, internal/vicii, internal/gitrepo,
  internal/theme: all ok.
- `go test -race ./internal/ui/ -run 'Emu|Key|Wheel|Scroll|Settings|NewProject|Tutorial|Context|Split'`:
  one failure, `TestSettingsEmulatorNotesAndSilentReturns` (a data race inside the test, see
  R59-P2). Everything else ok.
- `GOOS=windows go vet` of internal/ui, emu, c64emu, gitrepo: clean.
- i18n: keys added since v1.6.0 are the same set in en.toml and pl.toml (69 new in both; the
  one extra pl line, `cmd_view_inlayHints`, is a changed value, not a new key).

## Findings

### R59-P1 (PROBLEM, medium) - dark themes lost saturation in code colours

- Where: `internal/theme/themes.go` `build`: `code` now also contains `t.Selection`, `exec`
  and `execDrive` (the stop-line fills), and every syntax kind is `ensure`d to 4.5:1 on all
  of them.
- Evidence (old v1.6.0 vs f28-int, dumped with a probe, RGB): pagezero-dark keyword
  (198,120,221) -> (219,169,233); number/orange (209,154,102) -> (220,178,139); Error kind
  (224,108,117) -> (236,167,172); type blue (97,175,239) -> (132,193,243). gruvbox-dark
  orange (254,128,25) -> (254,166,94) and Error (252,106,89) -> (253,164,154). c64, nord and
  solarized-dark shift the same way (deltas 20 to 69 per channel). Selection itself is
  unchanged in the dark themes (only solarized-dark/light and a few borders moved), so the
  cause is the 22 % green and cyan stop-line tints, which are seen rarely.
- Effect: all code in every dark theme gets paler to guarantee readability on a fill that
  shows for one line at a stop. Keywords turn pastel, Error turns pink (less alarming than a
  red squiggle's text). Readable, but it changes the look of every dark theme at all times.
  Light themes got darker instead (expected, fine).
- Fix: guarantee 4.5:1 on the stop-line fills by lowering the tint strength (0.22 -> about
  0.12 in dark themes) or by drawing the stopped line text in a separate adjusted colour,
  and keep `code` to bg, current line, sticky and selection.

### R59-P2 (PROBLEM, low) - racy test makes `go test -race` flaky

- Where: `internal/ui/settings_desc_test.go:62` writes `s.cfg = nil` while the goroutine
  started by `openSettings` -> `settingsReload` -> `s.bg` reads `s.cfg` in `loadSettingsFile`
  (`internal/ui/music.go:277`).
- Evidence: failed once in the ui subset run; 1 of 10 with `-race -count=10`. Test and code
  are unchanged since before v1.6.0, so not a regression of the new work, but it can fail
  `verify -all` at random during the release.
- Fix: in the test wait for `s.setd.loaded` (pump frames) before touching `s.cfg`.

### R59-R1 (PROPOSAL) - `PAGEZERO_KEYLOG=1` logs typed characters

- `third_party/gioui.org/app/keylog.go` and `os_macos.go` log `chars=%q` of every key down.
  Off by default and capped at 400 lines, but a user who sends the log while a password
  field (Settings) was typed in leaks it. Log the key name class (letter, digit, other)
  instead of the character when the text field has the keyboard, or say in the manual that
  the log contains what was typed. Check the manual wording for the variable.

### R59-R2 (PROPOSAL) - warp mode runs a tight loop

- `internal/emu/session.go` `loop`: with warp on it runs frames back to back with no sleep
  (100 % of one core by design). Hiding the panel pauses, so it stops there, but a minimised
  window with the panel visible keeps burning. Consider pausing on window minimise, or
  capping warp (for example 8 frames per ms of wall clock yield).

### R59-R3 (PROPOSAL) - emulator screen swallows Alt shortcuts on Windows and Linux

- `emuKeyMods` is Shift|Alt there (Alt is C=), so while the C64 screen has the keyboard any
  Alt chord of a letter/digit key goes to the C64, including Build and Run in Built-in
  Emulator (Alt+Shift+-) and Alt+Left/Right. The manual says Ctrl shortcuts stay, and F12
  returns the keyboard, but it does not say that Alt+Shift+- is the C64's then. One sentence
  in section 5.1 would do.

### R59-R4 (PROPOSAL) - Escape on the macOS emulator screen has no way out except F12

- Esc is RUN/STOP and Ctrl is C= there; the only keys back are F12, the button and a click.
  Documented, so only a note: a status line hint "F12: back to editor" while the screen has
  the keyboard would help a first-time user.

## Checked and found fine

- gitrepo partial staging (`patch.go` `partialHeader`): new file (stage, unstage, discard)
  and deleted file forward rewrite the header to a change of an existing file; a deleted file
  backwards returns `ErrWholeFileOnly`, shown as `git_hunk_whole_file` (the text says to
  select every line: all lines keep git's original header, correct). Quoted and tab-suffixed
  names keep their suffix in `swapSide`. gitrepo tests pass under -race.
- macOS Command-key patch (`pagezero-macos-cmdkeys.patch`): `cmdUnhandled` is true only when
  `doCommandBySelector` did not run (it clears `cmdKeys`), the loop then delivers the Press
  and no longer returns; when it did run the old early return stays, so no double delivery.
  Key-ups go through the unchanged `keysDown` path, so a delivered Press always gets its
  Release. Empty `str` (IME composing) leaves `cmdUnhandled` false; non-Command keys are
  untouched, so text input is unaffected. Auto-repeat of a held Cmd chord now repeats the
  Press (before it was lost): expected. Names of Cmd+Alt punctuation are pinned by
  `cmdkeys_macos_test.go`.
- Key ownership (`keyowner.go`): the owner is nil whenever a code editor has the keyboard, so
  every window key still reaches its command there; elsewhere only the keys the widget
  declares are removed, and `TestEveryWindowKey...` in keyowner_test passes on all presets.
  Settings search keeps caret/edit keys; the window keeps Cmd+Q, Cmd+, and so on because the
  owner list is exact on modifiers.
- Emulator start: nothing runs at launch (`emuStart` only from show/run; no ticker; frames
  wake the UI only while the panel is visible; paused session blocks on `quit`/`wake`).
  `Close` is idempotent and waits for the loop; a result that arrives after a ROM setting
  change closes its session (`gen` check). No goroutine leak found by reading; the
  start goroutine always sends on a buffered channel.
- Windows paths in the virtual drive: host names go through `disk.HostName` (reserved
  characters and device names replaced, no separators), `filepath.Base(host) == host`
  check, folder re-resolved with `EvalSymlinks` before SAVE, write through temp file and
  rename; only regular files are listed.
- List scrolling: `rowS` passes only the kinds the list does not take; `scrollBar.draw`
  guards `n <= per`, clamps the offset, ignores non-primary presses and resets drag on
  Release/Cancel.
- Alt tap, Escape cancel of splitter drags, completion ellipsis, context menus: code and
  tests read; no regression found.
- Docs: CHANGELOG `[Unreleased]`, README "New in 1.7", manual 5.1 and the shortcut text agree
  with the key tables (C= is Ctrl on a Mac, Alt elsewhere; F12 gives the keyboard back;
  Alt+Shift+- / Cmd+Alt+-). `tools/release/util.go` still says 1.6.0: the release step
  bumps it.
