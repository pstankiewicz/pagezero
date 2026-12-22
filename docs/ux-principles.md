# PageZero UX principles

Every change to PageZero's interface follows these rules. They come from the
UX modernisation (f13), audits 2 to 11 and the owner's decisions. A reviewer
rejects a diff that breaks one of them. When a rule blocks a good idea, ask
the owner and record the decision here; do not break the rule silently.

## 1. Discoverable, not hidden

1. Every feature is a command with an id (`area.name`). It appears in the
   command palette, and in a menu when it is used often. A feature that only
   exists as a key or a gesture is not done.
2. Menus show the key that really fires the command on this OS and in this
   keymap preset. A test checks that every shown key fires its command.
3. A new command gets a default key only when it is used often. Check that
   the key is free in every keymap preset (Default, VS Code, JetBrains, Vim
   mode) on macOS, Windows and Linux, and that the OS or the window manager
   does not take it.
4. On macOS, IDE keys use Cmd. Ctrl only where it is the Mac convention
   (Ctrl+Tab) or the C64 CTRL key.
5. A disabled command says why. `cmdState` gives the reason, and the menu,
   the palette and the tooltip show it ("Open a project first").
6. A new feature appears in the manual, the CHANGELOG (Unreleased) and, when
   it changes a workflow, in the matching tutorial or hint.

## 2. Speak the user's language

1. Every UI string goes through i18n, in English and Polish TOML locales.
   No string is built by concatenating translated pieces; use one template
   with named fields.
2. Polish uses the right plural forms (1, 2-4, 5+, with the teens rule).
   Use the shared helper; do not write "element(y)".
3. Polish keeps English loanwords that developers really say: sprite,
   snapshot, breakpoint(y), rebase, commit. Do not invent Polish terms.
   Menu titles and verbs are translated.
4. English says "cursor", not "caret".
5. Messages name the thing and the next step: "VICE is not set. Open Tools
   to locate it." with an "Open Tools" action. Never "Set tools.vice in the
   settings". No raw config keys, Go errors or stack traces in the UI; raw
   tool output goes to the Output panel.
6. Errors from external tools are shown in the user's language around the
   tool's own text, which is quoted and capped in length.

## 3. Feedback for every action

1. Every action gives visible feedback within one frame: a state change, a
   status line, a toast or a progress indicator.
2. Long work (over about 300 ms) shows progress and can be cancelled. The UI
   thread never waits on a process, a socket or the disk.
3. A toast carries at most two actions and one of them is the obvious next
   step ("Undo", "Open Tools", "Show"). Toasts do not stack up for one cause.
4. Adding something to a panel (a watch, a bookmark, a breakpoint) shows the
   panel or says where it went.
5. Empty panels explain what fills them and offer the command that does.

## 4. Safe by default

1. Destructive steps can be undone, or they ask first. Prefer Undo over a
   question. A question names the objects and the count ("Delete 3 items?").
2. "Don't ask again" never covers a bulk step, and it can be reset in
   Settings.
3. Nothing runs, downloads or installs without a click that says what, from
   where, under which licence and to where.
4. Project files never name programs to run. Paths from a project never
   leave the project root. Sockets and monitors listen on 127.0.0.1 only
   (the documented Xemu exception on Windows aside).
5. Unsaved work is never lost: closing, quitting and switching projects
   ask, and the local history (when present) keeps a copy.

## 5. Consistent look and layout

1. Use the shared kit: the shared button, field, list, card, toast and
   empty-state components, theme tokens for colours, spacing and type, and
   Lucide icons (embed only the ones used, attribution in
   `THIRD_PARTY_NOTICES.md`). No hard-coded colours or private painters.
2. Every theme is checked: text and icons meet contrast on every used pair
   in every shipped theme, light and dark.
3. Layouts work from 600 dp wide to 4K, at 100 % to 200 % scale. Text wraps
   by measured width; long monospaced rows end with an ellipsis, never a
   hard clip. Button rows wrap instead of overflowing.
4. One term per thing across the menus, palette, manual and tutorials.
5. Icon-only buttons have a tooltip and an accessible name.
6. Motion is short, stops when idle and honours Reduce motion.

## 6. Keyboard first, mouse friendly

1. Everything a mouse can do, the keyboard can do. Dialogs: Enter confirms,
   Escape cancels, Tab moves in reading order, arrows move in lists.
2. Focus is always visible and returns where it was after a dialog or a
   panel closes. Opening a panel by a command (menu, palette or key) moves
   focus into it; restoring the layout at start does not. A panel that
   follows the caret, such as F1 help, keeps the keyboard in the editor.
3. Clicking a row selects it; double click or Enter acts on it. The file
   explorer and the Find in Files results are exceptions by IDE convention:
   a single click opens the file or the hit. So are the viewer-like tables of
   the debug dock, which jump on one click and say so in the manual: the
   symbols around PC in the Variables tab, the Raster timeline (its stages
   and routine rows), and the cells of the Disassembly and Memory views.
   The command palette, the quick pickers and the cells of the Breakpoints
   tab also act on one click, by convention, like buttons and fields. The
   Rewind tab does not: a click selects a point, a double click or Enter
   restores the machine. The Frame X-ray table does not either: a click
   selects a cell, Enter or a double click opens its source.
4. Screen readers get names, roles and states for every new control.

## 7. Fast and light

1. Keep the budgets: startup 400 ms, RAM 75 MB without a project and 120 MB
   with a 50-file project, idle CPU 0.5 %, idle frame rate 0.5 fps, key p99
   8 ms, binary 40 MB. Usability comes first: raise a budget with the
   owner's consent rather than cut a feature, but never leak memory. Soak
   tests stay green.
2. Nothing animates, polls or redraws while the window is idle. A live
   view polls only while it is visible and the target runs.
3. Work on input is linear. No regex that can go quadratic. Input from
   files and processes is capped and parsed defensively.

## 8. Fits the C64 developer

1. Show C64 facts where the user looks: addresses, cycles, bytes, raster
   lines, banks. Numbers accept `$`, `%`, `0x` and decimal everywhere.
2. Work with the user's toolchain and files; never lock data in a private
   format. Exports are plain text or standard C64 formats.
3. Cross-platform from day one: Windows paths and drive letters,
   backslashes, CRLF, case-insensitive file systems.
4. Real-machine and real-tool behaviour is tested with real VICE (with
   `-sounddev dummy`) where a test can do it; what was not tried on a real
   system is written down in the manual's "What was and was not verified".

## 9. How a change is checked

1. `go run ./tools/verify` is green, with the bench for a merge to the
   integration branch.
2. Tests cover the command, its disabled reason, its key on every OS, both
   locales and narrow and wide layouts.
3. Screenshots for the docs show only PageZero's window, made from synthetic
   data, and are checked for personal data.
4. The reviewer checks the diff against this document and lists every rule
   it touches.
