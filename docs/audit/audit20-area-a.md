# Audit 20, area A (re-check of audit 19 area A; rename holders, deletion, external changes)

Tree: f27-int (branch f36-audit-a), read-only. Paths repo-relative. Probes were temporary tests in `internal/ui`, deleted afterwards.

## Key findings (read first)

- Totals of this audit: BUG 0, PROBLEM 3, PROPOSAL 0. Re-check of audit 19 area A: 3 Fixed, 0 Not fixed, 0 Regressed.
- PROBLEM 1 (M): the app never notices a change made outside it to a file that is open. Probe (`inc.asm` open and clean; written from outside with a newer mtime; 30 frames): the buffer keeps the old text, no message. After a typed edit and Save the disk holds `; mine` plus the OLD text, so the outside change is gone (the local history keeps the old disk text by code reading of `histBeforeSave`/`histKeepFileBG`, not probed). Same for an outside rename (`inc.asm` to `inc2.asm`): the tab keeps the old name, no message, and Save writes `inc.asm` again, so both files exist. Same for an outside delete: the tab stays, no message, Save recreates the file and says "Saved". Typical case: `git pull`, `git checkout` or another editor while a tab is open. `gitReloadOpen` only marks the gutter stale. Principle 4 (safe by default) and 3.1 (feedback). Fix: on window focus (or a slow poll) stat the open files; a clean tab reloads, a dirty tab or a gone file gets a toast ("Reload", "Keep mine"); Save refuses to overwrite a newer disk file without asking.
- PROBLEM 2 (S): Debug to Here (`oneShotBP.file` in `internal/ui/debug_here.go`) is not a rename holder. Probe (breakpoint `main.asm:2` made by Debug to Here, `main.asm` renamed to `start.asm`, `dropOneShot`): `Breakpoints.List()` still holds `start.asm:2`, because the drop looks up the old name. The temporary breakpoint stays in the gutter and in the saved session, which is what the one-shot is meant to avoid. The window is narrow (rename while the session runs to its first stop) but audit 19 was about renames during debugging. Fix: add a holder `debug here` that moves `oneShot.file`, with a `paths` function so `TestRenameReachesEveryPathHolder` covers it.
- PROBLEM 3 (S): after a delete the flow panel (and by code reading the memory map, xray and coverage lists) still lists the file's routines. Probe (flow graph with a node in `lib/util.asm`, folder `lib` deleted to the trash, `flowOpen(0)`): status `Cannot open <absolute path>/lib/util.asm: the file is missing`. It names a long absolute path and gives no next step (ux-principles 2.5; same text as audit 19 PROBLEM 1 had for rename). Undo Delete restores the tab, text (including the unsaved edit), bookmark and breakpoint, so the data is safe; only the message is poor. Fix: on delete, mark `flow.dirty` or drop the entries under the path; make the "file is missing" status say "Rebuild to refresh" and show the project-relative name.

## Re-check of audit 19 area A

Commands: `go test -race ./internal/ui -run 'Rename|Profile|Coverage' -count=5 -v`: 250 PASS lines, 0 FAIL, `ok` in 57 s. Also `go test ./internal/ui -run 'TestSkippedFilesMessageIsPlural|TestFlowOpenAfterRename|TestReplaceInFiles|TestRenameWarning|TestRenameDoesNot|TestRenameReaches' -count=1 -v`: 8 PASS.

- PROBLEM 1 (flow and memory map keep the old name): Fixed. `pathHolders` has "flow graph" (`MapFiles`, `flow.doc`) and "memory map" (`mm.m.MapFiles`) entries. `TestFlowOpenAfterRenameFindsTheFile` passes; `TestRenameReachesEveryPathHolder` renames a file, then a folder, then undoes it, and checks 20+ stored paths in all holders.
- PROBLEM 2 (the dirty-file warning lost after the toml message): Fixed. `TestRenameWarningIsNotOverwrittenByTheTomlMessage` passes: the status holds both the `side_follow_dirty` text and the toml text.
- PROBLEM 3 (Replace in Files after a rename): Fixed. `followFindFiles` moves `files`, `want` and the bulk undo; `TestReplaceInFilesFollowsRenameOfOpenFile` and `TestSkippedFilesMessageIsPlural` pass.
- Holders present and listing paths: marks (bookmarks and breakpoints), history, debug (session map, last-build map, infoOverride), toml, side files, git, tabs (docs, graphics, hex, disk models, split views), flow, memory map, xray, coverage, profile (analysis and timeline), problems (panel, lint, assistant tests, game tests, mark versions), find in files and bulk undo.
- Grep for stored paths not covered: scanned every struct field named `*File*`, `*Path*`, `*Dir*`, `*Rel*`, `*Abs*`, `*Doc*` of type string, `[]string` or `map[string]` in `internal/ui` (about 60). Uncovered: `oneShotBP.file` (probed, PROBLEM 2 above). Others are safe: `assistDoc.path/rel`, `lspDoc.path` (`lspSync` closes and reopens the document when the path differs), `crumbSeg.dir`, `gitPath`, `lpPath`, `gutDoc`, `markFile`, `markRel` (caches compared with the current value every frame), `bm.files` (line cache keyed by the new name after `MoveFiles`, asked again), `testLine.file`, `mcJob.path`, `checkRes.path` (worker results dropped when the document version differs), `explorer.dimDirs` (rebuilt on a reload), the dialog and tutorial fields (short-lived).

Totals of the re-check: 3 Fixed, 0 Not fixed, 0 Regressed. One holder is missing (PROBLEM 2 of this audit).

## Deletion follow-through (probe, real trash with a temp HOME)

Project with `main.asm` and `lib/util.asm`; `lib/util.asm` open with an unsaved edit, bookmark, breakpoint and a flow node on it; folder `lib` deleted from the explorer.
- The question names the unsaved file; the delete then shows `Deleted lib` and a toast with `Undo` and `Ask again`. No crash over 5 frames. The tab closes.
- The bookmark and the breakpoint stay in their lists (by design: Undo brings the file back). Undo gives `Restored lib`, reopens the tab with the unsaved text (`; hi` plus the source), and the bookmark and breakpoint are intact.
- Deleting `main.asm`, the only source of the target, gives `Deleted main.asm` and nothing more; I did not run a build to see the message.
- The flow panel after the delete: PROBLEM 3.

## Checked, no issue

- Undo Delete restores unsaved text and the tab (probe above, and `TestTrashUndoReopensClosedTab`).
- LSP document sync after a rename (path change closes and reopens in `lspSync`).
- The explorer, tabs and dirty-file warnings on delete (`openPathsUnder`, `dirtyPathsUnder`).

## Not checked

- Deleting a file named in `pagezero.toml` and the build message that follows; a breakpoint in a deleted file when a debug session starts.
- Local history after a delete (by code only: keys stay, so a restore of the file is possible).
- xray, memory map and coverage panels after a delete (read, not run).
- Windows and Linux (the trash probe skips Windows); Polish strings; the time between an outside change and the user noticing it on a real window (the probe used 30 frames, about 0.6 s, with no focus event).
