# Plan to release 1.0

The owner decided (2026-12-06) that 1.0 ships only after every requirement of
`docs/spec-pl.md` is implemented. The first audit pass
(`docs/audit/audit-1.0-pass1.md`, 183 requirements: 119 done, 27 partial,
30 missing, 6 deviate) lists the gaps. A final audit pass on the release
branch comes before the release, and the owner reads it before publishing.

## Work packages (one agent and one branch each, at most 3 at a time)

| # | Branch | Content | Status |
| --- | --- | --- | --- |
| 0 | f4-sid-vice | SID engine against VICE (synced harness, jams, scan) | done (26c55f9; PSID volume, 302 constant) |
| 1 | f5-find-replace | find/replace, find in files | done |
| 2 | f5-disk-images | d64/d71/d81/t64/tap, disk tab, explorer as folder | done |
| 3 | f5-git | Git panel, `.gitignore` in templates (new owner requirement) | done |
| 4 | f5-fixes | audit rule violations (uncapped java output, English-only messages, `err.Error()` in UI), `.prg8` icon, TestLinear race factor, flaky TestStepLineLetsTheProgramRun, manual §24/§25 fixes, breakpoints saved in the session, C lexer, debugger UI for stop on BRK/IRQ/NMI, run to raster, step frame, sprite pointer export in the UI, 6502 panel breakpoint on the address | done |
| 5 | f5-nav | go to address / BASIC line, Ctrl+T symbols, project-wide definition/references/completion, inlay hints, gutter columns for KickAss/ca65/DASM/C/Prog8 | done |
| 6 | f5-editor | built-in C64 font, PETSCII glyphs and typing, asm column alignment, structured BASIC formatter | done |
| 7 | f5-vim | Vim mode (spec section "Vim mode") | done (c6c447a) |
| 8 | f5-vice | hot reload, snapshots (command, key, list in the project), live-preview measurement | done |
| 9 | f5-build | exomizer and packers, `.prg` inspector, incremental build with a dependency graph | done |
| 10 | f5-tools | table generator, raster bars, scroller/PETSCII converter, calculator, hex editor, `.prg` disassembler, 6502 performance lint | done (4df3274) |
| 11 | f5-gfx | FLI/AFLI/IFLI/NUFLI, tiles and maps with CharPad `.ctm`, multiplexer preview, runnable `.prg` export, text screen `.c` export, `.ctm`/`.prg`/`.bin` editors, graphics tabs in a split | done (f5-gfx-ui 272a394, f5-gfx-fli f8c8f33, f5-gfx-more, f5-gfx-disp) |
| 12 | f5-debug | memory heat map and memory as graphics, watch expressions, BASIC variable watchpoint, data marking in the disassembler, C locals | done (1594f78) |
| 13 | f5-help | F1 help with examples, BASIC abbreviations and common errors, opcode pitfalls, Polish opcode titles, directives, oscar64 and Prog8 help | merged into 21 |
| 14 | f5-dialects | BASIC 3.5 / 7.0 words via `#dialect` | done (ffcedf1) |
| 15 | f5-machine | machine profile owns I/O registers, graphics modes, BASIC tokens, memory docs | done (f5-machine 8b7ef3f, merged into release-1.0) |
| 16 | f5-project | single-file project package (`.pzproj`), portability check, settings dialog, `.sid` drag and drop, 1581 partition writing, REL files | done (cd892fc; Gio vendored with Wayland DnD fix) |
| 17 | f5-bench | RAM with a 50-file project, installer size in the bench | done (1c1ca83) |
| 19 | f5-assist-basic | BASIC assistant: static analysis while typing with quick fixes (Ctrl+.), runtime BASIC errors caught from VICE on every run, marked in the source with the cause, variable values and a proposed fix (owner, 2026-12-07) | done (5d3a865) |
| 20 | f5-assist-asm | the same for assembler and C: static checks with quick fixes, runtime JAM/BRK/stack overflow/jump into unloaded memory caught from VICE and marked in the source (owner, 2026-12-07) | done (9396e75) |
| 21 | f5-guide | step-by-step guidance (next-step hints, performance hints), F1 help with examples (merged with package 13), interactive tutorials for BASIC and assembler (owner, 2026-12-07) | done (9a25036) |
| 18 | release | integration of all branches, final audit, bench on a quiet machine, release 1.0 | integrated (release-1.0 1b1f0a2), audit done (docs/audit-1.0.md), waiting for owner review; then quiet-machine bench and release |

## Owner actions (agents cannot do these)

- Name check (trademarks, domains, GitHub module path).
- Run the packages once on real Windows and Linux desktops.
- Decision kept: no CI (Actions minutes used up), no notarization (no Apple Developer ID).
