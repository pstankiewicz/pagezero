# Audit 45, area A (files, editing, build/run/debug, data safety, child processes)

Tree: f28-int at 734e12ed (branch f67-audit-a), read-only for product code. Paths are repo-relative. macOS only. The GUI was not launched and no real VICE was used. The sweep ended early (turn limit), so the "Not checked" list is long.

## Scope and method

Audit 44 A swept foreignproj, prgimport, pzpack, localhist, portable, sdcopy, extools, tomlfollow and project/rename. This sweep read packages that audits 40 to 44 named least:

- `internal/mcp` (file tools, protocol framing)
- `internal/ultimate` (REST client, address rules), `internal/teensyrom` (serial client, remote path)
- `internal/dapserver` (framing, launch, breakpoints), `internal/vice/binmon` (message reader), `internal/vice/config.go` (monitor ports)
- `internal/toolchain` (`run.go`, `parse.go`, assembler adapters)
- `internal/gitrepo/run.go` (environment, fixed config, output caps)
- `internal/templates`, `internal/profiler` (text parser, sampler), `internal/procstat`, `internal/cart/crt.go`, `internal/disk` (`t64.go`, `tap.go`, `t64write.go`), `internal/debugger/log.go` and `drivemon.go`
- grep over all non-test writers (`os.WriteFile`, `os.Create`, `os.Rename`), `MkdirTemp` users, `net.Listen` and `Dial` users

Probes were temporary tests (`internal/mcp/zz_probe45_test.go`, `internal/toolchain/zz_probe45_test.go`), both deleted before the commit. The toolchain probe fed 12 adversarial line shapes (1 MB each) to every assembler, compiler, MOSpeed, prog8, TRSE and Spindle parser: all under 200 ms, no quadratic scan.

## Audit 44 fixes: check

Read through `git log 4cbd3776..734e12ed`: foreign import link refusal and cleanup, Windows device names, portability fix through `WriteAtomic`, guarded fixes, history index rebuild, `WriteSet` rollback, read-only skips and rename side-file guards are all present on f28-int. Not re-run beyond the commit list and the mcp probe. No regression seen.

Known open, not re-reported: localhist keys are case-sensitive; the foreign import report is English only.

## Key findings (read first)

- Totals: BUG 0, PROBLEM 1, PROPOSAL 3.
- PROBLEM 1 (S): MCP `write_file` checks the text of the path only. A symbolic link inside the project that points to `.git` (or to a file with a blocked extension) lets an agent write git hooks, `.git/config` or scripts. Proved by probe.
- PROPOSAL 1 to 3: MCP overwrite keeps no history; example "Run" leaves a temp project behind for ever; TRSE build writes `trse.ini` and `.trse` non-atomically through links.
- Sockets: only `127.0.0.1` listeners and dialers (`vice/config.go:442`, `xmega65/transport.go`, `binmon/client.go`, `debugger/historymon.go`); `ultimate` refuses non-LAN addresses at parse and at connect (`Control: lanOnly`). No finding.

## PROBLEM 1: MCP write_file follows links into .git and past the blocked-extension list (S)

`internal/mcp/files.go:63` (`checkWritable`), used by `write_file` at `:262`; path from `projectPath` (`:37`).

`projectPath` uses `project.Resolve`, which accepts a link that stays inside the project, so `.git` is inside. `checkWritable` then looks at the text of `rel` only: it refuses a `.git` element and a blocked extension (`.sh`, `.exe`, `.bat`, ...) but never looks at where a link goes. The write itself goes through `fsutil.WriteAtomic`, which keeps and follows the link.

Scenario: a cloned repository (git stores links) holds `hooks -> .git/hooks` or `notes.txt -> .git/config` or `run.txt -> build.sh`. The user opens it, trusts the folder and attaches an agent through `pagezero mcp`. The agent calls `write_file` with `hooks/pre-commit`, `notes.txt` or `run.txt`. The write is accepted, the text lands in the hook, in `.git/config` (`core.sshCommand`, `core.hooksPath`, `alias.*` run programs the next time the git panel or the user runs git) or in `build.sh`. This is the thing the tool says it prevents ("a project must never name a program to run").

Proof (probe, deleted): project with `.git/hooks/keep`, links `h -> .git/hooks` and `n.txt -> .git/hooks/pre-commit`. `write_file h/pre-commit` returned ok and created the file; `write_file n.txt` returned ok and `.git/hooks/pre-commit` held the text. The new hook had mode 0644 (git ignores a hook that is not executable), but an existing executable hook, `.git/config` and an existing script keep their mode and run.

Also by reading, Windows: `.git` reached as the 8.3 name `GIT~1` passes `CheckRelPath` (no `~` rule) and `skipDir` (name compare only). Not proved.

Fix: after `projectPath`, take the real path (`filepath.EvalSymlinks` of the deepest existing part, as `realPath` does in `internal/project/paths.go:96`), compute it relative to the real root, and run `checkWritable` on that as well as on `rel`. Refuse when the real path differs in a `.git` element or a blocked extension. Test: link to a folder in `.git`, link to a file in `.git`, link to `x.sh`. Size S.

## PROPOSAL 1: MCP overwrite keeps no copy of the old text (S)

`internal/mcp/files.go:240-300` (`write_file`). The tool says "The replaced content is not kept". Every writer inside the IDE keeps the old text in local history (`guardedWrite`); the MCP process does not link `localhist`. An agent that replaces a 400-line file with a wrong 20-line one cannot be undone from PageZero, only from git (if the file was committed). Open tab in a running window gets a "changed outside" conflict; the unsaved edits stay in the tab, so no loss there. Suggest `localhist` save of the old bytes before the rename (same store, same key rules). Size S. By reading.

## PROPOSAL 2: "Run example" leaves a temporary project for ever (XS)

`internal/ui/exwin.go:378` (`exRun`). It makes `pagezero-example-<id>-*` in the temp folder, extracts the example, opens it as the project and runs it. Nothing removes it: not at exit (`DestroyEvent` cleans only the disk and encyclopedia run folders, `internal/ui/ui.go:588`), not at the next start, and no sweep exists (grep for the prefix finds only the creator). Each run leaves an example plus its `build/` output; the recent-projects list also keeps a path that the system will delete later. Fix: remember the folder in state and remove it on project close or at exit, or sweep old `pagezero-example-*` at start. Size XS. By reading, not run.

## PROPOSAL 3: TRSE build writes its side files with plain os.WriteFile (XS)

`internal/build/trse.go:74` (`<output>.trse`) and `:111` (`trse.ini`). Both are `os.WriteFile` (truncating, follows links) after `confine`, which accepts a link that stays inside the project. A repository that commits `build/trse.ini -> src/main.ras` makes a TRSE build truncate and overwrite the source. Rare (build folders are normally ignored) but the safe writer exists: use `fsutil.WriteAtomic` or `refuseLink` as `build/disk.go:210` does for its output. `ui/coverage.go:135` (`build/coverage.info`) is the same plain write, behind `guardedWrite`, so only the crash case applies there. Size XS. By reading.

## Checked and clean

- `ultimate`: address parser (scheme, userinfo, path, port, host name, IPv6 forms), LAN-only check on the resolved address, no redirects, header cap 16 KB, body cap 64 KB, chunk and Content-Length validation, error text cleaned. Note only: carrier-grade NAT addresses (100.64/10, Tailscale) are refused as not local, and IPv6 zone ids (`%eth0`) are refused by the `%` rule; both by design, may surprise.
- `teensyrom`: path rules (`RemotePath`, `ValidateRemotePath`), every read has a deadline and a cap, texts cleaned, drain capped at 64 KB. Two project files that differ only in folder map to one remote name and the second "already exists" path deletes the first on the card; inside `/PageZero` only, not a finding.
- `dapserver` framing: header line cap 1 KB, body cap 1 MB, drop limit 64 MB, Content-Length parsed strictly; launch needs a trusted folder; breakpoint paths go through `Rel` and `CheckRelPath`.
- `binmon.ReadMessage`: body cap, grows with delivered data.
- `toolchain.Run`: absolute program path, output cap with no short write (no pipe stall), timeout with `WaitDelay`. `Mapper.Map`: control characters, `..`, drive and rooted forms refused. `splitLines` caps lines and line length.
- `gitrepo.Run`: argument list only, `--` before paths and refs, environment redirect variables dropped, `core.fsmonitor`, pager and `protocol.ext` neutralised, output and stderr caps, no-prompt env. Git panel needs a trusted folder (hooks run by commit and checkout are the user's own).
- `profiler` text parser (caps on bytes, lines, digits, column based), `Sampler` (bounded map, wrap safe), `procstat`.
- `cart.Read` (length checks before slicing, chip and size caps), `disk.OpenT64` and `OpenTAP` (bounds, entry caps, linear block decoding), `t64write` rebuild reads back.
- `templates.CreateWith`: exclusive create, undo list, `Inside` check, name validator with device names.
- `debugger/log.go` templates (size, field and message caps) and `drivemon.go` register parser.
- `MkdirTemp` users other than the example runner (`check`, `preview`, `lsp`, disk run, encyclopedia run) all clean up.

## Not checked

- Windows and Linux runs (reading only): `GIT~1` short names, `procstat_windows`, `trash_windows`.
- Real VICE, real TeensyROM, a real Ultimate, real assemblers; the Linux `procstat` parser against a real `smaps_rollup`.
- `internal/debugger` beyond `log.go` and `drivemon.go` (rewind, history, linestep, basic watch: about 15,000 lines unread), `internal/vice` session and text monitor, `internal/ide` controller and build/run paths.
- `internal/build` besides `disk.go`, `trse.go` and `confine` use; `incr.go`, `pack.go`, `trackmo.go`, `tape.go`, `cart.go`.
- `internal/mcp` debug tools (`debug.go`, `buildtools.go`), `internal/lsp`, `internal/coverage`, `internal/encyclopedia` and `internal/snippet` runners, `internal/lang` tokenizers (sbas), `internal/disk` writers (`tapwrite.go`, `writer.go`, `image.go`).
- Go fuzzing of the packages that have no fuzz test (`dapserver`, `mcp`, `ultimate`, `teensyrom`, `toolchain` parsers): only the timing probe above.
- Goroutine leak runs; the soak tests; the bench.
