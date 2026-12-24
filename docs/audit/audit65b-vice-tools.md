# Audit 65B: VICE path and asset tools

Branch `f158-audit65b` from `f28-int` (81dd5a4f, "Merge f157-drivelink").
Broad audit, read-only except this file. No GUI run, no `tools/verify`, no
full `./internal/ui` suite. No VICE was started (all probes are offline).
Probe tests were written, run and deleted again; nothing else is committed.
The coordinator stopped the audit early, so several areas are not covered.
They are listed at the end.

Classes: B = bug (wrong behaviour, crash, leak, security), P = rule break
that users see (UX principles, i18n), R = robustness or polish.

Totals: 0 B, 2 P, 4 R.

## Method

- `internal/vice/binmon`: `protocol.go`, `commands.go` and `client.go` read
  in full: framing, `MaxBody`, `items`, checkpoint, register, bank,
  display and version parsers, event queue compaction, `Call`/`CallMulti`,
  loopback check in `CheckAddr`/`Dial`. Probe fuzz `ParseDisplay`,
  `ParseVersion`, `ParseBanks`, `ParseRegisters`, `ParseRegistersAvailable`,
  `ParseCheckpoint`, `ParseMemory`, `ParseStop`: 1.9 M execs, no crash.
- `internal/debugger` text monitor: `textparse.go`, `drivemon.go`,
  `historymon.go` (`stopwatchAt`, `readUntilPrompt`, `with`/`run`). A probe
  over `net.Pipe` reproduced R1.
- `internal/vice/config.go` `args`: both monitors bind to `ip4://127.0.0.1`,
  `ExtraArgs` come only from the machine table (no setting and no project
  key feeds them), `-sounddev` only when asked.
- `internal/extools`: `Fetch` (https only, SHA-256 required, size cap),
  `Unzip`/`UntarGz` (path, link and budget checks), `Install` (marker,
  replacing a folder only when PageZero made it); `ui/xtools.go` confirm and
  result texts.
- `internal/snapshot/store.go` (IDs, index cap, `Inside` checks, Begin and
  Commit under the controller's `busy` guard), `debugger/rewind.go` (temp
  folder sweep, eviction).
- `internal/tilegen` (labels, include text, backslashes are refused by
  `project.CheckRelPath`), `internal/hvsc` (cache reader bounds, `validRel`),
  `internal/sidplay/session.go` (`Open`, lengths, `Tick`).
- Probe fuzzing with no crash: `sid.Parse` plus `Pages`/`Pans`/`SongSpeed`
  (1.2 M execs), `sfx.Parse` plus `Format` (0.28 M), `gfxfile.ReadFLIFile`
  and `ReadNUFLI`, and `disk` mutating operations on corrupted images with
  REL files and a D81 partition (`RELInfo`, `CheckREL`, `ReadRecord`,
  `WriteRecord`, `SetType`, `SetLocked`, `PartitionRW`+`AddFile`,
  `DeletePartition`, `CreateREL`, `CreatePartition`, re-`Open`; 100 s, with a
  3 s per-input watchdog, no slow input).
- Gfx live editing: `ui/gfx.go` `pushMemory`, `ui/gfxed/editor.go`,
  `ide/memwrite.go`, `ui/commands.go`.
- `profiler/export.go` CSV, `coverage/coverage.go` LCOV.

## Findings

### R65B-P1: live-edit errors of the graphics editors show raw Go errors

- Where: `internal/ui/gfx.go:268-281` (`pushMemory`),
  `internal/ui/gfxed/editor.go:432`, `:495`, `internal/ui/gfxed/tiles_live.go:35`,
  `internal/ui/commands.go:89-90`.
- Scenario: turn on Live in a sprite or charset editor while VICE runs, then
  quit VICE and paint one pixel. `Commit` calls `Push`, `pushMemory` returns
  `ide.ErrNoSession` as it is, and the editor shows `gfx_live_error` with
  `{{.Err}}` = "ide: no emulator is running". In Polish the sentence ends
  with this English Go text. A write that fails later in the background
  goes through `commands.go:90`, which uses `s.errText(err)`. `errText` only
  translates `ide.MsgError` and otherwise returns `err.Error()`, so a binmon
  error ("binmon: command 0x02: context deadline exceeded") also reaches the
  status line raw. Only `ErrWritesBusy` is translated. This breaks UX 2.5
  (no Go errors in the UI) and 2.1.
- Fix: in `pushMemory`, map `ide.ErrNoSession` to the existing no-session
  text (`gfx_live_no_session`) and pass every other error through
  `s.viceErrText` before wrapping it in an error. In `commands.go:90`, use
  `s.viceErrText(err)` instead of `s.errText(err)`. Add a test that the
  message holds no "ide:" or "binmon:" prefix in either locale.

### R65B-P2: Tools installer errors are not translated

- Where: `internal/extools/download.go:36-40` (`ErrNotHTTPS`, `ErrTooLarge`,
  `ErrHashMismatch`, `ErrUnsafePath`, `ErrLink`), `:413` ("the download has
  no %s"), `:426` ("%s exists and was not made by PageZero; it was left
  alone"); shown by `internal/ui/xtools.go:666` as
  `xt_install_failed` with `{{.Err}}` = `firstLine(err)`.
- Scenario: in the Polish UI, an install whose download does not match its
  pinned SHA-256 shows "Instalacja nie powiodła się: the download does not
  match its SHA-256; it was not unpacked". These are PageZero's own
  messages, not quoted tool output, so UX 2.6 does not cover them. This
  breaks UX 2.1 and 2.5. The same applies to the "exists and was not made by
  PageZero" refusal, which is the one the user has to act on.
- Fix: in `xtInstalled`, map the sentinels with `errors.Is` to new keys
  (`xt_err_not_https`, `xt_err_too_large`, `xt_err_hash`, `xt_err_unsafe_path`,
  `xt_err_link`). Make the two `fmt.Errorf` cases sentinels as well
  (`ErrNoBinary`, `ErrForeignFolder`, the folder or binary as a named
  field), with EN and PL entries. Raw curl or unpack errors stay quoted in
  the Tools log.

### R65B-R1: text monitor prompt detection can end an answer early

- Where: `internal/debugger/textparse.go:9-28` (`textAnswered`), used by
  `readUntilPrompt` (`internal/debugger/historymon.go:262`) and
  `stopwatchAt`.
- Scenario: `textAnswered` accepts any buffer whose trimmed end is `)` with
  `(C:$`, `(8:$` ... `(11:$` in its last 10 bytes. A drive memory dump
  (`DriveMemory`, `m 8:0300 8:03ff`) prints an ASCII column at the end of
  each line. If the bytes of a line's last 9 columns spell `(C:$1234)` and a
  read ends at that line's newline (VICE writes line by line, so this is a
  common read boundary), the answer is taken as complete. Reproduced with
  a probe over `net.Pipe`: `readUntilPrompt` returned only the first line,
  and `parseTextMemory` failed with "memory dump holds 16 bytes, want 32".
  The connection is then dropped, and the next command resyncs through the
  stopwatch marker, so there is no corruption. The user sees a spurious drive
  memory error that comes back whenever drive RAM holds such text.
- Fix: accept the prompt only at the start of the buffer or right after a
  `\n`: find the last `\n` before the trimmed end and require that the
  remainder starts with one of `promptDevices` and is no longer than
  `(11:$xxxx)`. Add the probe case as a regression test.

### R65B-R2: a multi-response call can buffer up to 4 GiB

- Where: `internal/vice/binmon/client.go:211` (`maxMulti = 4096`) and
  `deliver` (`:213`), with `MaxBody = 1 << 20` (`protocol.go`).
- Scenario: `CallMulti` (checkpoint list) keeps up to 4096 messages, and
  each body may be 1 MiB. A misbehaving monitor peer on the port can make
  PageZero hold about 4 GiB before the overflow ends the series. A
  checkpoint-info body is 22-23 bytes. The peer is local and must already
  have passed the nonce check, so the risk is low. The bound is still far
  from the "input is capped" rule (UX 7.3).
- Fix: track the summed body bytes in the waiter and set `overflow` past a
  small limit (for example 1 MiB in total). Alternatively, refuse a message of
  a multi series whose body is over 64 bytes when the command is
  `CmdCheckpointList`.

### R65B-R3: Tools confirmation names a raw settings key

- Where: `internal/i18n/locales/en.toml:4233` and `pl.toml:4233`
  (`xt_confirm_download`, "Then {{.Key}} in your settings is set to"),
  filled at `internal/ui/xtools.go:566` with `t.Setting` (for example
  `vice.mega65`, `images.mega65_rom`).
- Scenario: the install question shows "Then vice.mega65 in your settings is
  set to ...". UX 2.5 says no raw config keys in the UI.
- Fix: put the label of the Settings field (the name the Settings window
  shows for that path) in `{{.Key}}`. A table from `extools.Setting` to the
  settings label key is enough.

### R65B-R4: CSV export formula guard misses tab and CR

- Where: `internal/profiler/export.go:14` (`csvField`).
- Scenario: a field that starts with `\t` or `\r` followed by `=` is not
  prefixed. Some spreadsheets strip the leading whitespace and evaluate
  the field (OWASP lists `=`, `+`, `-`, `@`, tab and CR). Routine names come
  from labels and file names of the project, so the reach is small.
- Fix: use `"=+-@\t\r"` as the set of leading characters.

## Checked and fine

- Framing: start byte, API version and length are checked before the body.
  The body is read with `io.ReadAll` over a `LimitReader`, so a stalled
  peer costs nothing. Event queue: state events are kept and others dropped
  when the consumer lags. Request ids skip 0 and `EventID`.
- `CheckAddr` accepts only `127.0.0.1:port`. VICE's binary and text monitors
  are bound to 127.0.0.1. The Xemu transport dials `tcp4` 127.0.0.1 on
  Windows and a Unix socket elsewhere.
- Text monitor reads are capped (`readUntilPrompt` max, `stopwatchAt`
  `staleMax` with a sliding tail). Deadlines and context cancellation work
  through `SetDeadline`.
- Downloads: https only (also curl `--proto =https --proto-redir =https`),
  pinned SHA-256, size checked, temp folder removed, archive entries checked
  for paths, links and budget. An existing folder is replaced only when it
  carries PageZero's marker. `FormatFile` recipes (jar, crt) are left
  non-executable on purpose.
- Snapshot store: IDs validated, index capped at 1 MiB and 100 entries,
  folder and file checked with `project.Inside`. Saves are serialised by the
  controller's `busy` flag, so two Begins cannot pick the same ID.
- Rewind temps: sweep only exact-pattern real folders older than 24 h that
  hold only `rwNNNNNN.vsf`. Eviction keeps the current and the newest
  entries.
- HVSC: cache reader bounded and `validRel` on every path. Index paths
  outside the collection are refused.
- Tilegen: labels made safe (a leading digit gets `t_`), no backslashes or
  `..` can reach `out` (`CheckRelPath`), files written as a set.

## Not covered (stopped early)

- Controller run/debug flow in depth: restart, stop, VICE exit or crash
  during a step, reuse of a running VICE, port reuse after a crash
  (`internal/ide/controller.go`, `internal/vice/session.go` beyond the
  launch arguments, `reap*.go`).
- `internal/debugger/session.go` event pump and its races, stepping, the
  BASIC debugger, drive debugging beyond the text parser.
- Debug dock panels in `internal/ui` (Variables scopes, Watch, Memory,
  Registers, Call Stack, Profiler, Coverage, Timeline, Rewind and Snapshots
  tabs): not read; UX rules not checked there.
- Other machines: `internal/c128`, `plus4`, `vic20`, `x16`, `mega65` memory
  maps and I/O, `internal/xmega65/session.go` (only transport and caps
  looked at), x16emu flow.
- Graphics editors' undo, import and export UI (`internal/ui/gfxed`,
  `ui/gfx_import*.go`, `gfx_export.go`); only the file parsers were fuzzed.
- Music: `internal/music` tracker detection and `sidreloc` run,
  `internal/ui/music*.go`, SID player UI and keyboard.
- Tape writing (`disk/tapwrite.go`, `t64write.go`) beyond the existing
  fuzz tests; `opencbm`, `ultimate`, `teensyrom`, `sdcopy`.
- Docs against code: only the rewind and snapshot limits in the manual were
  checked (they match).
