# Audit 49, area B: editor core and loaders (1.5.0)

Branch f80-audit-b from f28-int (fb502a59). Read-only audit. Probes were temporary tests and fuzzers (zz_probe49b_*_test.go in internal/editor/buffer, internal/editor/document, internal/lang, internal/project, internal/settings, internal/ide), deleted before this commit. Model: docs/audit/audit48-area-c.md. The run is partial (the turn budget ended); see "Not checked". The machine was loaded (load average about 30), so timings use process CPU time (getrusage), best of 3, GC at 200 %.

## Totals

BUG 2, PROBLEM 4, PROPOSAL 3.

## Findings

### B49-B1 BUG (M) Undo and Redo of a big paste grow the buffer's add array by the paste size every time
internal/editor/buffer/buffer.go:366-395 (`replace`) and :426 (`insert`: `b.add = append(b.add, text...)`), used by `Undo` and `Redo` (undo.go, `b.replace(c.at, ..., c.removed|c.inserted)`). Text is only dropped from `add` by `compact`, which runs only when the piece count passes 2048 (buffer.go:472). Undo and Redo keep the piece count at about 3, so nothing compacts. Probe: a 1 MiB paste, then 300 times Undo and Redo: `len(b.add)` = 301 MiB with 3 pieces. Scenario: a user pastes a large block, undoes and redoes it a few times while comparing; RAM goes up by the block each time, and stays up until 2048 pieces exist. Same for any big Replace All that is undone and redone. Fix: compact when `len(b.add)` is more than twice `b.size` plus a floor (for example 4 MiB), checked at the end of `replace`; or make Undo and Redo point the piece at the text already in `add`.

### B49-B2 BUG (M) A FIFO opened as a file or as pagezero.toml hangs the IDE: the file is opened before it is checked
internal/editor/document/document.go:53 (`Open`: `os.Open(path)`, the regular-file check on the handle comes after, at :61) and internal/project/project.go:437 (`Load`: `os.Open` of `pagezero.toml`, no type check at all). Opening a FIFO for reading blocks until a writer appears. Probes: `document.Open` on a FIFO named `pipe.asm` and `project.Load` on a folder with a FIFO named `pagezero.toml` did not return in 3 s. The callers are on the interface path (internal/ui/commands.go:835 and ui.go:652, folder open). Scenario: a folder from a zip or tar (they keep FIFOs; git does not) is opened, or a FIFO in the tree is clicked; the window freezes. Same class as B47-B1 and C48-B1. Fix: the shared helper proposed in B47-B1 (`fsutil.OpenRegular`: Lstat, refuse non-regular, open with O_NONBLOCK, Stat the handle), used in both places. The same pattern, not probed: internal/settings/settings.go:554 and internal/ide/keymap.go:1189 (user's own config folder, so low risk).

### B49-P1 PROBLEM (S) Pascal and Forth colour a block comment as open when it closes after byte 4000 of the line
internal/lang/pascal/scan.go:76-77, internal/lang/forth/scan.go:159-160 and internal/lang/comal/scan.go:96-97 cut the line at `maxLine` = 4000 bytes. Probe: `{` + 5000 spaces + `}` in Pascal (also `(*...*)`) and `( ... )` in Forth leave the lexer state "inside comment" after the line, so the following lines show as comment until another close appears (observed: line 2 `begin` has kind Comment). Only colours are wrong, nothing is lost. Fix: when the line is cut, finish the state by scanning the rest for the closing delimiter only (a linear skip, no tokens), or compute the exit state from the whole line.

### B49-P2 PROBLEM (S) A UTF-8 BOM makes the first line mis-coloured in every lexer
The buffer keeps the BOM (EF BB BF) as three bytes of line 0 (round-trips on save, which is right), but no lexer skips it. Probe: with a BOM, `start: lda #1` loses the label colour, `10 print 1` loses the line-number colour, `#include <x.h>` in C turns into plain text and operators, `.org $1000` and `%import` lose the directive start. Scenario: a file saved by Windows Notepad or another editor. Fix: in `syntax.Highlighter.Line`/`stateAt` give line 0 to the lexer without the BOM and shift the tokens by 3. Whether each external assembler accepts a BOM was not checked.

### B49-P3 PROBLEM (S) Undo history has no limit
internal/editor/buffer/undo.go (`Edit` keeps `removed` and `inserted` of every step; no cap on steps or bytes; only `ClearHistory` empties it). Probe: 200 times paste 1 MiB then delete it: 400 steps, 400 MiB of history, plus 200 MiB in `add`. Scenario: a long session with big pastes, or Replace All over a large file; the memory budget (75 MB, 120 MB) and the soak tests do not cover large edits. Fix: drop the oldest steps when the history passes a byte budget (for example 64 MiB) or 10000 steps, keeping `clean` consistent (set it to -1 when the saved state is dropped).

### B49-P4 PROBLEM (S) Mixed line endings are rewritten on save
internal/editor/buffer/buffer.go:105-144 (`normalize`) turns CRLF, lone CR and LF into LF and keeps one dominant style for `Encode`; probe: `"a\r\nb\rc\nd"` loads as LF with `mixed` true and saves as `"a\nb\nc\nd"`; `"a\rb\rc\n"` saves as `"a\rb\rc\r"`. The mixed flag exists and the UI reads it (ui.go:664, dialogs.go:293), so this is a known and flagged choice; the finding is that the save changes bytes of lines the user did not touch, and a lone CR inside a CRLF file (a binary-ish string) is converted. Fix, if wanted: ask on the first save of a mixed file (a "keep as is" choice needs per-line endings in the buffer, which is larger). Left as the owner's decision.

### B49-R1 PROPOSAL (S) B46-R1 still open: the graphics editors take their keys from fixed values, not keymap.toml
Confirmed. internal/ui/gfxed/layout.go:66-67 (the carry-over said :65) filters `Z` (with Shift), `Y`, and also `S`, `C`, `V` with `key.ModShortcut`; layout.go:208-221 runs Undo, Redo, Save, Copy and Paste on them; bars.go:317-318 builds the tooltips from the literal `Z`. `OwnsKey` (layout.go:59) names only F8. A user who rebinds `edit.undo`, `edit.redo`, `edit.copy`, `edit.paste` or `file.save` in keymap.toml still gets Cmd+Z, Cmd+Shift+Z, Cmd+Y, Cmd+C, Cmd+V and Cmd+S in a graphics editor, and the tooltip shows the old key. Cmd+Y (redo) is in no menu or tooltip. The Edit menu route works. Scope is wider than the carry-over (five keys, not two). Fix: ask `s.keymap` for the key of those five commands (the `KeyText` hook exists, editor.go:233) when building filters and tooltips, and drop or show Cmd+Y.

### B49-R2 PROPOSAL (S) keymap.toml ignores unknown top-level keys and tables without a word
internal/ide/keymap.go:1134 decodes with no `Undecoded()` check (project.go:483 and settings.go:580 do report them). A typo such as `[key]` for `[keys]` or `Preset =` gives the default keymap and no warning in the second result. Fix: add the undecoded keys to `warn`. A 256 KiB file with thousands of bad keys also gives thousands of warnings; cap the list (for example 50) when it is shown.

### B49-R3 PROPOSAL (S) CheckRelPath lets `CONIN$`, `CONOUT$` and superscript COM and LPT names through
internal/project/paths.go:30-37 (`ReservedName`) lists CON, PRN, AUX, NUL, COM1-9 and LPT1-9 only. Windows also reserves `CONIN$`, `CONOUT$` and `COM¹ ² ³` and `LPT¹ ² ³`. Impact is low (a project file naming such a source fails on Windows with a plain error). Fix: add them to the table.

## Fuzzed (go test -fuzz, 60 s each, -parallel 2, machine loaded)

All passed, no crash, no hang. Oracle for the lexers: no panic, same output on a second call, tokens ordered, inside the line, valid kinds; lines split at `\n` with the state carried over.
- Lexers, 21 targets: 6502 assembly, Prog8, durexForth, COMAL, Pascal, Logo, Turbo Rascal, C, BASIC for the dialects V2, Simons, TSB, TSB neo, BASIC 3.5, BASIC 7, X16 and BASIC 65, Structured BASIC for V2, Simons, TSB, BASIC 3.5 and BASIC 65. Executions per run ranged from 18 thousand (BASIC dialect lexers, slow under load) to 2 million.
- `project.parse` (random pagezero.toml, root a temp folder, fold on): after a successful parse every Output, Sources, IncludeDirs, Files.Path and Chips.Path must pass `CheckRelPath`. No unsafe path accepted.
- `settings.Parse` followed by `Validate`: no panic.
- `ide.ParseKeymap`: no panic, never a nil keymap.

## Timing (process CPU time, best of 3)

One line, lexed once, 256 KiB / 512 KiB / 1 MiB, worst of 36 patterns (letters, digits, open string, open comment openers, brackets, colons, control codes, dollar and percent numbers, keywords, tabs and others). Every lexer is linear: the worst growth for a doubling was 2.9 times (Prog8, noise), most 2.1 to 2.5.
- 6502 assembly: 1 MiB worst 32 ms
- Prog8: 26 ms
- Turbo Rascal: 31 ms
- C: 28 ms
- BASIC V2: 132 ms; Simons 149 ms; TSB 144 ms; TSB neo 144 ms; BASIC 3.5 41 ms; BASIC 7 43 ms; X16 45 ms; BASIC 65 52 ms
- Structured BASIC: about 180 to 230 ms per MiB for every dialect (it copies the line into a string first); linear
- durexForth 0.25 ms, COMAL 0.1 ms, Pascal 0.4 ms, Logo 0.09 ms (these four cut the line at 4000 bytes, see B49-P1)

Many short lines (58 bytes each), 100k lines / 200k lines, CPU:
- 6502 assembly 14 / 29 ms; Prog8 11 / 22 ms; C 29 / 59 ms; Logo 31 / 61 ms; Turbo Rascal 31 / 62 ms; Pascal 58 / 120 ms; COMAL 67 / 132 ms
- BASIC V2 317 / 614 ms; Simons 369 / 744 ms; TSB 369 / 754 ms; TSB neo 366 / 727 ms; BASIC 3.5 77 / 155 ms; BASIC 7 97 / 191 ms; X16 78 / 152 ms; BASIC 65 93 / 191 ms
- durexForth 235 / 445 ms
- Structured BASIC 500 to 630 / 1020 to 1270 ms for every dialect
All double with the size. Note: the first colouring of the end of a big file walks every line above it once (`Highlighter.stateAt`), for example about 0.3 s for 100k BASIC V2 lines and about 0.5 s for Structured BASIC, on the interface thread; a 64 MiB file (the open limit) of short lines would be tens of seconds. Not measured on a real window.

Buffer (internal/editor/buffer), 100k / 200k / 400k lines of 9 bytes: `New` 2.8 / 5.6 / 11 ms; `Line` for every line 7 / 17 / 36 ms; 20000 random one-byte edits 213 / 350 / 468 ms; 20000 undo steps 943 / 679 / 647 ms. A single line of 0.5 / 1 / 2 MiB: 2000 edit+`Line(0)` pairs 0.72 / 1.14 / 1.95 s (the copy of the line dominates; linear).

## Checked, no finding (read)

- Buffer: edits, `Slice`, `LineOf`, `LineStart` walk the pieces (at most 2048); `compact` bounds them. CR, CRLF and mixed input normalise to LF and round-trip per the dominant style (probe above); `Edit` normalises pasted CR. NUL bytes and UTF-16 or UTF-32 BOMs make the document read-only and never saved (document.go `NotText`); invalid UTF-8 and Latin-1 stay as bytes and round-trip.
- Load: regular-file check (after open, see B49-B2), 64 MiB cap with `LimitReader`, atomic save with temp file and rename, links kept.
- Project, settings, keymap: 1 MiB, 1 MiB and 256 KiB caps with `LimitReader`; unknown keys reported for the project (with a separate message for keys that name programs) and for settings; project paths go through `CheckRelPath` (no absolute, `..`, backslash, colon, UNC, device names, trailing dot or space, control characters, over 512 bytes, invalid UTF-8) and `resolveIn` (symbolic links resolved, `within` check, case folding on Windows and macOS). Existing tests cover these.
- Multi-cursor: undo groups with `BatchSel`, merge limit `maxMergedChanges` = 16384; `clean` bookkeeping is consistent in `Edit`, `merge`, `JoinSince`.
- Highlighter: dirty spans are merged and the repair stops when the state matches, so one edit does not re-lex the file.
- Find: RE2 (linear), pattern cap 1000 bytes, 10000 matches.

## Not checked

- Rendering (Gio text shaping) of a 1 MiB single line or a 64 MiB file: no GUI was started; only the lexers and the buffer were timed.
- The Vim mode (internal/editor/vim), the macros, folds, wrap and minimap code under internal/editor/view for quadratic behaviour with many carets or a huge file: read only in part.
- langedit providers (internal/langedit) and the non-lexer scanners of the language packages (symbols, assist, lint) on long lines and deep nesting.
- Deep nesting of block comments: no lexer nests (Pascal, C and the others use one level), so there is no depth to overflow; the Structured BASIC `depth` counter (sbasic/scan.go:332) was read only.
- Windows-only behaviour (drive letters, reserved names beyond the table, short names) was reasoned from the code, not run on Windows.
- Settings fields that hold paths (trackers, packers, images, extra dirs) were fuzzed only for no panic, not for their use of the paths.
- External assemblers' handling of a BOM (B49-P2).
