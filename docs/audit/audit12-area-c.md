# Audit 12, area C (external interfaces and the whole-app surface of 1.5)

Worktree, branch f28-audit-c at b1a734b5 (f27-int). Read-only (git status clean before the report; the temporary helper that made the template projects was removed again).
Tests run, all green: `go test ./internal/lspserver ./internal/mcp ./internal/dapserver ./internal/cli`; the gated `TestManualNeovimSnippet` (real nvim, 28 s) and
`PAGEZERO_VICE_TESTS=1 go test ./internal/dapserver -run Real` (`TestRealDapSession`, real VICE) both pass; `go test ./internal/ui -run 'TestUXRestShots|TestMacMenuScreenshot|TestUXBarShots'` with PZ_SHOTS.
Real runs: the built binary, all 27 templates created into a temp folder outside the repo, a fake HOME (own settings.toml, trusted folders, VICE through a wrapper that adds `-sounddev dummy`).
Shots viewed: pagezero-dark-en-newproject, pagezero-light-pl-newproject-small. Windows items are by reading only: "unverified".
THIS REPORT IS PARTIAL: see "Not checked" at the end.

## Key findings (read first)

Totals of this audit: BUG 0, PROBLEM 2, PROPOSAL 7.

- The three protocol servers work end to end. MCP, LSP and DAP were driven over stdio with real messages, and VICE was gone after every session (checked by parent PID, other agents' VICEs ignored).
- The two PROBLEMs are both about text that reaches the user raw: `pagezero test` (and the MCP `test` tool) print internal error codes, and a missing tool names a config key.
- Trust, path escape (`..`, absolute, drive letter, `CON`, symlinks in read and write), oversize input, batches, bad JSON, EOF with a call in flight and no `initialize` all behave correctly.

## New items

- PROBLEM-1 6502 test errors show internal codes, not text. `asmtest.Problems` (internal/asmtest/job.go:56 and :87) builds `Message` as `"6502 test: " + e.Code + " " + e.Arg` and `"Test \"x\": " + r.Code + " " + args`.
  The CLI (internal/cli/test.go:140) and, through the same rows, the MCP `test` tool print it. Seen: `src/main.asm:7:3: error: Test "nolabel": t65_label nope` and `src/main.asm:8:3: error: 6502 test: t65_err_item cal`
  (a `; @test "oops" cal start` typo). The IDE translates the same keys (`t65_label` in en.toml:3522), so only the command line is wrong; the doc comment of `Problems` says the Message is "the English text". The user gets no
  hint what is wrong or what to do (ux-principles 2.5). Fix: give `Problems` an English fallback table (or a small `EnglishText(key,args)` that reads the en.toml template) for every `t65_*` code and parse-error key. Size S.
- PROBLEM-2 A missing tool is reported with a config key and no command-line next step: `error: Spindle (spin) was not found: set tools.spindle in the settings or put spin in PATH` and
  `error: prog8c not found: set tools.prog8c in the settings (...) or put prog8c in PATH` (from `pagezero build` on the trackmo and prog8 templates). Principle 2.5: no raw config keys; name the next step
  ("Open PageZero, choose Tools, and locate Spindle, or put spin in PATH" as `runFailed` already does for VICE, internal/cli/run.go:130). The same text reaches MCP `build` and the DAP launch. I did not locate the single
  source line (the text is built in the toolchain wrappers); grep `set tools.`. Size S.
- PROPOSAL-1 Text-mode errors and refusals go to stdout, nothing to stderr: `error: The folder "proj/nonexistent" does not exist...`, the trust refusal and "build failed" all print on stdout (`c.out` in internal/cli/build.go,
  run.go `runFailed`). Exit codes are right (0/1/2/130). A script that does `pagezero build > log` loses the reason of exit 2 from the terminal. Fix: in text mode send lines with severity error and the refusal texts to stderr; keep `-json` on stdout. Size S.
- PROPOSAL-2 `-json` escapes `>` as `>` (internal/cli/output.go:88 `json.Marshal`): the trust text reads `File > Trust Project Folder`. Valid JSON, ugly for people who read it. Use an `Encoder` with `SetEscapeHTML(false)`; same in internal/mcp result writing. Size S.
- PROPOSAL-3 Help is inconsistent: `pagezero mcp|lsp|dap --help` print a 2 to 4 line usage on stderr (internal/mcp/run.go:24) while `pagezero help mcp` prints one line on stdout (cli.go:152-160); `pagezero help --help` is "unknown command" with exit 2.
  The usage of mcp, lsp and dap does not mention `-h`, and `help lsp` shows `--stdio` that `UsageText` does not. Print the same text on stdout for `-h` and `help <cmd>`. Size S.
- PROPOSAL-4 MCP bad arguments leak a Go error: `Bad arguments: json: cannot unmarshal number into Go struct field .path of type string. See the inputSchema of the tool.` (read_file with `"path":5`). Say `"path" must be a string` by naming the field. Size S.
- PROPOSAL-5 `pagezero mcp nonexist` and `pagezero dap /nonexist` say `there is no pagezero.toml in "/…/nonexist". Give the project folder.` (internal/mcp/run.go:36) although the folder does not exist; `pagezero build` says it exactly ("The folder ... does not exist").
  Share `cli.open`'s wording. Size S.
- PROPOSAL-6 Untrusted folder: MCP refuses `memory_doc` and `asm_info` too ("Only project_info works without trust"), but both are pure lookups that touch no project file and run no program. An agent that has no trust yet cannot even ask for a register
  name. Allow them, or say why they are refused. Also the refusal cuts the folder path to 50 characters with "..." (`"/private/tmp/.../asm-i..."`), which hides the folder the user has to trust; show the end of the path. Size S.
- PROPOSAL-7 LSP reports two errors at the same position for one mistake: `lda #$zz` gives `'$' must be followed by hexadecimal digits` and `syntax error: unexpected '$'` both at line 4, character 13. Drop the second when it starts at the same
  range as an earlier error. Size S.

## Checked, no issue

- CLI: `build`, `test`, `run`, `help`, `-h` of each; exit codes 0 (ok), 1 (build/test failed, tool missing), 2 (usage, missing folder, unknown target, two folders, unknown flag, untrusted KickAssembler folder), 130 after Ctrl+C. Messages name the next step except PROBLEM-2.
  `-target nope` lists the targets. `-json` documents are one line and valid. Template builds: basic-game, asm-irq, intro, cart-8k, vic20-asm, plus4-asm, x16-basic, mega65-asm, c-cc65 build; trackmo and prog8 fail with the tool message above, as expected without the tools.
  `pagezero run` started VICE with the binary monitor on 127.0.0.1 only and `+confirmonexit`; SIGINT ended it with "Stopped." and the VICE of the run was gone.
- Windows (by reading): `open` in internal/cli/cli.go accepts a `pagezero.toml` path and uses `filepath`; MCP path checks refuse drive letters, UNC, `..`, device names (`CON`) and symlinks leaving the root. Unverified on Windows.
- MCP: initialize, tools/list (17 tools, all with annotations: read-only, destructive and idempotent hints are correct), project_info, list_files, read_file (max_bytes, truncation), write_file (new file, `pagezero.toml` with invalid content rejected with the reason),
  build (up_to_date), test, memory_doc, asm_info, set/clear_breakpoint, run, wait_stop, registers, read_memory (4096 cap), step (bad mode rejected), pause, resume, stop. Real VICE: breakpoint hit at $080D, step moved to line 21, stop ended VICE.
  Trust refusal names the next step. Pipelining more than 8 calls gives `too many calls in progress` (by design, maxPending). 2 MB line gives `message is longer than 1048576 bytes` and the server goes on; garbage, a batch, an unknown method, no `initialize`, an empty input,
  a last line without a line break and EOF while VICE runs (VICE ended, exit 0) are all handled. Symlink escapes (read, write, list) are refused; the outside file was not touched.
- LSP: initialize (with and without rootUri), didOpen, publishDiagnostics, hover on a label and on an opcode (cycles table), completion, definition (null on a non-reference, the label on a reference), documentSymbol, unknown method (-32601), shutdown, exit 0. Oversize
  Content-Length (16 MB cap), bad Content-Length and a cut message end with a clear stderr line and exit 1. `TestManualNeovimSnippet` passes, so the manual's Neovim snippet works with real nvim.
- DAP: initialize, launch, initialized event, setBreakpoints (unverified first, then `changed` with verified true; a line without code says so), configurationDone, stopped(breakpoint), threads, stackTrace (with KERNAL frames), scopes, variables (registers), evaluate (`A`, `$d020`),
  next, stepIn, pause, an unknown request (success=false with text), disconnect with terminateDebuggee: response, exit 0, no VICE of mine left. An untrusted launch is refused with the File > Trust text (internal/dapserver/session.go:91).
- `go test ./internal/i18n` passes; `GOOS=windows go vet ./internal/cli ./internal/mcp ./internal/lspserver ./internal/dapserver` is clean.
- New Project dialog (dark EN, light PL at 800x600): all 27 templates are listed in groups (C64, VIC-20, Plus/4, C128, Commander X16, MEGA65), Trackmo is present, the scroll works, the description wraps and ends with an ellipsis, Polish group names are translated.

## Not checked (ran out of turns)

- Menus (all commands reachable, duplicate keys, items without a disabled reason), the palette, the Settings dialog with the new categories, the Tools window in both languages and both themes (the shots were rendered, only two were viewed).
- README comparison table against reality, manual table of contents against sections, CHANGELOG Unreleased completeness, spec-en against spec-pl for the 1.5 items.
- What the window does when `pagezero <typo>` is given (a word that is not a command opens the window with that file name by design, cli.go:34).
