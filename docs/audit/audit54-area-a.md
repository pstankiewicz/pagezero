# Audit 54, area A: debugger panels in the UI (1.5.0)

Branch f92-audit-a from f28-int (4cba6e8e). Read-only audit; product code unchanged. Probes were temporary tests (zz_probe54a_regs_test.go in internal/ui, using the debugRig/memRig harness with the fake idetest.Session and the textSpy hook), deleted before this commit. Model: docs/audit/audit53-area-a.md. The GUI was not started. Audits 46-47 (debugger internals, VICE monitor client) were not repeated. The run is partial (see "Not checked").

Method: read internal/ui debug.go, dock_panels.go, dock_panels2.go, dock_regs.go, dock_memedit.go, dock_memaddr.go, dock_rewind.go, dock_watch.go and the dispatch in layoutTab, plus docs/ux-principles.md. Probes: flag toggles from the register cache; register prompt while the program runs; breakpoint list with a long condition, a long log text and a non-ASCII file name; the Memory tab at the top of the address space (view at $FFF0, write at $FFFF, End key); the VIC tab while the program runs; a long watch expression; EN/PL key parity of the locale files (equal).

## Totals

BUG 2, PROBLEM 3, PROPOSAL 0. (Severity S/M/L: S small, M medium, L large.)

## Findings

### A54-B1 BUG (M) A breakpoint with a non-ASCII file name shows an invalid UTF-8 location in the Breakpoints tab
internal/ui/dock_panels2.go:262-264. `loc` is cut by bytes: `if len(loc) > 22 { loc = "…" + loc[len(loc)-21:] }`. The limit counts bytes, not runes, and the slice can start inside a multi-byte character. The next branch (drive unit, line 267-269) already uses runes.
Probe: breakpoint at `zażółć/gęślą_jaźń_dłuuuuuuga_nazwa.asm:7` (22 runes, 24 bytes). The text handed to the painter was `"…\x82uuuuuuga_nazwa.asm:7"`, `utf8.ValidString` false. A name with 22 runes or fewer but more than 22 bytes is also shortened for no reason.
Scenario: Polish users name files with ą, ę, ł, ó. The row shows a replacement glyph and loses the start of the name; a screen reader gets the invalid string as the row's text.
Fix: count and slice runes (`[]rune(loc)`), the same as the drive branch; better, one helper that clips to n columns from the left with "…".

### A54-B2 BUG (M) The VIC tab is drawn twice while the program runs: the VIC panel and the "Running" empty state on top of it
internal/ui/dock_panels.go:165-166. `case tabVIC: s.layoutVIC(pp, r)` has no `return` (its neighbours `tabProfile`, `tabTimeline`, `tabSnapshots`, `tabCoverage`, `tabRewind` do). Control falls out of the switch to `if !s.dbgStatus.Stopped() && !(d.have && d.liveSnap && s.liveTab())`, which draws `emptyRunning` over the same rectangle.
Probe: debugRig, F5, `selectTab(tabVIC)`, two frames, textSpy on. In each frame the painter received both the VIC texts ("VIC lines", "Capture frame", "Press the camera button (Capture frame): ...") and then "Running. The panels fill in when the program stops." and the "Pause" button. After a capture the VIC table is drawn and then the empty state is laid over it.
Scenario: the user opens VIC lines while the program runs (or after Continue): two texts and two sets of zones overlap, the Pause button of the empty state sits on top of the Capture row, and screen readers read both. Stopped, the code falls through harmlessly (the second switch has no VIC case), so tests at a stop do not see it.
Fix: add `return` after `layoutVIC`; add a test that counts the texts of the VIC tab while running.

### A54-P1 PROBLEM (M) Breakpoint and watchpoint rows draw their condition and log text over the neighbouring columns
internal/ui/dock_panels2.go:280, 297, 332 (and 353). The columns are fixed (cCond 27, cSkip 46, cLog 54, cDel 71) but `pp.cols` gives each text the width `(len+2)*cw`, so a long text is not clipped to its column; the painter only stops at the right edge of the dock (principle 5.3: long monospaced rows end with an ellipsis, never overlap or hard-clip).
Probe: breakpoint with condition `A==$10 && X>5 && peek($d020)==1` and log `hello {A} and {X} and a long message text`. Texts drawn: `"if A==$10 && X>5 && peek($d020)==1"` (34 runes from column 27, so to column 63) next to `"skip 0"` at column 46, and the 45-rune log text from column 54, past `delete` at column 71.
Scenario: the condition hides or is mixed with the skip count; the log text runs under the delete button. The click zones are narrower than the text, so the row looks editable in a place where the click opens another field.
Fix: draw each cell with `pp.text(x, y, w*cw, ...)` so it ends in an ellipsis at its own width, and give the tooltip or the prompt the full text; at narrow widths drop the log column first.

### A54-P2 PROBLEM (S) The register keys and the flag toggle act while the program runs
internal/ui/dock_regs.go:456-505 (`regsKey`, `editRegisterAt`, `toggleFlag`). The checks are `c.valid` (the text cache) and `c.drive`; nothing checks that the machine is stopped, and the cache stays valid after Continue (it is only dropped when a new snapshot arrives). The cards are not drawn while running, so there is no mouse path, but with the Registers tab focused Enter and Space still work on the invisible selection.
Probe: stop, `Continue`, frame: `regs.valid` true, `Stopped()` false. `editRegisterAt(2)` opened the prompt (`prompt.active` true, status "Debugging: running."); `toggleFlag(0x01)` sent `SetRegister P` from the old value. debugger.Session.SetRegister refuses (ErrNotStopped, inspect.go:141-148), so no wrong write reaches VICE, but the user types a value into a prompt and then gets an error; the memory editor says why instead (`memEditBlock`).
Fix: use the same blocking reason as the memory editor (a disabled state with a reason) in `regsKey`, `editRegisterAt`, `toggleFlag`; drop `regs.valid` when the state leaves Stopped.

### A54-P3 PROBLEM (S) Two flag toggles before the next snapshot flip the flag once; a long watch expression is cut with no ellipsis
- internal/ui/dock_regs.go:500-508: `toggleFlag` sends `c.editP ^ mask`, where `editP` is the P of the last snapshot. A second toggle before the snapshot is read again sends the same value. Probe: two `toggleFlag(0x01)` calls gave `SetRegister P 37` twice (P was $24); the user's two clicks should return the flag to its first value. In addition ide.Debug.SetRegister (internal/ide/debug.go:609) runs each call in its own goroutine (`d.do`), so two register writes are not ordered either, unlike memory writes (`writeOrdered`). With a real VICE the window is the time of one refresh, so this is rare (key repeat, fast double click).
- internal/ui/dock_watch.go:86: `fmt.Sprintf("%-32.32s", text)` cuts a watch expression at 32 characters with no "…". Probe: the expression of 53 characters was drawn as `b($0400)+b($0401)+b($0402)+b($04` (32 runes); the rest is seen only after opening the prompt.
Fix: toggle on the value the UI last sent until the new snapshot arrives (or send a "flip" the session applies to the current P); use the shared ellipsis painter for the expression, with the full text in the tooltip.

## Checked and found sound

- Memory editing (dock_memedit.go, dock_memaddr.go): at the end of the address space the view at $FFF0 reads 16 bytes (`ReadMemory cpu fff0 16`), a write at $FFFF is sent once to `$FFFF`, the cursor stays on $FFFF, End puts the view at $FF60; writes carry the bank of the CPU view consistently with the read; two quick writes keep both undo steps (the existing tests cover rewind prompts, undo and redo, and large writes; not repeated); a stop with a new Seq drops undo, redo and pending writes; the editor leaves when the program runs, with a reason.
- Stale values: a snapshot of another generation is dropped and re-requested (`pollDebug`), `d.me.pend` and the register texts are reset when a read arrives, and frames while running make no calls to the session (existing test, confirmed).
- Locale files: en.toml and pl.toml have the same keys. Register, breakpoint and watch texts go through i18n.
- Screen reader names: register cells, flag cells (check role with state) and the memory address field have labels.

## Not checked

- Disassembly rendering and its mark/data prompts beyond reading `disasmKey`; the call stack's Measure button overlap in narrow docks; the I/O tab; the Variables and Locals tabs; the SID panel, CIA views and music memory map; heat map graphics (dock_heatgfx.go), profile, timeline and coverage panels; the snapshots list (layoutSnapshots in vice.go); the Rewind tab beyond reading it (selection by ID looked correct).
- Allocation per frame and large memory range performance were not measured (the memory page is bounded by the dock rows, 16 bytes per row; `memBytes` copies one slice per write only).
- Races between events and UI state were checked by reading only (all state is touched on the window goroutine; background reads deliver through `d.deliver`); no `-race` run with these probes.
- Layouts at the minimum window size were probed by text only, no pixel check; Polish strings were not measured in the columns.
- No keyboard-focus walk of every tab (principle 6.2) and no screen reader tree dump of the Points, Watch and Stack tabs.
