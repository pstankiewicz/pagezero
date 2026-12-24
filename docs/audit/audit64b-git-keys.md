# Audit 64B: Git panel, keyboard handling, idle dock and collapse strips

Broad audit after 1.8.0, run in parallel with audit 64A (built-in emulator).
Branch `f153-audit64b` from `f28-int` (1cbd0c62, "Handover: visual review
leftovers are done"). Read-only: no product code changed. The probe tests
(`internal/ui/zz_audit64b_probe_test.go`, `internal/gitrepo/zz_audit64b_probe_test.go`,
`internal/ide/zz_audit64b_probe_test.go`) were run and removed; each finding
below says how it was reproduced so a fix can turn the probe into a
regression test.

## Totals

- BUG: 6 (R64B-B1 to B6)
- PROBLEM: 3 (R64B-P1 to P3)
- IMPROVEMENT: 3 (R64B-R1 to R3)
- Data loss found: none directly; R64B-B1 and R64B-P2 can lead to it (see
  each).

## Tests run

- Probes with real git in temp repositories (`gitEnvUI`, `gitProject`,
  `gitWindow`), `go test ./internal/ui/ -run TestAudit64bProbe...`: results
  below.
- Worker probe in `internal/gitrepo`: fails as described in R64B-B3.
- Keymap listing probes in `internal/ide` (`PresetFor` for both presets, mac
  and not, `linuxDesktopKeys` true and false): every binding with Shift and a
  non-letter key, every Ctrl+Alt binding, every Option binding without Cmd on
  macOS.
- Manual git traces in a scratch repository (removed afterwards).
- tools/verify and the full `./internal/ui` suite were not run (as asked).

## Bugs

### R64B-B1: Git operations that rewrite the work tree leave open tabs on the old text

- Where: `internal/ui/gitpanel.go:647` (`gitReloadOpen` only sets
  `od.gitStale`, which refreshes the gutter marks), `internal/ui/shell.go:1119`
  (`onFocus` is the only caller of `extCheckAll`, `internal/ui/extdisk.go:175`,
  and of `expRefresh`). Also `internal/ui/gitpanel.go:538-552`: `after` runs
  only on success, so a merge, rebase, pull or stash apply that stops with
  conflicts does not even set `gitStale`.
- Scenario: open `main.asm`, Switch to a branch where `main.asm` differs (or
  Merge, Rebase, Pull, Stash Apply/Pop, Check out a tag, Discard, Abort). The
  file on disk changes; the clean tab keeps the old branch's text until the
  window loses and gets the focus again. Conflict markers written by a merge
  are not shown. The explorer keeps files the switch removed. The user edits
  stale text; a save then asks "File changed on disk", and "Keep mine" writes
  the old branch's content over the new one.
- Reproduced: probe `SwitchStaleTab` (branch `side` with other content,
  `s.gitSwitch`, 20 frames): disk `"side branch text\n"`, tab still the
  `main` text.
- The manual (`docs/manual.md:4935`) promises that "an unchanged tab follows
  an outside change by itself when the window gets the focus"; a change made
  by PageZero's own Git panel never gets that moment.
- Fix: in `gitJob`'s `Done` (both the success and the error path, since a
  conflict is an error) call `s.extCheckAll()` and reset
  `s.exp.lastRefresh` + `s.expRefresh()` for every job that can touch the work
  tree (`switch`, `merge`, `rebase`, `pull`, `stash`, `apply`, `checkout`,
  `reset`/discard, abort, continue, submodule). Read-only jobs (`show`,
  `status`, `stashcheck`) skip it. Regression test: the probe above, plus a
  merge with a conflict that checks the tab shows the markers.

### R64B-B2: a branch with the same name as a tag cannot be switched to, renamed or deleted

- Where: `internal/gitrepo/branch.go:28` (`branchFormat` uses
  `%(refname:short)`) and `branch.go:44-60` (`ParseBranches` takes the name
  from that field).
- Scenario: a repository with branch `feat` and tag `feat` (common for
  release branches and tags such as `v1.2`). `refname:short` disambiguates and
  gives `heads/feat`. The Branches tab lists `heads/feat`; Switch runs
  `git switch heads/feat` and fails with `fatal: a branch is expected, got
  'refs/heads/feat'`; Delete and Rename fail with "branch 'heads/feat' not
  found"; New branch from here builds `refs/heads/heads/feat`, which does not
  exist. A remote branch with the same short name as a local branch
  (`origin/x` local vs `refs/remotes/origin/x`) has the same problem.
- Reproduced: probe `MergeTagAmbiguity` (branches listed as `["main"
  "heads/feat"]`, Switch status `git switch failed. Git said: "fatal: a branch
  is expected, got 'refs/heads/feat'`); manual trace of `git branch -d
  heads/feat` and `git branch -m heads/feat x`.
- Fix: derive the name from the full refname already in field 1:
  `strings.TrimPrefix(full, "refs/heads/")` for a local branch and
  `strings.TrimPrefix(full, "refs/remotes/")` for a remote one, and drop field
  2 (or use `%(refname:lstrip=2)`). Then the commands that take a short name
  and let git guess must get the full ref, because with the plain name git
  picks the tag first (dwim order `refs/tags` before `refs/heads`): a manual
  trace of `git merge --no-edit feat` with tag `feat` on the current commit
  says "Already up to date" and merges nothing. So `Merge`
  (`internal/gitrepo/extra.go:16`), `Rebase` (`extra.go:440`) and `LogRef`
  (`internal/gitrepo/log.go:69`) should take a `StartKind` and use `startRef`
  like `CreateBranchFrom`. For Merge add `-m "Merge branch '<name>'"` (or
  `"Merge remote-tracking branch '<name>'"`), because with a full ref git
  writes "Merge branch 'refs/heads/feat'". Tests: a repo with branch and tag
  `feat`, Switch, Rename, Delete, Merge (the branch's commit arrives) and
  History of.

### R64B-B3: a keyed git job submitted while a job of the same key runs is dropped

- Where: `internal/gitrepo/worker.go:61-66` (`Submit`). The loop over
  `w.queue` starts at index 0, and `queue[0]` is the running job. A new job
  with the same `Key` replaces it in the slice and is not appended; when the
  running job ends, `work()` removes `queue[0]`, which is now the new job, so
  it never runs.
- Scenario: the History tab (`internal/ui/gitpanel_hist.go:97-130`,
  `Key: "commitdetail"`). The detail of commit A is being read; the user
  presses Down. `gitWantDetail` sets `h.asked = B` and submits B, which
  replaces A in the slice and is lost. A's `Done` returns early
  (`h.asked != A`), and from then on `gitWantDetail` returns at once for B
  (`hash == h.asked`). The files column of B stays empty until the user moves
  away and back. Status refreshes are not hit, because `gitPanelFrame` checks
  `Pending("status")` first.
- Reproduced: probe `KeyedJobWhileRunning`: job `a` (key `k`) blocks, job `b`
  (key `k`) is submitted, `a` is released, `b` never runs (2 s timeout).
- Fix: when `w.running != nil`, start the loop at index 1 (`queue[0]` is
  always the running job then). Regression test: the probe as a proper test in
  `worker_test.go`.

### R64B-B4: on Linux, Shift chords with a digit or punctuation key never fire

- Where: `third_party/gioui.org/app/internal/xkb/xkb_unix.go:165-167`.
  `xkb_state_key_get_one_sym` returns the Shift level of the key, so Shift+1
  arrives as `!`, Shift+] as `}`, Shift+, as `<` (the Gio code even
  special-cases `ISO_Left_Tab` for the same reason). The keymap matches the
  exact name (`internal/ide/keymap.go:724`).
- Affected bindings (both presets, Windows and Linux keymap, so Linux only):
  Ctrl+Shift+[ / ] (Fold / Unfold), Ctrl+Shift+\ (Split Down), Alt+Shift+1 to
  5 (debug panel groups), Alt+Shift+6 (Machine menu), Alt+Shift+7 / 8
  (previous / next conflict), Alt+Shift+9 / 0 (previous / next reference),
  Alt+Shift+[ / ] (previous / next bookmark), Alt+Shift+, (Fetch),
  Alt+Shift+; (Pull), Alt+Shift+- (Run in built-in emulator). The menus show
  these keys, so UX rule 1.2 is broken. This is the Linux counterpart of the
  macOS fix in `shortcutkeys.go`. Windows is not affected (Gio names keys by
  virtual key code, `os_windows.go:1150-1168`).
- Reproduced: by trace only (no X11/Wayland session here). Not tried on a real
  Linux desktop.
- Fix: patch `DispatchKey` like the macOS patch: while Ctrl, Alt or Super is
  held, name a key whose level-1 symbol is a printable ASCII digit or
  punctuation by that symbol (`xkb_keymap_key_get_syms_by_level(keymap, kc,
  layout, 0, ...)`), keep the modifiers, and leave the text path
  (`EditEvent`, compose) unchanged. Add it to `PAGEZERO.md` and a `.patch`
  file. Test: a unit test of the naming function with a fake
  (level0, level1) table, as `shortcutkeys_test.go` does.

### R64B-B5: macOS Option shortcuts type their character into text fields outside the code editors

- Where: `internal/ui/shell.go:450` and `:465` (`dropOptionText` drops the
  text only for the code editor tabs, `t.ed`).
- Scenario: on a Mac the keyboard is in the Git commit message (or the
  find field, the ask strip, the palette, Settings search, the Watch field).
  Option+Shift+F (VS Code preset: Format) types `Ï` into the field and also
  runs Format on the editor tab. In the JetBrains preset Option+1 (Explorer),
  Option+6 (Problems) and Option+Enter (Quick Fix) do the same with their
  characters. Typing in a Polish or German field with Option letters that are
  bound breaks the same way.
- Reproduced: probe `OptionTextInField` (`optionTypesOS = true`, VS Code mac
  preset, focus on `s.gp.msg`, `EditEvent{"Ï"}` then Alt+Shift+F):
  `ran=[edit.format] msg="Ï"`.
- Fix (recommended): while a single-line or multi-line `widget.Editor` text
  field has the keyboard on macOS, the field owns Option chords without Cmd or
  Ctrl (a `keyOwner` in `focusedKeyOwner`, `internal/ui/keyowner.go`), so the
  character is typed and no command runs, the way text input works in native
  Mac fields. Alternative: drop the text of the focused field as well. The
  first keeps "text input unaffected". Test: the probe, plus the existing
  `TestOptionShortcutTypesNothing` for the code editor.

### R64B-B6: the idle debug dock closes when its own splitter gets the keyboard

- Where: `internal/ui/dock_groups.go:270` (`inDock` checks `d.tag`,
  `d.addr.ed`, `d.me.tag` and `d.prompt.ed`, not `d.bar.tag`), with the
  focusable splitter in `internal/ui/dock_split.go:56` and `:107`.
- Scenario: open a debug panel without a session (Debug > Panels > Watch),
  then Tab or Shift+Tab to the dock splitter to resize it with the arrows
  (U58-P1 made the splitters keyboard stops). `idleDockFrame` sees the
  keyboard outside the dock, closes the dock and sends the keyboard to the
  editor. The panel the user meant to resize closes by surprise.
- Reproduced: probe `IdleDockSplitter` (`idleDockOpen`, focus `&d.bar.tag`,
  4 frames): `s.dbg == nil`.
- Fix: add `gtx.Focused(&d.bar.tag)` to `inDock`, and review that every
  focusable tag drawn inside the dock is listed (a test that walks the Tab
  ring of the idle dock and checks it stays open would catch the next one).

## Problems

### R64B-P1: a panel collapsed by a window shrink drops the keyboard

- Where: `internal/ui/shell.go:1250-1256` (`settle` collapses
  `drawn[0]`/`starve`), `internal/ui/shell.go:696-705` (the caller), the
  strip in `internal/ui/capstrip.go`.
- Scenario: Bookmarks (result area) and Scratchpad open, the keyboard in the
  Bookmarks list, the window is made shorter (900x700 to 900x300). The result
  area collapses to its strip; the keyboard is then neither in the list, nor
  on the strip, nor in the editor, so the next keys go nowhere. UX rule 6.2.
  The same applies when `settle` closes a panel as the last resort.
- Reproduced: probe `CollapseLosesFocus`: after the shrink `bmFocused=false
  stripFocused=false editorFocused=false s.focus=false`, a typed `q` landed
  nowhere.
- Fix: `cappedPanel` gets a `hasFocus func(gtx) bool`; when `settle`
  collapses a panel that has the keyboard, focus its strip (`st.tag`, Enter
  expands it again); when it closes one, give the keyboard to the editor
  (`s.focus = true`).

### R64B-P2: context menu items and stash operations act on the selection index, not on the row

- Where: `internal/ui/gitpanel_ctx.go:52-55`, `:80`, `:87-95` (Merge,
  Rebase, History, Delete tag, Show, the stash items call functions that read
  `gp.bsel`, `gp.tsel`, `gp.ssel` at click time, while Switch, Rename,
  Delete branch and Copy capture the row); `internal/ui/gitpanel.go:363-375`
  (a refresh keeps the selection by index); `internal/ui/gitpanel2.go:193`
  (`gitStashOp` acts on `stash@{idx}`); `internal/gitrepo/extra.go:146`
  (the stash list has no commit hash).
- Scenario: a refresh lands between the right click and the item (a fetch or
  a job finishing sets `dirty`), or the stash list changes between the list
  read and the Drop confirmation (a stash made in a terminal, or a quick
  stash from the Changes tab, which puts a new `stash@{0}` on top). The
  selection index now points to another row, and Drop or Pop acts on another
  entry. The Drop question names only the message, which is "WIP" for every
  quick stash, so the user cannot see the difference. A dropped stash is
  recoverable only with `git fsck`.
- Fix: menu items capture the row they were built for (as Switch does).
  Read `%H` with the stash list, keep it in `gitrepo.Stash`, and in the job
  check that `git rev-parse stash@{i}` still is that hash before apply, pop or
  drop ("The stash list changed; refresh and try again" otherwise). Keep the
  selection by name (branch, tag) or hash (stash) on refresh.

### R64B-P3: with a detached HEAD, Merge and Rebase are greyed with a wrong reason

- Where: `internal/ui/gitpanel_ctx.go:29-38` and
  `internal/ui/gitpanel2.go:42-44`, `:460` use `git_merge_what` /
  `git_rebase_what` ("Select another branch to merge into the current one.")
  also when `gp.st.Detached`.
- Scenario: the new Check out (tag) leaves a detached HEAD on purpose. Every
  branch then shows Merge and Rebase greyed with "Select another branch...",
  although the user has another branch selected and there is no current one.
  UX rule 1.5 (a disabled command says why) and 2.5 (name the next step).
- Fix: new keys `git_merge_detached` / `git_rebase_detached` in EN and PL
  ("No branch is checked out (detached HEAD). Switch to a branch first." /
  "Żadna gałąź nie jest aktywna (odłączony HEAD). Najpierw przełącz na
  gałąź."), used when `gp.st.Detached`.

## Improvements

- R64B-R1: `gitNewTag` (`internal/ui/gitpanel2.go:60`) and `gitNewBranch`
  (`internal/ui/gitpanel.go:1097`) do not trim the typed name, while Rename
  and New branch from here do. A trailing space from a paste gives the
  generic "not a valid name" error. Trim in all four prompts.
- R64B-R2: the branch menu's Delete (`internal/ui/gitpanel_ctx.go:52`) is not
  greyed while the panel is not ready, unlike the other items; the job then
  says "not ready". Add `|| !ready` with `git_not_ready`.
- R64B-R3: `shortcutKeyChars` (`third_party/gioui.org/app/shortcutkeys.go:57`)
  names a key with no ASCII character by the US table. On a German layout,
  key 0x18 is the dead key `´`, so Cmd+´ fires Cmd+= (Zoom In), and on French
  AZERTY 0x21 (`^`, dead) fires Cmd+[. This is harmless but undocumented; add
  it to the comment and to the manual's "What was and was not verified".

## Checked and sound

- Argument safety in `internal/gitrepo`: `ValidRef` refuses a leading dash,
  `..`, `@{`, control characters and the `check-ref-format` set; `ValidPath`
  refuses absolute, backslash, `..`, `.git` and (on Windows) colons; every
  path list goes after `--` (`withPaths`, `DiffRaw`, `DiffHead`); commit and
  tag messages go through stdin (`-F -`); clone URLs refuse `transport::`
  helpers and a leading dash, and are passed after `--`; `startRef` uses full
  refs for New branch from here and tag checkout (`switch --detach
  refs/tags/x`).
- All Git panel work runs on the worker goroutine (`gitJob`, `gitRefresh`,
  `gitDeleteRun`, `gitWantDetail`); results come back through `Poll` on the UI
  goroutine; generation checks drop the results of another folder.
- The panel refreshes after every job, on both success and error
  (`gp.dirty = true` in `Done`).
- Rename refuses a name in use and a bad name before git runs; renaming the
  current branch works (existing test).
- Tag checkout asks first with Cancel as the default and explains the
  detached HEAD in EN and PL.
- Keymap conflicts: no Ctrl+Alt binding on Windows (AltGr is safe); the
  Linux-only Ctrl+Alt keys avoid T, L and D; the Option bindings without Cmd
  on macOS are the ones `dropOptionText` covers in the code editors.
- The macOS punctuation mapping (`shortcutkeys.go`) applies only with Cmd or
  Ctrl, keeps typed text untouched and names the key up the same way as the
  key down.
- The idle dock's close rule (keyboard left, Escape) and the collapse strips'
  expand by Enter, Space and click have tests that pass.

## Not covered

- Narrow layout (600 dp) of the new Git context menus and prompts, and a full
  review of the PL texts of the Git panel (only the menu keys were read).
- Native macOS menu key equivalents compared with what the window receives
  (the menu-bar path in `os_macos.m`).
- AltGr on Windows and Linux and Option characters in a live window: only the
  keymap was checked, nothing was typed on a real system.
- The remaining focusable widgets of the idle dock beyond the splitter: a probe
  of the Memory address field was inconclusive (the field is not drawn in the
  idle Memory tab, so focusing it closed the dock in the harness; a user cannot
  reach it that way).
- Clone, Init, submodule and hunk staging paths of the Git panel.
