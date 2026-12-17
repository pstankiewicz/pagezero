# Audit 19, area C (documentation and whole-app consistency; re-check of audit 18 area C)

Worktree, branch f35-audit-c from f27-int (7d75becc). Read-only except this file.

## Re-check of audit 18 (area C)

(draft, completed at the end)

- BUG/PROBLEM-1 (a working breakpoint edited to a refused setting stayed live): FIXED. Live against real VICE (x64sc with `-sounddev dummy` through a wrapper, temp HOME, `pagezero dap`): a point with `X == 5` stops; edited to `BOGUS == 1` the response says `verified: true` (VICE has not been asked yet), then a `breakpoint` event follows with "VICE did not accept the condition ...", `verified: false`. After `continue` the program no longer stops there (waited 5 s), so the old point is gone from VICE. A corrected condition `X == 9` answers verified, sends a `breakpoint` event and stops. A hit condition `often` and a log message `x={` give unverified answers and events at once. One race: a stop of the old point can still arrive between the response and the refusal event (seen once, harmless).
- PROBLEM-2 (tab word in Polish): NOT FIXED in three strings, and the guard test has a hole, see New items PROBLEM-1. Fixed in `tab_close_right`, `why_one_tab`, `toml_follow_dirty` and the commands.
- PROPOSAL-3 ("(s)"): FIXED in en.toml (no "(s)" left). NOT FIXED in the generated README of a .prg import (`internal/prgimport/readme.go`: "jump(s) or branch(es)", "place(s)", "indirect jump(s)", "instruction(s)", "line(s)") and elsewhere, see New items PROBLEM-2.
- Real plurals: read every `[[Key:...]]` string and every `_one/_few/_many` family for 1, 2, 5, 12, 22 in EN and PL (throwaway test, removed). All forms are right (bajt/bajty/bajtów, użycie/użycia/użyć, 12 and 22 correct). One EN gap: `rename_done_skipped` "1 file skipped because they changed" (see PROPOSAL-1).
- PROPOSAL-4 (build messages and config keys): FIXED as far as the audit asked: `bld_source_file`, `bld_zpasm_assumed_acme`, `bld_pack_no_start`, `pc_no_entry`, `pc_row_nostart` now say what to do in words first ("in the target") and name the key in backticks after it. `lh_move_failed` now says why and the next step ("Rename a file back to see them").
- PROPOSAL-5 (release help, README): FIXED. `go run ./tools/release -h` prints one `-prerelease` entry and says a final release such as 1.5.0 is not a pre-release; README Features row lists DASM.

Regressed: nothing.
