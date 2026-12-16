# Audit 14, area B: tools and views new in 1.5 (f27-int)

Status: DRAFT, re-check done, new scope in progress.

## Re-check of audit 13

- A13-P1 cmdState and menu check marks read settings.toml: FIXED. `uiFlags` cache (hardware.go hwUI, debugtoggles.go:35,57, machine_sel.go:178); `TestUIThreadReadsNoSettings` (uithread_settings_test.go) counts `settingsReads` over every command, check mark, the machine selector and 5 frames: 0 reads. Other call sites: see new items.
- A13-P2 Polish "cykli": FIXED. `cycles_one/_few/_many` (pl.toml:4796-4798), `s.plural("cycles", n)` at routineswin.go:301; plural_test.go:88 runs every cycle count of the library.
- A13-P3 Cancel of Record Animation: FIXED. progress.go:82 calls `askAnimCancel` (animcapture.go:73): "Keep recording", "Stop and save", "Throw away" (danger).
- A13-P4 option rows do not wrap: FIXED. `layoutModalOpts` uses `modalOptLines`; v15-dark-pl-recordanim-600 wraps Length to two rows.
- A13-P5 hardware error texts: FIXED. en.toml:5072-5073 quote the tool text only when present.
- A13-P6 legend swatch: FIXED. vars_panel.go:97-124 draws one swatch per group in use ("game" green in the shot).
- A13-P7 X-ray side text and caption cut: FIXED. Both shots wrap (selected row over two lines, caption over two lines at 600).
- A13-P8 Tools window cut text: FIXED. xtools.go:744 wraps up to 4 lines; views15_text_test.go checks clipped text for spindle, tscrunch, d64copy, dali, zx0 in both languages.
- A13-S1 "needs Spindle" twice: FIXED (en/pl.toml:1035).
- A13-S2 capital in `hw_err_notdir`: FIXED.
- A13-S3 Flow edge label "IRQ...": FIXED ("IRQ 50" in the shot).
- A13-S4 Flow node text size: FIXED by `flowFitMinZoom = 1.0` (flow_panel.go:44), with a side effect, see new items.
- A13-S5 packers decimals and cut note: FIXED (shot dark-pl-packcmp-600: "80,0 %", "klatki: 2,0", note on its own line).
- A13-S6 idle-wake test: FIXED (idlewake_test.go:127-138 covers Flow, X-ray, Vars).
- A13-S7 Flow layout cost: FIXED (layout.go:114-168, `setRows` per column).
- A13-S8 manual 11.z bracket: FIXED (manual.md:5136-5142).
- Follow-ups: explicit Fit exists (button, key 0/F, flow_panel.go:157,345); outside-view hint exists (flow_panel.go:370).
