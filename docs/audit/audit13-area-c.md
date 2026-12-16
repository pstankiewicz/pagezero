# Audit 13, area C (documentation and whole-app consistency; re-check of audit 12 area C)

Worktree, branch f29-audit-c at 0ff5a874 (f27-int). Read-only. Binary built from this tree (`go build ./cmd/pagezero`), run with a temp HOME (own settings.toml with `[ui] language = "pl"` or `"en"`), never the real config.
Projects: a small zpasm project with 4 `; @test` lines, the trackmo and prog8 template files (placeholder `@NAME@` replaced), a KickAssembler project, and a project in a deeply nested folder. No VICE or pagezero process was left running.

## Re-check of audit 12 (area C, 9 items)

(PART 1 DONE, new scope follows below)

- PROBLEM-1 (6502 test errors show internal codes): FIXED. `pagezero test proj` with Polish settings: stdout `Testy 6502: zaliczone 1, niezaliczone 2, wymagające ROM-ów 0.`; stderr
  `src/main.asm:8:3: error: Test 6502: nieznany element cal; użyj a=, x=, ...`, `Test "slow check" niezaliczony (cykle: 12): cykle = 12, oczekiwano <= 2`, `Test "nolabel": etykiety nope nie ma w programie.`. No codes left, fully Polish.
- PROBLEM-2 (missing tool names a config key): FIXED. `pagezero build` on trackmo: `error: Spindle (spin) was not found: locate it in the Tools window (Tools > Tools and Emulators) or put spin in PATH`; prog8: `error: prog8c not found: locate it in the Tools window (...) or put prog8c in PATH`. No raw key. (The text stays English with Polish settings, see new item PROBLEM-1.)
- PROPOSAL-1 (errors on stdout): FIXED. `pagezero build nonexist`: stdout empty, stderr has the error; the KickAssembler trust refusal also goes to stderr, exit 2; `-json` stays on stdout (183 bytes stdout, 0 stderr).
- PROPOSAL-2 (`>` escaped in JSON): FIXED. `build -json` of the untrusted folder prints `File > Trust Project Folder`; `grep -c '\\u003e'` gives 0. `SetEscapeHTML(false)` in internal/cli/output.go:98 and internal/mcp/tools.go:171.
- PROPOSAL-3 (help inconsistent): FIXED. `pagezero help` exit 0, text on stdout; `pagezero --help` exit 0 (stdout); `pagezero help --help` exit 0 (global usage, was exit 2); `pagezero mcp --help` prints on stdout, exit 0 (0 lines on stderr, same for `lsp -h`, `dap --help`);
  `help mcp` and `help lsp` show `[-h]` and `[--stdio]`.
- PROPOSAL-4 (MCP Go error): FIXED. `read_file` with `"path":5`: `Bad arguments: "path" must be a string (got a number). See the inputSchema of the tool.`
- PROPOSAL-5 (missing folder text for mcp/dap): FIXED. `pagezero mcp nonexist`: `pagezero mcp: The folder "nonexist" does not exist. Give the folder that holds pagezero.toml.` exit 2; same for `dap /nonexist`.
- PROPOSAL-6 (untrusted lookups, cut path): FIXED. In an untrusted folder `memory_doc {"address":"$d020"}` returns the register doc and `asm_info {"code":"lda #1"}` returns the bytes; the refusal for `build` names the full 190-character folder path (not cut) and says `Only project_info, memory_doc and asm_info work without trust.`
- PROPOSAL-7 (LSP duplicate error): FIXED. didOpen of `lda #$zz` gives one diagnostic: `'$' must be followed by hexadecimal digits` (line 1, character 7).

No regressions seen.
