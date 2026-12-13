# Plan: implement everything from UX audit 3

Source: `docs/audit/audit3-area-{a,b,c}.md` (status, bugs, new problems, proposals)
and `docs/audit/audit2-area-{a,b,c}.md` (the full description and proposal of each
task). Published summary: https://claude.ai/artifact/K94o38caonR9Jswjme1L5i

References:
- `A7` is audit 2 area A, task 7. `B22` and `C18` work the same way for areas B and C.
- `A-N3` is audit 3 area A, new problem 3, and `B-P5` is audit 3 area B, proposal P5.
- `C-B1` is audit 3 area C, bug B1.

## How the work runs

- Integration branch: `f15-int`, cut from main at 4ae0c48f.
- Each wave is one round of three agents, one per track:
  - track A: start, projects, settings, editor, help;
  - track B: build, run, debug;
  - track C: graphics, SID, disk, Git, tools.
  This split keeps the agents mostly in different files.
- Each agent works in its own worktree, on a branch named `f15-w<wave>-<a|b|c>`, cut from the current `f15-int`.
- Each agent finishes with `go run ./tools/verify -bench=false` green.
- After each wave:
  1. Merge the three branches into `f15-int` with `--no-ff`.
  2. Run the full `go run ./tools/verify` with the bench (screen awake, no orphan VICE).
  3. Push the branches.
- Every UI string goes through i18n, in English and Polish. Mac shortcuts use Cmd.
  Menus show the real bindings. Add a CHANGELOG entry under Unreleased. Update the
  manual where behaviour changes.
- Budgets stay as they are: start 400 ms, RAM 75/120 MB, idle CPU 0.5 %, binary 40 MB.
  The soak tests must stay green.
- After the last wave, audit 4 re-checks everything. Merge `f15-int` into main only after that.

## Wave 4: bugs and short fixes with high value (all effort S)

Track A (`f15-w4-a`):
1. Settings dialog (BUG, A-N1/A-N2):
   - Remove the dead text field and the Save button.
   - Enter and Space toggle or open the selected row; Left and Right cycle its values.
   - Widen the label column so "Fast boot of Logo, COMAL..." fits.
   - Clicking a row only selects it.
2. Start screen (A-N3/A-N4):
   - Do not show the command-line tip in the status bar.
   - Hide the hint toast while the start screen or a tutorial is shown.
   - Typing on the start screen must not silently turn it into an Untitled editor.
   - Explorer: "Open Folder" plus "New Project".
3. Keys (A-N5): Mod+Shift+N for New Project and Mod+Shift+O for Open Folder (check
   both are free in every keymap preset). Language goes back to the top level of
   the View menu (A31 regression).
4. Tutorials reuse one folder, `~/PageZero Projects/Tutorials/<id>`, with a "Start
   over" choice (A-N6).
5. Messages (C-N1): every "Set tools.X in the settings" text, about 25 in en.toml
   (lines 242, 532, 557-564, 1096, 1110, 1388, 1572, 2608, 3580...), points to the
   Tools window, with an "Open Tools" toast action where a toast is shown.
   The VICE-missing status line no longer starts with the config key (A2).

Track B (`f15-w4-b`):
1. Restart after a refused Apply runs the old build (BUG, B-P1):
   - Restart rebuilds when any source changed.
   - A refused apply updates the last build result.
   - The same holds under the debugger.
   - Fix the manual text.
2. Debug menu top group: Stop, Restart Program and Apply Changes. Both toolbars get a
   Restart button. The plain-run toolbar also gets Apply Changes (B-P2, B-P3).
   Submenu parents are greyed when every child is disabled (B-N4).
3. B-P4/B-P5:
   - F5 while a program runs says "Already running" with the Pause key.
   - Step buttons go in the order Over, Into, Out.
   - "Debug: Switch Target" becomes plain wording.
   - Drop the "stopwatch: no count" line and the "Ready  Stopped" duplicate.
4. MEGA65 Windows warning: once per IDE run (B7, B-P6).
   - Ultimate items move into a Build submenu.
   - A KindUltimateFailed toast offers "Test connection".
   - The Run label shows Ultimate when Ultimate is on.
5. Dock splitter (B-P13): fix the overshoot when several drag events arrive in one frame, and add a visible grip on hover.
   - Add to Watch and Break When Changed give feedback: a status line, and the panel is shown (B-N8).

Track C (`f15-w4-c`):
1. Project gate (BUG C-B1): `gfx.new`, `gfx.insertBinary` and `sid.addToProject` are
   disabled without a project and give the reason through cmdState.
2. Git:
   - Run the save question before the "nothing staged" exit (BUG C-B2).
   - Grey out Delete for the current branch and for remote branches (C-B3).
   - After a commit while ahead, offer Push in a toast (C27).
   - Refresh the header after commit and push.
3. Machine selector:
   - Add palette and menu commands for machine, RAM expansion and video standard,
     using the same decision function as the selector.
   - Translate "none" and "+8k" through i18n.
   - Give a reason while busy.
   - The video standard text says it applies at the next start (C-N5, B-N5, B-N6).
4. Graphics exports:
   - Every export and Save (PRG, pointers, C, .ctm, .spd/.koa) sets the Insert !binary offer.
   - Prefill paths with `assets/` or `build/` and the file stem.
   - After Insert or Add to project, show the target file (C-P1..P3, C-N3, C-N4).
5. Group the disk toolbar (File, Order, Disk, Run) and hide buttons that do nothing
   for tape (C23, C25).
   - SID play/pause/stop get default keys, and the HVSC list gets an `A` key for Add to project (C17).
   - The palette gets a "Settings" category (C-N7).

## Wave 5: the rest of the S items

Track A:
- A6: recents in the palette ("Open Recent..."); ask about trust when a folder is opened.
- A8: Open File... on the start screen.
- A11: greyed Close Folder gets a reason.
- A16: tab menu gets Close to the Right, Close Saved, Copy Path and Reveal in Explorer.
- A17: Aa, W and .* find options are remembered in session.json; the find history works with Up and Down.
- A23: the status bar shows the caret count with multiple carets.
- A25: Close Editor Group gets a key.
- A26: Settings gets a Word wrap row.
- A27: Vim mode shows a notice on first use.
- A32: hint toasts get action buttons; a "Next step" palette command.
- A5/A27 leftovers:
  - Tab in New Project moves focus instead of opening the native folder dialog;
  - the expansion choice becomes a dropdown;
  - the full target path is shown;
  - built-in templates get badges.
- A-N10: a palette prefix typed before a file name does not hijack the search when nothing matches in that mode.
- A22: greyed rows show their real reasons, not "not available now", and sort below enabled rows.

Track B:
- B3: Build button while debugging.
- B10: raise the PageZero window on a breakpoint stop (setting, on by default).
- B13: step order (if not finished in wave 4).
- B20: profiler gets a "counting since start" note, a single Profile toggle and clearer menu text.
- B25: Code Coverage Record toggle, one click.
- B29: toasts do not cover dock actions.
- B2: the Problems panel closes after a clean build if it was opened automatically.
- B-N10: the memory editor leaves edit mode on blur.
- B-N11: hover on a drive-code label while the Computer is the target says so instead of reading the wrong memory.
- B-N13: remember the MEGA65 acknowledgement for the session.

Track C:
- C9: "Charset project" gets a clearer name; add a $D018 helper.
- C6, C-N10: a remembered "hex" answer gets a "Change type" action on the hex tab.
- C16: Open Graphics File gets Browse... (OS chooser).
- C7: tile export with an unsaved .ctm asks Save As first; Include defaults to the project dialect.
- C19: relocate gets an Open Tools action.
- C21: Tracker row gets Locate tracker....
- C24: disk view gets a separator legend.
- C22: New Disk Image can make a T64.
- C30: one-click Stash with a default message.
- C34: the table generator remembers its fields.
- C37: Tools > Scripts > New Script... uses the manual's template.
- C2: Live editing is remembered per session, with a status chip.
- C33: calculator gets a default key; Insert in decimal or hex as chosen.
- C17b: HVSC browser gets Copy path and a footer hint for Add to project.
- C-N9: graphics keys in Vim mode get alternatives for H and L; tooltips match.

## Wave 6: import and debugger flows (M)

Track A:
- A9: Open .prg as Project becomes one options dialog with remembered defaults (5 dialogs down to 1).
- A10: C64 Studio import moves to File > Import:
  - suggested destination;
  - report toast that opens IMPORT.md.
- A3: Examples filters become dropdowns, remembered, with the temp-copy notice.
- A33: narrow window:
  - make sure the menu-bar overflow button draws (420 px shot);
  - collapse the explorer automatically below about 600 px.

Track B:
- B11 and B12 (B-P7):
  - the gutter menu gets Ignore count and Log message;
  - the condition prompt shows a syntax hint;
  - logpoints get their own gutter marker.
- B14 (B-P8): Debug to Here from a cold start.
- B15: Memory tab right-click gets Add to Watch and Break When Changed; watches update while running.

Track C:
- C3 (C-P1): Import PNG as sprite:
  - remembered import settings;
  - Apply opens a prefilled Save;
  - a sprite sheet is cut into frames;
  - the Insert !binary offer follows.
- C4: import bitmap, save and show it in one flow.
- C9: PETSCII/text screen gets an assembly include export.

## Wave 7: settings, tools window and editors (M)

Track A:
- A12: Settings:
  - categories;
  - editor options (word wrap, vim, inlay hints);
  - emulator options;
  - "Open settings.toml".
- A13/A14 (A-P Tools): Tools window:
  - filter box;
  - a "required by this project" group;
  - an editable path for Locate;
  - resume of the last failed build after installing any tool;
  - the VICE bar's single button installs VICE directly.

Track B:
- B16 (B-P10): Memory:
  - address field instead of a prompt;
  - Page Up/Down;
  - Live preview toggle in Settings;
  - Auto-apply on save toggle with a status chip (B9).
- B18: reverse debugging:
  - Undo Last Step;
  - explain missing buttons.
- B19 (B-P9): snapshots:
  - inline name prefilled;
  - ellipsis and tooltip for notes.

Track C:
- C10, C11: FLI panel clipping; key for the next conflict in Convert FLI.
- C13, C14, C15:
  - the sprite pointers tool inserts its result;
  - animation table helper;
  - multiplexer helper.
- C20: SID keyboard to SFX.
- C35: Text to PETSCII.

## Wave 8: panels and larger tools (M to L)

Track A:
- A15: explorer:
  - header actions (New File, New Folder, Collapse All, Refresh);
  - create, rename and delete in place;
  - Duplicate.
- A18: Find References as a panel that stays open.
- A28: F1 help panel.
- A29: encyclopedia as a dock panel.

Track B:
- B21 (B-P11): one Capture frame button for timeline and VIC.
- B24: heat map:
  - segmented control;
  - no registers column.
- B23: drive code UI.
- B33: BASIC and cartridge defaults.

Track C:
- C26: REL file as one form.
- C31: Git History split view.
- C22: disk target in templates:
  - "built by target X" banner;
  - Add to build target.
- C17b: SID mini player in the panel header.

## Wave 9: the largest items (L)

Track A:
- A21: Replace in Files:
  - per-match replace;
  - undo for files on disk.
- A20: Rename Symbol:
  - local and scoped asm labels;
  - undo for closed files;
  - a Mac key without Fn.
- A24: folding by assembler structure.
- A30: theme preview.

Track B:
- B27, B28 (B-P12):
  - `@test` gutter run/pass/fail;
  - Stop Recording button for game tests.
- B30: dock group keys and a Variables panel.
- B32: C locals in hover.

Track C:
- C32: conflict lens in the editor.
- C21: tracker round trip.
- Any C item left from waves 5 to 8.

## After wave 9

- Audit 4: three agents re-check every item above against the code.
- Fix what audit 4 finds.
- Full verify, then merge `f15-int` into main and push.
