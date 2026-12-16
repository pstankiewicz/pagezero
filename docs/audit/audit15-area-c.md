# Audit 15, area C (documentation and whole-app consistency; re-check of audit 14 area C)

Worktree, branch f31-audit-c from f27-int. Read-only except this file. Draft written after the re-check; the sections for the new scope follow below.

## Re-check of audit 14 (area C, 11 items)

- PROBLEM-1 (README names no 1.5 feature): FIXED. README.md:80 "New in 1.5" (linked from the contents, line 21) has 8 bullets; all 16 manual anchors it links exist (script over the manual headings).
- PROBLEM-2 (CHANGELOG is a work log): MOSTLY FIXED. Unreleased now opens with a summary paragraph, Added is grouped (Editor, Debugging and analysis, Tools and builds, Hardware, Other editors and AI agents, Other), no "audit" or "roadmap" words, the CLI/MCP duplicates are merged. Left over: see new PROPOSAL-1 and PROPOSAL-2.
- PROBLEM-3 (release.md step 1 incomplete, 1.4.0 hard-coded): FIXED. docs/release.md:175-180 lists baseVersion, manual version, README Status and HANDOVER; no `1.4.0` left in release.md. README.md:193 and docs/HANDOVER.md:28 still say 1.4.0, correct until the release step.
- PROBLEM-4 (manual 25, process-group sentence under Record Animation): FIXED. docs/manual.md:7282 is its own bullet "Emulator process groups".
- PROPOSAL-1 (Polish terms): FIXED. `rutyn`, `duszk`, `bad lin` do not occur in pl.toml; `why_hw_kind_*` say "cel"; badline is "Badline" (pl.toml:756, 3669). `TestPolishTermChoices` (internal/i18n/polish_test.go:271) guards the three terms and "Sticky Scroll"; `go test ./internal/i18n` passes.
- PROPOSAL-2 (spec-pl "duszki"): FIXED. No "duszk" in docs/spec-pl.md; "sprite'y" stays, as in pl.toml ("Sprite'y").
- PROPOSAL-3 (Sticky Scroll spelling): FIXED. pl.toml:4543 and 4546 both "Sticky scroll".
- PROPOSAL-4 (manual `Clear 6502 Test Results`): FIXED. docs/manual.md:4405 says `Build > Clear Test Results`, as en.toml:3516.
- PROPOSAL-5 (zpasm assumed dialect): FIXED in code and strings (en.toml:1229, pl.toml:1230, prjmsg.go:266). Live output in the smoke below. Polish wording: new PROPOSAL-4.
- PROPOSAL-6 (DAP exitCode): FIXED. internal/dapserver/session.go:213-217 takes a code; dap_test.go:467 checks 1 after a failed build and :936 checks 0 after a normal end; tests pass. Live check below.
- PROPOSAL-7 (dense spec bullets): FIXED. No line of the 1.5 bullets in spec-pl.md or spec-en.md is over 900 characters (the Frame X-ray bullet at spec-pl.md:312 is now split); both specs have 459 lines.

None regressed.
