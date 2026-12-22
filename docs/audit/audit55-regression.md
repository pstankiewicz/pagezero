# Audit 55 regression check (before release 1.6.0)

Scope: fixes merged on f28-int since v1.5.0 (`git log --first-parent --merges v1.5.0..f28-int`),
focus on the audit 47-54 fixes. Regression-only; no new areas swept. Read-only: no product
code changed. Branch f94-regress from f28-int (4cbd3776 + fixes up to d47558c0).

## Totals

- BUG: 0
- PROBLEM: 1 (pre-existing limitation, not a regression; does not block)
- PROPOSAL: 3
- Data loss found: none
- Release blocker: none

## Findings

### R55-P1 (PROBLEM, low) - partial line/hunk stage of a new or deleted file fails with a misleading message

- Where: `internal/gitrepo/patch.go` `build` (header copied verbatim, line ~170);
  message text from `internal/ui/gitpanel.go:486` (`git_err_apply`).
- Evidence (probe `zz_probe94_patch_test.go`, removed): a new file `n.txt` (CRLF, 3 lines)
  staged; select only `+2\r` in its staged diff and unstage with `PatchUnstage`. Patch built:
  `diff --git ... new file mode 100644 / index 0000000..294d779 / --- /dev/null / +++ b/n.txt /
  @@ -1,2 +1,3 @@ ...`. `git apply --cached -R` answers `error: new file n.txt depends on old
  contents`. The user sees "The change does not fit the file any more. Refresh the diff and try
  again", which is wrong and refresh does not help. Same applies to deleted files ("deleted file
  mode" header) by the same mechanism. The same limitation existed in v1.5.0 (header copy is
  unchanged), only the wording is new (audit 54 fix wraps every `apply` error in `git_err_apply`).
- Fix: when the selection is partial and the header has `new file mode` / `deleted file mode`,
  rewrite the header as a modification (drop the mode line and the `index` line, `--- /dev/null`
  becomes `--- a/<path>`), or refuse early with a specific message ("Stage or unstage the whole
  file"). At minimum use a different text for this apply error than "Refresh the diff".
- Proven fine in the same probe set: partial Discard of CRLF + non-ASCII (`caf\xe9`) lines and no
  final newline round-trips byte for byte (work tree content as expected).

### R55-R1 (PROPOSAL) - Petmate save re-sorts keys and may mismatch screens after reorder

- Where: `internal/gfx/gfxfile/petmate.go` `WritePetmateInto` (~94-152).
- By reading: output goes through `map[string]json.RawMessage`, so every key of the document and
  of each screen is written in alphabetical order, and `json.Marshal` HTML-escapes `<`, `>`, `&`
  inside kept raw values (`\u003c`). Semantically equal JSON, but a diff against Petmate's own
  file is noisy. Kept fields are matched to screens by index, so if the editor ever reorders or
  deletes a screen the custom fields (zoom, fonts) stay with the index, not the screen. Also
  `doc["framebufs"]` is looked up case-sensitively while `ReadPetmate` unmarshals into a struct
  (case-insensitive); a file with `Framebufs` would be read, then written as a minimal project
  (custom fields lost). Petmate itself writes lower case, so this is theoretical.
- Fix: use an ordered encoder (`json.Decoder` with tokens or `SetEscapeHTML(false)` plus a key
  order slice); look up keys with `strings.EqualFold`.

### R55-R2 (PROPOSAL) - quit may block the UI thread for up to about 16 s

- Where: `internal/ide/controller.go` `Shutdown` (`shutdownJobWait` 8 s), `internal/vice/session.go`
  `Shutdown` (`shutdownWait` 8 s), run from `internal/ui/nativemenu.go:116` (`runAtExit` on the
  macOS menu Quit).
- By reading: both waits are bounded and only long when a launch/job hangs; normal quit is fast.
  Not probed (would need a hung emulator). Suggest a status line ("Closing the emulator...") or
  a shorter total bound, so a hung VICE does not look like a frozen window.

### R55-R3 (PROPOSAL) - glyph path cache cap of 3 MiB holds only about 3800 glyphs

- Where: `third_party/gioui.org/text/lru.go` (`pathCacheBytes` 3 MiB, `pathGlyphBytes` 800).
- By arithmetic: one 80-glyph run counts 96 + 80*(16+800) = 65376 bytes, so about 48 such runs
  fit. A view that repaints more cached runs than that per frame cycles through the LRU with a
  near zero hit rate (re-shaping every frame). The PageZero code editor does not call
  `Shaper.Shape` itself (only `material.Label` users do), so impact is probably small; not
  measured. Worth one look at the bench idle CPU and scroll timings (`tools/verify` bench) with a
  large Git History or Problems list before release.

## Fix merges checked (read diff, probed where noted)

- f93-fix-git (d47558c0): ParseDiff/ParseDiffCut/PatchRange on raw bytes. Probes: CRLF + non-ASCII
  partial discard OK; staged new file partial unstage fails (R55-P1). Printable2 keeps the line
  count (CR, bytes 0x80-0x9f and controls mapped inside a line), so shown line indexes match raw
  line indexes; cut diffs (ParseDiffCut) give -1 / error for carets in the dropped hunk, not a
  wrong patch. Existing `TestRandomLineStagingConverges` covers stage, unstage, CRLF, no final
  newline. New i18n keys present in en and pl.
- f93-fix-dbg (ffcb7953): read, no regression seen (not probed).
- f91-fix-mem (d8d65c87): undo overhead accounting. Probe: 300 seeds of random Edit, delete, Undo,
  Redo, Batch, BatchSel, JoinSince; `undoBytes` always equals the sum of `group.bytes()`. Glyph
  cache read (R55-R3). `Buffer.Text` replaces Bytes+string: same data.
- f91-fix-lang (d14ecc89): symidx C scanner (`#if` state save/restore, `extern "C"`, comment
  and string continuations), clang lexer states, LSP process group (`setGroup`, `killGroup`,
  `WaitDelay`). Read; existing tests cover guard and `#else` brace split. Process group kill is
  guarded by the `exited` check; the pgid reuse window is negligible.
- f90-fix-carry (1c7a46d0): `state.shutdown` is idempotent for all five parts; `xtPost` selects on
  `done`, `done` is made inside `chOnce` before any use. R55-R2.
- f88-fix-sessions (fd1a6ace), f85-fix-carry (af5588e1): VICE session lifecycle. `Launch` derives a
  cancelable ctx but the emulator is started with `exec.Command` (not `CommandContext`), so the
  deferred cancel does not kill a good session. `byUs` is set on every deliberate Stop path
  (checked all `sess.Stop()` calls), so the new monitor-lost watcher does not kill VICE on a normal
  stop. `ending`/`idle` channels closed under `c.mu`. No race found by reading; not run under
  `-race` here.
- f82-fix-carry (60bce439), f81-fix-b (69fd4916): `fsutil.ReadCapped`/`OpenRegular`: stat, open with
  `O_NONBLOCK`, re-stat; reads at most max+1; wraps `ErrTooBig`. Windows variant plain `os.Open`
  after the regular-file check. No edge found.
- f83-fix-a (4153843e): 63-byte sprite round trip, Petmate keep-fields (R55-R1), undo cap
  (`capHistory` in `Core.init`), translated reader errors.
- f86-fix-b (6004e87c), f68-fix-a (c903cab3): MCP write rules. Blocked extensions, names and
  folders checked on the uncleaned relative path, so `a/../.github/x` is still caught; `Resolve`
  (`CheckRelPath`) already refuses `..`, `:`, trailing dot/space, device names, so Windows ADS
  and trailing-dot tricks cannot reach the extension check. Structured content cap OK.
- Merges that are audit reports only (f92-audit-a/b, f90-audit-a/b, f87-audit-a/b, f85-audit-a/b,
  f82-audit-a/b, f80-audit-b/c, f76-audit-a/b/c, f74-audit-a/b/c, f70-audit-*, f67-audit-*,
  f62-audit-*) were not read beyond their file lists.
- i18n: all keys added since v1.5.0 exist in both en.toml and pl.toml (compared by key).

## Not checked

- No `go test` or `-race` run of the whole tree, no `tools/verify` (budget; the owner runs
  `verify -all` for the release gate).
- Windows-only code (`procjob_windows.go`, `lsp/proc_windows.go`, `fsutil` Windows variant) read
  only, not compiled for GOOS=windows here.
- f75, f78, f79, f80, f71, f72 fix merges (debugger events, local history, git filters, explorer
  re-list, MCP FIFOs), f84-fix-b assembler, f86-fix-a name folding, f87-fix-carry, f88-fix-docs:
  not re-read in this pass. CHANGELOG bullets were not compared line by line with code except for
  f93-fix-git, f91-fix-mem and f88-fix-sessions, which match.
- Real VICE / xmega65 behaviour (session lifecycle was reviewed by reading only).
