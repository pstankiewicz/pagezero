# Audit 65C: what audit 65B could not reach

Broad audit of the areas on the "Not covered" list of
`audit65b-vice-tools.md`, on `f28-int` after "Merge f158-audit65b". It was
read-only: two fix agents (65A editor, 65B graphics and tools errors) worked
at the same time. Probe tests were written, run and deleted again. Only this
report is committed. The audit had a fixed turn budget, so some areas are
only partly covered. They are listed at the end.

Classes: B = bug (wrong behaviour, crash, leak, security), P = rule break
that users see (UX principles, i18n), R = robustness, polish or docs.

Totals: 2 B, 4 P, 4 R.

## Method

- `internal/vice/session.go` read in full: the slot (`reserve`, `release`,
  `vacate`, `gone`), `Shutdown` with a launch in flight, `launch` and
  `launchOnce` retries on a taken port, the nonce check, the abort of the
  dial and ping when VICE ends or reports a bind failure, `Stop` with the
  monitor already lost, `kill` bounded by `killWait`.
- `internal/ide/controller.go`: `Start`, `Stop`, `Shutdown`, `publish`,
  `goDo`, the reuse branch of `run` (`:1117-1160`), the hand-over at
  `:1352-1410`, `endSession`, `waitEnding`, `watch`, `monitorLost`,
  `crashed`. `internal/ide/hardware.go` `WriteDisk`, `TestTeensyROM`,
  `TestDrive`.
- `internal/debugger/session.go` event pump (`push`, `compactLocked`,
  `run`, `close`, `abort`); `basicwatch.go` and `machinewatch.go` loops (they
  end when the client's event channel closes, so a VICE that exits does not
  leave a watcher behind).
- Hardware: `internal/opencbm/opencbm.go`, `internal/sdcopy/sdcopy.go`,
  `internal/teensyrom/path.go`, `port.go`, `client.go` (read bounds),
  `serial_unix.go`, `internal/ultimate/address.go` and `client.go`
  (`ParseAddress`, `lanOnly` dial control, `roundTrip`, `readChunked`,
  header injection), `internal/ui/hardware.go` `hwErrText`,
  `internal/ui/commands.go` `ultimateErr`.
- MEGA65: `internal/xmega65/transport.go`, the Windows warning flow in
  `internal/ui/commands.go:286-345` and `internal/ide/mega65run.go:63`,
  read caps in `monitor.go`; docs checked against code.
- x16emu: `internal/x16emu/x16emu.go` `Args`, `internal/ide/x16run.go`.
- Music: `internal/music/reloc.go`, `tracker.go` `Export`,
  `internal/ui/music.go` jobs and `musicJobDone`.
- Coverage and dock: `internal/ui/coverage.go`, `internal/ui/dbgerr.go`,
  write paths of the dock tools; `internal/snapshot/store.go` `ensureDir`
  for comparison.
- Graphics: `internal/ui/gfxed/editor.go` history and commit,
  `internal/ui/gfx.go` `ResolveAddr`, `internal/ui/gfx_export.go`.
- Tape: `internal/disk/tapwrite.go` `addFile`, `Bytes`;
  `internal/disk/t64write.go` `AddFile`.
- Probes (deleted): `hwErrText` in Polish with the errors that the hardware
  layer can return; `writeCoverageFile` with a symlinked
  `build/coverage.info`.

## Findings

### R65C-B1: the coverage file is written through a symlink out of the project

- Where: `internal/ui/coverage.go:129-137` (`writeCoverageFile`: `MkdirAll`
  and `os.WriteFile` on `build/coverage.info`), called at `:110` through
  `guardedWrite`, which checks only open documents and does not resolve links.
- Scenario: a project, for example a cloned repository, ships
  `build/coverage.info` as a symlink to a file outside the project, or
  `build` as a symlink to a folder outside it. The user runs code coverage.
  PageZero truncates and overwrites the link's target. Probe: a temp project
  with `build/coverage.info -> <other dir>/victim.txt`. `writeCoverageFile`
  returned nil and `victim.txt` changed from `precious` to `TN:pagezero\n`.
  This breaks "Paths from projects never escape the project root" (CLAUDE.md,
  UX 4.4). The snapshot store (`internal/snapshot/store.go:196-209`) and
  `guardedWriteFile` (`internal/ui/guardwrite.go:65-77`) already refuse
  such links. The coverage write is the odd one out.
- Fix: build the LCOV bytes first, then
  `s.guardedWriteFile(covPath, b.Bytes(), 0o644)`. That writes atomically
  and refuses a link that leaves the project. After `MkdirAll` of `build`,
  check `project.Inside(root, dir)` with the resolved folder, as
  `snapshot.ensureDir` does. Regression test: the probe above must leave
  the victim unchanged and show `write_link_outside`.

### R65C-B2: a music job's result lands in the project that is open when it ends

- Where: `internal/ui/music.go:66-71` (`musicJob` has no project),
  `:561-581` (relocation goroutine), `:744-758` (export goroutine),
  `:811-826` (`musicFrame` takes the result whatever project is open),
  `:830-889` (`musicJobDone`: the "Use relocated tune" action calls
  `project.SetMusicFile(s.ws.Project.Root, old, rel)` at `:855`, and a
  successful export calls `s.reloadProject()` and `s.startJob(jobBuild)` at
  `:887-888`).
- Scenario: in project A, start "Relocate" (sidreloc can run up to 60 s) or
  a tracker export (up to 120 s). Open project B before the job ends.
  Relocation: the question "Use the relocated tune?" comes up in B. If B
  has a `[[music]]` entry with the same `file` (for example
  `music/tune.sid`, the usual layout), Use rewrites B's `pagezero.toml` to
  `music/tune-2000.sid`, a file that exists only in A. B's build then
  fails. Export: B is reloaded and a build of B starts that nobody asked
  for, and the tracker session's `Mark` is resolved against B. Nothing stops
  the job when the project changes.
- Fix: store `proj *project.Project` (or `Root`) in `musicJob` when the job
  starts. In `musicJobDone`, when `s.ws.Project != job.proj`, show only a
  short note ("The relocation of {{.Name}} finished in the other project")
  with no modal, no TOML edit, no reload and no build. Better still, cancel
  the job when the project closes (see P4). Test: start a fake job, switch
  `s.ws.Project`, deliver the result, and assert that no modal is shown and
  no job is started.

### R65C-P1: hardware errors that reach the UI as raw Go text

- Where: `internal/ui/hardware.go:444-491` (`hwErrText`, which ends in
  `s.osErrText(err)`, which ends in `err.Error()`), fed by
  `internal/opencbm/opencbm.go:233-250` (`Detect` has its own 30 s
  `WithTimeout` and returns that `ctx.Err()`),
  `internal/ide/hardware.go:305` and `:378` (they test only the outer ctx),
  `internal/teensyrom/client.go:167`, `:404` (`ErrProtocol`), `:228`
  (`ErrNoStorage`), `internal/teensyrom/serial_unix.go:29`.
- Scenario (probe, Polish UI):
  - `cbmctrl detect` hangs (adapter driver stuck). After 30 s the toast
    reads "context deadline exceeded".
  - The TeensyROM port setting points at another USB serial device. Test
    Connection shows "teensyrom: unexpected answer: 0x1234".
  - A `/dev` node that is not a tty gives "is not a serial port: ENOTTY".
    The Errno branch of `osErrText` turns it into the generic file message
    ("the file could not be read or written, or it has a mistake"). That is
    translated but names the wrong thing.

  This breaks UX 2.5 and 2.1. The existing test
  (`internal/ui/hardware_test.go:44-49`) lists only the errors that are
  already mapped.
- Fix: in `hwErrText` add `errors.Is(err, context.DeadlineExceeded)` ->
  new `hw_err_timeout` ("The drive did not answer in time. Check the cable
  and the power, then try again."), `teensyrom.ErrProtocol` ->
  `hw_err_protocol` ("The device on this port did not answer like a
  TeensyROM. Check the port in Settings."), and `teensyrom.ErrNoStorage` ->
  `hw_err_badpath`. In `serial_unix.go:29`, wrap `ErrBadPort` so the existing
  `hw_err_badpath` text applies. Add these errors to both tests.

### R65C-P2: sidreloc and tracker export failure reasons are English

- Where: `internal/music/reloc.go:62-127` (`RelocFailed.Reason`: "page $%02X
  is not a usable address", "the file %s exists", "the result is not a
  usable tune: " + Go error, `relocReason` table, `err.Error()` of
  `toolchain.Run`), `internal/music/tracker.go:236-268` (`ExportError.Reason`
  "the song file does not exist", "the program failed", "the program made no
  file"); shown by `internal/ui/music.go:841` and `:873`.
- Scenario: Polish UI, sidreloc exits 8. The note reads "sidreloc nie
  powiódł się: no solution found" (probe). These are PageZero's own words,
  not quoted tool output, so UX 2.6 does not cover them. Breaks UX 2.1 and
  2.5.
- Fix: give `RelocFailed` and `ExportError` a kind (and the exit code),
  and map the kinds to `music_reloc_err_*` / `music_export_err_*` keys in EN
  and PL. Only the tool's output stays quoted (`outputLine`). A test checks
  both locales for every kind.

### R65C-P3: coverage write error shows a raw Go error

- Where: `internal/ui/coverage.go:114` (`data["Err"] = err` into
  `status_cov_write_error`, `en.toml:1723`).
- Scenario: `build/` is read-only, or a file is in the way. The status line
  reads "Code coverage: 42.0%, but the file could not be written: open
  /…/build/coverage.info: permission denied", in both locales. Breaks
  UX 2.5.
- Fix: `data["Err"] = s.osErrText(err)`. This can be done together with B1.

### R65C-P4: sidreloc and tracker export cannot be cancelled

- Where: `internal/ui/music.go:572` and `:756` (`context.Background()`),
  `internal/music/reloc.go:22` (`RelocTimeout` 60 s),
  `internal/music/tracker.go:188` (`ExportTimeout` 120 s); the panel only
  says `music_busy` to a second request.
- Scenario: a sidreloc run that searches for a long time (or a hung
  exporter) keeps the music panel busy for up to 60 or 120 s. Nothing in
  the UI can stop it, and closing the project does not stop it either
  (which leads to B2). This breaks UX 3.2 ("Long work shows progress and
  can be cancelled").
- Fix: keep a `cancel` in `musicJob`, created with
  `context.WithCancel`. Offer Cancel next to the running note and on
  Escape in the panel, and call it when the project closes or changes.

### R65C-R1: docs say the MEGA65 network warning comes at every Debug start

- Where: `docs/spec-en.md:459` and `docs/spec-pl.md:459` ("every Debug start
  warns"), `docs/mega65-debug.md:23` ("every Debug start shows a warning"),
  and the comment at `internal/xmega65/transport.go:20-21` ("before every
  debug start").
- Scenario: the code (`internal/ui/commands.go:286-302`, `mega65Warned`)
  asks once per run of the IDE. `docs/manual.md:3072-3076` and
  `CHANGELOG.md:617` say so. The design document and the spec describe the
  older behaviour of the owner-approved exception, so a reviewer checking
  the exception against the spec would flag correct code.
- Fix: say "the first Debug start in each run of the IDE" in
  `spec-pl.md` (Polish), `spec-en.md`, `mega65-debug.md` and the comment.

### R65C-R2: an emulator that ends during a reused run leaves "Running" behind

- Where: `internal/ide/controller.go:1139-1146` (the reuse sets `byUs` and
  takes the session out of `c.sess`), `:1380-1391` (hand-back: checks only
  `ctx` and `c.shut`), `:1404-1409` (no new `watch` for a reused session),
  `:1718-1736` (`watch` of the first launch returns silently because `byUs`
  is set).
- Scenario: Run with "reuse emulator" on. The user closes VICE (or it
  crashes) after the last monitor call of the reused run and before
  `c.sess = l`. The first watch sees the exit with `byUs` true and returns
  silently. The run then stores the dead session and publishes
  `KindRunning`. The status stays "Running" until the user presses Stop, and
  Apply Changes or Live writes fail with monitor errors. The window is
  short (one status publish), so this is rare.
- Fix: after `c.sess = l` under the lock, check `l.sess.Exited()` without
  blocking. When it is closed, clear `c.sess` and return `c.goneStatus` (or
  `KindExited`). Another option: in `watch`, when `byUs` is set, wait for the
  hand-back and look at `c.sess == l` again before going quiet.

### R65C-R3: "Insert include" of a graphics export can go into another file

- Where: `internal/ui/gfx_export.go:334-353` (`includeLineActions`: `line`
  is made relative to `s.cur` when the toast is built, and the action
  inserts into `s.cur` when it is clicked).
- Scenario: export a `.inc` file while `src/main.asm` is shown, switch to
  `lib/sprites/a.asm`, and click the toast's action. The include line with
  the path relative to `src/` goes into the other file, where the path is
  wrong. The build then fails with "file not found".
- Fix: capture the document (`doc := s.cur`) and, at click time, insert
  only when `s.cur == doc`. Otherwise recompute the relative path for the
  current document, or say that the source changed.

### R65C-R4: TeensyROM names can collide without the hash

- Where: `internal/teensyrom/path.go:20-31` (`RemotePath`: an ASCII
  character outside `[A-Za-z0-9._-]` becomes `_` without setting `lossy`).
- Scenario: two build outputs `my game.prg` and `my_game.prg` (or `a+b.prg`
  and `a_b.prg`) both become `/PageZero/my_game.prg`. `Send` deletes what is
  there, so the second send silently replaces the first program on the
  card. The comment at `:41-43` says the hash exists so that "different
  programs never share one path". Case also folds on the FAT card
  (`Game.prg` and `game.prg`). The reach is small (two outputs of different
  projects sent to the same card).
- Fix: set `lossy = true` for every replaced character, and fold the case
  in the hash input (or always append the short hash when the folded name
  differs from the original).

## Checked and fine

- `vice.Session`: one slot, a cancelled launch is waited for, a process
  that ends before `release` is not stored (`gone`). The dial and ping stop
  when VICE ends or prints a bind failure. A foreign monitor is caught by
  the nonce (`-netplayserver`, a resource that names no file). A port taken
  between probe and bind is retried 3 times. `Stop` kills at once when the
  monitor is lost and is idempotent.
- Controller: `Stop` and `Start` use `stopGen` so a late "Stopped" does not
  overwrite a new run. `Shutdown` waits for the job (bounded) and then for
  the emulator. A lost monitor closes VICE with `ErrVICEMonitorLost` after
  a grace period. The BASIC and machine watchers end with the client's event
  channel.
- Debugger event pump: never blocks the producer, bounded at 4096, state
  events kept or coalesced, the goroutine ends on `abort`.
- OpenCBM: fixed argument lists without a shell, drive 8-11, image must be
  an absolute regular `.d64` of a standard size whose name does not start
  with `-`. Output is read line by line with an over-long-line cut, capped
  lists, a drained pipe, and SIGINT on cancel.
- SD copy: safe 16-character names with a hash when lossy, Windows device
  names, folder validation for both systems (drive, UNC, no `\\.\`, no
  `..`), refuses a link or folder as the target, temp file plus fsync plus
  rename, size cap.
- TeensyROM: port names checked per OS, reads capped (`maxText`, `drain`
  64 KiB), deadlines on every read and write, context cancels through
  `SetDeadline`.
- Ultimate: http only, no credentials, path or query in the address. LAN
  addresses only, checked again at dial time on every resolved address
  (`lanOnly`, which defeats DNS rebinding to a public address). The password
  is refused with CR or LF (no header injection). Answers are capped
  (`MaxResponse` 64 KiB, chunked total, header budget). Redirects are
  refused.
- MEGA65 on Windows: the ide layer refuses a debug start without
  `MEGA65Network`, so no path skips the question. It connects to 127.0.0.1
  only. On macOS and Linux the monitor is a Unix socket in a 0700 folder,
  with a fallback for a long `TMPDIR`. Monitor lines and replies are capped.
- x16emu: arguments come from the machine table and settings, and
  `-fsroot` is the project root.
- Tape writing: names 1-16 bytes, end address bounds, file count and
  container size caps, `Bytes` repeatable.
- Graphics address input: `ResolveAddr` translates through `s.errText`.

## Not covered (budget)

- Debug dock panels in depth: Variables scopes, Watch, Memory, Registers,
  Call Stack, Profiler, Timeline, Rewind and Snapshots. Only their error
  sentences (`dbgerr.go`) and the coverage write were read. Their UX
  rules (6.3 click semantics, 3.5 empty states, 5.3 narrow layouts) were not
  checked here.
- Stepping, the BASIC debugger and drive debugging in
  `internal/debugger/session.go` beyond the pump (`hold`, `halted`, `loop`,
  `onResumed` were not traced). VICE crash during a step was not
  reproduced with real VICE. No VICE was started in this audit.
- `internal/xmega65/session.go` (1593 lines) beyond the transport and read
  caps; x16emu's own debugger flow.
- Memory maps and I/O of `internal/c128`, `plus4`, `vic20`, `x16`, `mega65`
  (data tables, not checked against the hardware documentation).
- `internal/ui/gfx_import.go` and `gfx_import_tiles.go` flows (only the
  goroutines were located). The gfx history trim (`noteTrim`) was not
  measured for memory.
- Music: tracker detection (`internal/music/tracker.go` beyond `Export`),
  `music_dock.go`, SID player keyboard.
- `reap.go` and `reap_ps.go` (orphan VICE reaping) were not read.
