# Audit 54, area B (git integration in the UI)

Branch f92-audit-b from f28-int (4cba6e8e). Read-only except this file. No GUI run. Probe tests (`zz_probe54b_*_test.go` in `internal/gitrepo`, real temporary repositories in `t.TempDir()` through the package's own `gitEnv`/`newRepo` helpers) were deleted before the commit.

## Totals

B54-B (bugs): 2 (M 2). B54-P (problems): 2 (M 1, S 1). B54-R (proposals): 1 (S).
- B54-B1 (M): hunk and line staging strips CR; CRLF files fail or are staged as LF.
- B54-B2 (M): line staging of a change next to a "no newline at end of file" line stages a joined line.
- B54-P1 (M): Select All + Stage/Unstage/Discard hunk freezes the UI thread (36 s measured).
- B54-P2 (S): non-ASCII bytes become "?" in the patch source; hunk staging fails, or stores "?".
- B54-R1 (S): git's own stderr is shown raw in English for generic failures.

## Method

- Read: `internal/gitrepo` (run, ops, patch, branch, extra), `internal/gitenv`, `internal/ui` git panel (`gitpanel*.go`, `git_cmds.go`, `gitmarks.go`), `internal/conflict`, manual section on git and trust.
- Probes: real repository, commit a file, change it, `Client.Diff` -> `ParseDiff` -> `FileDiff.Patch` -> `Client.ApplyPatch(PatchStage)`, then `git show :f.txt`. This is exactly the path `gitHunkAction` (`internal/ui/gitpanel2.go:346`) takes, because the diff tab holds the text `Client.Diff` returned.
- Checked and found sound (no finding): discard asks first and keeps a local-history copy (`gitpanel.go:601`); stash apply/pop ask when the tree is dirty and check clashes first (`gitpanel2.go:225`); abort keeps copies; commit asks about unsaved buffers (`gitpanel.go:725`); open buffers follow disk changes through the focus check in `extdisk.go` (clean tab reloads, dirty tab asks); `GIT_TERMINAL_PROMPT=0`, `Setsid`, process-group kill and 30 s / 2 min timeouts keep credential prompts and long calls off the UI (jobs run in a worker with Cancel); hooks and filters run only on user-started writes and only in a trusted folder (manual section 9.1: "Commands you start ... keep the filters"; the read-only calls set `core.hooksPath` to the null device); tabs, tab-width and plain context hunks stage correctly.

## Findings

### B54-B1 Hunk and line staging loses the CR of CRLF files (M)

`internal/gitrepo/ops.go:410` (`Printable2`: `strings.ReplaceAll(s, "\r\n", "\n")`) and `internal/gitrepo/patch.go:25` (`ParseDiff`, same replace). `Client.Diff` removes the CR that is part of every line of a CRLF file, so the diff tab and the patch built from it have LF lines. The patch is then applied to an index that has CRLF.
Probe (file `a\r\nb\r\nc\r\n`, work tree adds `d\r\n`, stage the hunk): `apply err=git apply: error: patch failed: f.txt:1 ... patch does not apply`, index unchanged. Same for a changed middle line.
Worse probe (committed empty file, work tree `x\r\ny\r\n`, a hunk without context lines): `apply err=<nil>`, `git show :f.txt` = `"x\ny\n"`. The hunk is staged without its CRs, silently. Committing it stores LF lines of a file the user wrote with CRLF (the project rules name CRLF explicitly; C64 sources from Windows editors are CRLF). Unstage/discard of a hunk work the same way (reverse apply), so they fail on CRLF.
Scenario: Windows user, CRLF `.asm` file, opens the diff, presses Stage hunk: "patch does not apply" (typical), or an LF-only add-hunk in a new-content region (file start, or all-new file with `git add -N`).
Fix: keep `\r` inside diff lines (replace only for display, e.g. in the viewer, not in the text kept for patching), or keep the raw diff bytes next to the shown text (`gitDiffInfo`), and let `ParseDiff` split on `\n` only. Test: stage a hunk of a CRLF file and compare the index byte for byte.

### B54-B2 Line staging next to "\ No newline at end of file" stages a joined line (M)

`internal/gitrepo/patch.go:105` (`Patch`, the `case '-'` branch with `!reverse` and the `'\\'` branch with `lastKept`).
Probe: committed `a\nb` (no final newline), work tree `a\nB\nc` (no final newline). The diff is `-b`, `\ No newline`, `+B`, `+c`, `\ No newline`. Select only the `+B` and `+c` lines and stage. The patch turns the unselected `-b` into context ` b` and keeps its `\ No newline` marker, so git applies it with `b` not terminated: `apply err=<nil>`, `git show :f.txt` = `"a\nbB\nc"`. The index now has a line `bB` that exists in neither version. Whole-hunk staging of the same file is correct (`"a\nb\nc"`), so only partial selection is wrong.
Scenario: last line of a file has no newline (common for C64 sources written by tools), the user adds lines after it, stages a partial selection.
Fix: when the unselected `-` line is followed by a `\ No newline` marker and a `+` line is staged after it, the line cannot stay as context: either refuse ("select the changed line too", the same way `Patch` already refuses a selection without change) or select the whole `-`/`+` pair. Same check for the reverse (unstage) side, which was not probed.

### B54-P1 Select All + hunk action freezes the UI thread, quadratic (M)

`internal/gitrepo/patch.go:55` (`HunkAt` scans all hunks) called once per selected line in `internal/ui/gitpanel2.go:387`, on the UI thread (the command handler runs there; only the git job is in the worker).
Probe: 2 MB diff (`MaxDiffBytes`, the largest the tab can hold) of 75687 one-line hunks, 227065 lines; the loop of `gitHunkAction` for a selection of all lines took 35.7 s. A whole-file selection is the natural gesture (Select All, Stage). It is also a `go vet`-clean quadratic the project rules forbid ("keep everything linear").
Related: each hunk becomes its own `git apply` process (`gitpanel2.go:411`), up to 75k sequential processes with no overall bound.
Fix: binary search in `HunkAt` (hunk starts are sorted) or walk the lines once with a running hunk index; send one combined patch (hunks of one file concatenated) when the count is large. Expected: ms instead of 36 s.

### B54-P2 Non-ASCII bytes become "?" in the text hunks are built from (S)

`internal/gitrepo/run.go:309` (`Printable`) via `Printable2` in `Diff`. A file with a Latin-1 or PETSCII-converted byte (probe: `caf\xe9`) shows `caf?` and the patch is made from that text.
Probe 1 (context line `caf\xe9`): `apply err=git apply: error: patch failed: f.txt:1`, index unchanged: staging any hunk next to such a line fails.
Probe 2 (empty base, new lines `caf\xe9`, `.byte $a0`): `apply err=<nil>`, index = `"caf?\n.byte $a0\n"`. The byte 0xE9 was replaced by a real `?` in the index, silently.
Fix: same as B54-B1, keep the raw diff for patching and sanitise only what is shown.

### B54-R1 Generic git failures show git's stderr in English (S)

`internal/ui/gitpanel.go:484` (`return ge.Msg`). Known kinds are translated; the rest (a failed `apply`, commit hooks output, "Author identity unknown", unknown merge errors) is shown raw, in English, also in the Polish UI. The probe above shows `git apply: error: patch failed: f.txt:1` / `error: f.txt: patch does not apply` as the user text of a plain "hunk does not apply" situation.
Proposal: a translated line for `Op == "apply"` ("the diff changed; refresh and try again") followed by the raw text; and for "Author identity unknown" a pointer to `user.name`/`user.email`. Keep raw text for hook output (it is the user's own).

## Not checked

- No GUI, so keyboard focus, tab order and the look of the dialogs (docs/ux-principles.md) were read in code only.
- Reverse patches (unstage/discard of a hunk or lines) were probed only through the code path of `Patch`; B54-B1 follows from the shared parse, B54-B2 reverse side not run.
- Submodule gitlink diffs, renames with modification (hunk unstage), mode-change headers and `.gitattributes` filters in write calls were not probed.
- Pull/push/fetch against a real remote with credentials; only the environment (`GIT_TERMINAL_PROMPT=0`, `Setsid`, timeouts) was read.
- Repeated context in multi-hunk patches applied one by one (git apply offset matching) was reasoned about, not proven.
- `internal/conflict` was read: a literal `=======` line inside the "ours" side ends it early (only matters for texts with such lines); not probed.
- Branch switch with unsaved buffers: relies on the focus-time disk check (`extdisk.go`), which was read but not run against a branch switch.
