# Audit 36, area A (files, editing, build/run/debug, git data safety)

Tree: f27-int (branch f52-audit-a), read-only. Paths repo-relative. macOS only. Probes were temporary tests (`internal/ui/zz_probe36a_test.go`, `internal/ui/zz_probe36b_test.go`), deleted afterwards. They ran headless against real temporary git repositories (git 2.55, isolated config). No real VICE run this time: audit 35 covered Run, Debug, Restart and Stop against x64sc, and nothing in that path changed since (see "Not checked").

## Key findings (read first)

- Totals: BUG 0, PROBLEM 1, PROPOSAL 2. No data loss found.
- Re-check of audit 35 area A: 3 of 3 Fixed (neutral `ext_gone_toast`, `:wq` after Reload abandons the write and leaves the mtime, Effects note cleared while the question is open), 0 Not fixed, 0 Regressed.
- New git actions (stash, tags, headers, Changes, branches): every one that changes files asks first or only opens a tab. Cancel changed nothing in every probe. Where the dirty-tree question is skipped or confirmed, git itself refuses to overwrite local changes, so no file was lost.
- PROBLEM 1 (S): the patch tab of a stash that holds untracked files is empty or incomplete, although the app offers "stash untracked" itself. The user cannot see what Apply, Pop or Drop will touch.
- PROPOSAL 1 (XS): Discard keeps a local history copy of a text file but nothing for a binary file (sprites, charsets, `.d64`), also an untracked one that is deleted for good.
- PROPOSAL 2 (S): a refused Apply or Pop of a stash with untracked files leaves those files restored already, and the status shows only git's first line.

## Re-check of audit 35 area A

- PROBLEM 1, "The tab keeps your text" for disk images and the effects bank: Fixed. `ext_gone_toast` (EN and PL) now reads "Your changes stay open; Save asks before it writes the file again." and names no tab or text. Test `TestExtGoneToastIsNeutral` passes. One small oddity: for a clean image with no changes "Your changes stay open" is vacuous. Not counted.
- PROPOSAL 1, `:wq` after "Reload (lose my edits)" ended with "Saved": Fixed. `s.ext.reloaded` makes `:wq` stop after the Reload answer. The tab stays open on the disk text, the status is the reload message, and the file is not rewritten: the mtime check the audit 35 report left open is now in `TestVimWqAfterReloadDoesNotWrite` (before and after `ModTime` equal, disk text equals the outside text, tab clean). Passes. The flag is set only around `after()` and reset at the start of every `:wq`, so no other flow sees it.
- Effects note beside the question: Fixed. `sfxSave` clears `mus.note` before it asks; the test in `internal/ui/audit28a_test.go` checks the note existed and is empty with the question open. Passes.

## New git panel actions (data safety), probed on real temporary repositories

Setup: a repo with one commit, a stash "away" (`main.asm` changed, and with `-u` an untracked `ut.asm`), a tag `v1`. Files compared on disk before and after.

- Stash row double click and Enter: `gitActivate` calls `gitStashShow` only. A patch tab opens; `main.asm` unchanged. OK. (The existing test `TestGitPanelStashTagsHeaderRows` covers it too.)
- Apply and Pop on a dirty tree (a changed `main.asm`, status loaded): the question "Apply stash onto changes" appears; buttons Apply and Cancel; Cancel is the default and the cancel button; answering Cancel changed no file and kept the stash. OK.
- Apply or Pop confirmed onto a file the stash also changes: git refuses ("Your local changes to the following files would be overwritten by merge"); `main.asm` keeps the user's text, the stash stays. OK. See PROPOSAL 2 for the untracked part.
- Apply or Pop confirmed when an untracked file of the same name exists (`ut.asm`): git refuses ("ut.asm already exists, no checkout"); the user's file is kept, the stash stays. OK.
- Apply on a stale status (the file was dirtied outside after the panel loaded, no refresh yet): no question, because `gitStashOp` trusts `gp.st`. Git still refuses on overlap (file kept, stash kept). So the missing question costs nothing in data; it only means the warning text can be skipped. Not counted.
- Tag row double click: opens the tagged commit, no ref change. OK. Delete tag (button or Delete key): question with Delete and Cancel, Cancel default; Cancel kept `v1`; Delete removed it and the status said "Deleted the tag v1." The question says "A tag already pushed stays on the remote." It does not show the commit the tag pointed at, so a deleted lightweight tag that was the only name of a commit is hard to recover. Acceptable, not counted.
- Branch switch on double click: no question, as in `gitActivate` for branches (the audit brief said "asks as before"; it never asked, only `git switch` itself guards). With an uncommitted change to `main.asm` that the other branch changes too: git refused, `main.asm` kept the user's text, branch stayed `main`, the status shows git's first line. Non-conflicting changes would be carried over, which is git's normal behaviour. No loss.
- Changes header double click: inert (checked `gitRowClick`; test passes). Changes file double click: opens the diff only. Space on a header does nothing; Enter on a header stages the section by design.
- Discard (file, untracked file, hunk): asks, default Cancel. Discard of a changed file whose tab has unsaved edits: disk goes back to the index text, the tab keeps its unsaved edits and the later Save writes them (no loss; the tab base equalled the discarded text, so no "changed on disk" question).
- Save All with a read-only dirty file (the first step of Build, Run, Debug): `saveAll` returns false and a question opens; the build does not start. OK.

## PROBLEM 1: the patch tab of a stash with untracked files is empty or incomplete (S)

Repro: Stash tab, "New stash", choose the untracked kind, name it; with only untracked changes the stash holds only new files. Double click or Enter on the row.
Evidence: probe result: tab opened, text is `""`. `ShowStash` (`internal/gitrepo/extra.go`) runs `git stash show --stat -p`, which leaves untracked files out. With tracked changes plus untracked ones the tab shows only the tracked part. The panel itself creates such stashes (`gitStashNew`, "untracked").
Impact: Apply, Pop and Drop are decided blind. Drop and Pop of the entry are the irreversible steps and the question names only the message. The stash is not lost by this, but a stash that looks empty invites a Drop.
Fix: add `--include-untracked` (git 2.32 and later) with a fallback to `git show <stash>^3` for older git, or append the `^3` tree listing. Show a line "Untracked files: n" in any case. Size S.

## PROPOSAL 1: Discard keeps no history copy of a binary file (XS)

Repro: an untracked `b.spr` with bytes `a\0b\1` and an untracked text file; Discard both.
Evidence: text file gone, 1 local history version; binary file gone, 0 versions. `gitDiscard` and the hunk path use `histKeepFile` (not the safety mode), and `Store.Add` skips content with a NUL. The question says "This cannot be undone", which is true for the binary and understated for text. A modified tracked binary (`.d64`, `.sid`) loses its working copy the same way.
Fix: use `histKeepFileMode(..., true)` in the discard path, as saves and restores do; the question wording stays. Size XS. Not a bug: the user confirmed with the honest text.

## PROPOSAL 2: a refused stash Apply or Pop leaves untracked files restored, and the error is one raw line (S)

Repro: stash with `-u` (tracked `main.asm` plus untracked `ut`), change `main.asm`, Apply and confirm (also seen from the CLI with a clean untracked state).
Evidence: git refuses the merge but has already written the untracked file back (`ut` present, `?? ut`). The next Apply then fails with "ut.asm already exists, no checkout", which looks like a different problem. The status line shows only "error: Your local changes to the following files would be overwritten by merge:" (first line, no file name, no next step; `gitNote` keeps the first line, principle 2.5).
Fix: say in `git_stash_dirty_message` that git may restore the untracked files before it refuses; show the file names from the git text in the panel note, with the next step ("Commit or stash your changes first"). Size S.

## Fresh sweep, no fault

- Save: `Document.Save` writes a temp file and renames, keeps the mode and a symbolic link. `:w name` onto an existing file needs `!`, and `guardSaveAsBefore` keeps the replaced text in history. Save with an outside change asks (Reload, Overwrite, Cancel) in every flow checked in audit 35 and again here.
- Build output over a source: `prj_output_overwrites` blocks it at project validation; an output extension is limited to `.prg`, disk, tape and cartridge types, so it cannot hit a `.asm`.
- Run, Debug, Restart, Compare Packers go through `saveAllThen`; a read-only dirty file stops the flow with a question. A failed build does not launch (`TestRunDoesNotLaunchAfterFailedBuild`).
- Git: Merge and Rebase ask first; Pull (fast-forward, merge, rebase), Switch, Cherry-pick and Revert depend on git refusing local overwrites, which it does. Amend then Push is guarded by the "amended" message. Branch delete asks, and a force delete of an unmerged branch asks again.

## Not checked

Windows and Linux; the bench; a real VICE run (Run, Debug, Restart, Stop were verified against x64sc in audit 35 and not changed since); the signal exit path; a stash apply that conflicts on a clean tree (git writes conflict markers into files that were clean, the stash stays on Pop); pull and push against a real remote; submodule actions; the git panel pixels in the GUI (state only).
