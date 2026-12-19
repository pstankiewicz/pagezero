# Audit 43 regression pass, area B

Release gate for 1.5.0. Regression-only: the diff
`410aaced..fc72479c` (merge of f59-fix-b) and what it touches. The problem
report it answered is `docs/audit/audit43-area-b.md`. No fresh sweep.

## Scope

- Completion popup: `internal/editor/view/lsp.go`, `input.go` (close when the
  caret is off screen, remembered rect, click on a row, other buttons, wheel).
- Hover box: `internal/editor/view/hover.go`, `input.go` (`hoverFit`, wheel
  scroll, pointer over the box).
- Text question: `internal/ui/gfx.go` (`askTextStacked`, `askButtonsLayout`).
- X-ray: `internal/ui/xray.go` (`xrayPoll`).
- Test hooks: `xtools.go` `bodyVP`/`bodyFull`, `dialogfit_test.go`,
  `saveall_test.go`, `unsaved_test.go`, `ui_test.go` `waitFor`.
- CHANGELOG, i18n.

Method: temporary probe tests in the headless rigs (`zz_regr_*_test.go`,
deleted before this commit), `-race` runs of the touched packages, a base
worktree at `410aaced` to tell old failures from new ones.

## Findings

### PROBLEM 1: X-ray shows the old project's frame while a run goes after a project switch

`internal/ui/xray.go:162-171`. Before the diff, a different project root made
`xrayPoll` clear `x.rec`/`x.fr` and call `xrayReload`, which cancelled the
run that was going. Now the whole branch is skipped while `x.busy`. If the
X-ray view is open, a run is going (a save started one) and the user opens
another project, then:

- the run of the old project is not cancelled and goes on to the end;
- `x.rec`/`x.fr` of the old project stay, and `drawXray` draws them (the
  `x.busy` case only adds the "working" message and bar, then continues to
  draw `x.fr`), so the new project shows the old project's frame until the old
  run ends;
- when it ends, the callback drops the result (`s.ws.Project != p`), and only
  the next poll starts the run for the new project, so the new frame arrives
  later than before.

Proof: probe on `xrayHarness`: open X-ray, `xrayReload()` (busy), set
`x.root` to another root, call `xrayPoll()`: `busy=true`, `x.fr` is still the
old non-nil frame, gen unchanged. The case "first run of a project is going"
(the one the fix is for) is right; the project-switch case is the cost.
Fix idea: in the busy branch compare the project of the run (keep `p` or its
root in the state when the run starts) and restart only when it differs from
the current project, or clear `x.rec`/`x.fr` before returning.
Severity: low (a stale picture for the length of one run, no data loss).

### PROPOSAL 1: `dialogfit_test.go` skip is wider than "scrolled out"

`internal/ui/dialogfit_test.go:114-124`. The skip is
`b.In(content) && b.Min.Y >= vp.Max.Y`. The foot buttons ("Install with
Homebrew", "Locate...", "Open Homepage", "Check Again") start exactly at
`vp.Max.Y` and lie inside `content` whenever the body is scrolled by more than
a button height, so they match the skip too. A foot button that crossed the
box bottom would then pass the test. Proof: probe at 640x480 with a toast
listed every button the skip matches: "Use this path" (503,175) and the four
foot buttons (y 101..127), with vp (20,46)-(620,101), content ending at 209.
No real defect today (the foot sits inside the box by construction: box
bottom 224). Tighten the skip to the nodes that really are body rows, for
example by their label ("Use this path") or by `b.Min.Y >= vp.Max.Y + foot
height`.

### Checked and fine (the hook question)

The semantic bounds of "Use this path" at 640x480 with a toast, en and pl, lie
below the viewport (175..201 against vp 46..101). Setting `bodyTop` to its
maximum, which is what the wheel and the scrollbar do (`xtools.go:909`), puts
it at (503,67)-(604,93), inside the viewport. The focus branch (`xtools.go`
ring stop 2) scrolls it into view on Tab. So the button is reachable and the
hooks hide no real clipping bug.

## Verified behaviours (no finding)

- Completion keys: Down/Up/Enter/Tab/Return/Esc work as before (probe: after
  Down, Down, Up and each of Enter, Tab, Return the text starts with `itemb`
  and the popup is closed; Esc closes with no insert).
- Click on a row: inserts once. Two primary presses in one frame inserted one
  item (`itemb`); see PROPOSAL 2 for the second press.
- Click outside, primary: closes without insert. Right and middle click on the
  popup: stays open, no insert. Right click outside: closes (as before).
- Click on the last row edge of a 2 item list: no index error.
- Wheel over the popup scrolls the list only, with huge and tiny deltas the
  top and selection stay in range, a short list stays at 0. Wheel over the
  editor outside the popup scrolls the editor.
- Popup closes when the caret is scrolled out (`lsp.go:367`); `reveal` runs
  before `drawCompletion` in `Layout`, so a normal open with the caret in
  view is not closed.
- Hover: `hoverFit` sweep over panes 40..300 high, 1..40 rows, every visible
  line: box inside the pane and clear of its line for panes of 3 rows or more.
  The dock is limited to 60 % of the column, so the editor pane at the
  640x480 minimum is far above that. A pane of 2 or 3 rows can overflow by
  the padding (6 px) or cover its line; not reachable in the app, noted only.
- Hover closes: a move over the box keeps it, a move to another place closes
  it (re-arms), `pointer.Leave` closes, a press closes.
- Text question: Enter submits and Esc cancels for a short label and a
  100-character label (stacked), at 640x480 and 1100x700. Button positions for
  300..900 px wide strips with 0 or 3 buttons stay inside the strip.
- X-ray: a root change while idle restarts the run and `x.root` is updated
  when it ends; `TestXrayPollKeepsARunningRun` passes.
- No new idle wakeups: `TestNoWake*` pass with `-race`.
- Race-aware test changes: `TestSaveAllCmdCancelStops`,
  `TestQuitSaveAllCancelledSaveAs` pass with `-race`.
- i18n: the diff adds no strings; it reuses `askLabel` text. No locale change
  needed.
- CHANGELOG: the four new bullets match the code (list closes off screen,
  rows clickable, wheel scrolls the list; hover fits the pane, scrolls by
  wheel; X-ray first run; text question wraps above the field).
- `go build ./...` clean. `go test ./internal/editor/view -race`: all pass
  except `TestWrapOneLongLineIsBounded` once (2.5 s per key against a 2 s
  limit) while a 15 minute `-race` run of `./internal/ui` and two compiles
  were running at the same time; it passes alone (`-race`, with the touched
  completion and hover tests). Wrap code is not in the diff.

### PROPOSAL 2: a double click on a completion row moves the caret

`input.go:362-366`. The first press inserts and closes the popup; the second
press of a double click lands on the editor text under the old popup and
moves the caret there (probe: caret ended at the end of the line below). Not
a data loss. A double click on a list row is a likely habit. Consider ignoring
a press that follows within the double click time.

## Out of scope, noted for after 1.5.0

- Data races in tests not touched by this diff, present at the base `410aaced`
  too (reproduced there): `TestToolbarStatesBySession`
  (`toolbar_test.go:78`) and `TestBuildSpinnerOnlyWhileBusy`
  (`toolbar_test.go:423`) write `r.hold = nil` while the build goroutine reads
  it (`uxbar_shot_test.go:83`). `go test -race ./internal/ui` therefore fails;
  `tools/verify -all` runs it. The fix is the same as the one done for
  saveall/unsaved (an atomic or a mutex around `hold`). This blocks a green
  `verify -all` regardless of the verdict below.
- `TestScriptResultDroppedWhenTheDocumentChanged` is flaky under `-race`
  (status "Script Slow failed", about 3.2 s): fails at the base `410aaced` once
  in two runs and at the head once under load, passes alone. Looks like a
  timing limit of the script runner under the race detector.
- X-ray Cancel on a first run: `xrayCancel` ends the run with `cancelled`,
  but `x.root` is not set for a cancelled run, so `xrayPoll` starts a new run
  at once (probe: gen 1 to 2 after a cancel). Same loop existed before the
  diff (restart every frame); the button cannot stop a first run.
- Scroll remainders: the completion and hover wheel handlers share
  `e.scrollAcc` with the editor's scrolling, so a leftover fraction from a
  trackpad can carry over to the next editor scroll by less than one line.

## Verdict

FAIL: one PROBLEM (X-ray shows a stale frame of the old project while a run
goes after a project switch); no BUG, no data loss. The pre-existing test
races listed above also keep `go test -race ./internal/ui` red.
