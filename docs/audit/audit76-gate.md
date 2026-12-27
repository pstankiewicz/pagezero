# Audit 76: release gate for 1.10.5 (regression only)

Branch `f28-int` at `0c97167d`, main checkout, read only.
Scope: `git diff v1.10.4..0c97167d` (`v1.10.4` is `d8de681e`; 40 files,
about 1490 lines added). The merges of
`git log --first-parent v1.10.4..0c97167d`:

- f242-listing: MCP `export_listing` (`internal/mcp/exportlisting.go`,
  `internal/prginfo/export.go`, shared with Build > Export PRG BASIC Listing
  as Source in `internal/ui/prginspect.go`), `listing` `parts`,
  `from_line`/`to_line`, `path`/`overwrite`, `writeProjectText`
  (`internal/mcp/listing.go`);
- f244-diskboot: MCP `run` `boot: "attach"` and `type_after_boot`
  (`internal/mcp/debug.go`, `Job.Attach`/`TypeAfterBoot`, `attachRefusal`
  in `internal/ide/controller.go`);
- f243-relprofile: `defines` on MCP `build`, `run`, `listing` and
  `export_listing` (`build.Options.Defines`, `checkDefines`,
  `CompileRequest.Overrides`), profile defines replace structured BASIC
  numeric consts (`sbasic.Options.Defines`/`Overrides`, `applyDefine`,
  `checkOverrides`), needs built without the overrides;
- f245-assistincl: machine code assistant scope limit 64 to 256 files and
  `Complete: whole` (`internal/build/machinescope.go`,
  `internal/lang/mcassist/asm_scope.go`);
- f241-needscase (was already in the f28-int history the others merged).

This is a regression-only check, not a fresh sweep. Findings not reproduced
are marked PLAUSIBLE.

Verdict: **ready after three fixes (P1, P2, P3)**. No blockers. Three
should-fix bugs, all reproduced: a profile or call define written in another
case than the const is silently ignored (P1), so a release build can keep
its debug code; `run` with `defines` and a preload builds the preload
targets with the defines and fails (P2); `basic_cost` (and the IDE's
structured BASIC views) describe a different program than the one built once
profile defines apply (P3). Two documentation problems, nine remarks.
Targeted tests pass.

How the probes worked: an exported copy of `0c97167d` (`git archive`) in a
scratch folder, with temporary tests there; nothing in the repository was
changed except this file. No GUI, no VICE, no x64sc was started.

Tests run (`-count=1`, main checkout): `internal/build`,
`internal/lang/sbasic`, `internal/lang/mcassist`, `internal/prginfo`,
`internal/cli`, `internal/i18n`,
`internal/ui -run 'Key|Locale|Message|Diag|Prj|I18n'`,
`-race internal/mcp -run 'Listing|Export|Define|Boot|Attach|Profile|WriteFile'`,
`-race internal/ide -run 'Attach|Preload|Reload|Reuse'`: all ok. `go vet`
(host and `GOOS=windows`) of `internal/mcp`, `internal/build`,
`internal/ide`, `internal/prginfo` (and host `internal/lang/sbasic`): clean.
`gofmt -l internal/`: clean.

## Checks that passed

- Merge resolutions. `internal/mcp/debug.go` keeps f243's `defines` (schema,
  argument, `Job.Defines`, answer `defines`) and f244's `boot` and
  `type_after_boot` (schema, checks, `Job.Attach`/`TypeAfterBoot`, gate and
  answer). `internal/mcp/listing.go` keeps f242's `buildListing`,
  `writeProjectText`, `parts`/ranges/`path` and f243's `profile`, `defines`,
  answer `profile`/`defines` and the defines in the second compile (moved
  into `builtListing.defs`/`over` and `compileSource`, used by both
  `addSourceMap` and `export_listing`'s variable table).
  `internal/mcp/exportlisting.go` (new on f242) got `profile` and `defines`
  in the merge, with `profile`/`defines` in its answer. Nothing of either
  side is lost.
- Writes of `export_listing` and `listing` `path`: every tool except the
  `open` ones goes through `s.trust()`, so an untrusted folder is refused
  before anything is built or written. `writeProjectText` does what
  `write_file` does: `projectPath` (no `..`, absolute paths, drive letters,
  links leading out), `checkWritable` (`.git`, blocked folders, names and
  extensions), `checkWritableReal` (the real place after links, dangling
  links refused), `pagezero.toml` refused, `MkdirAll` then `projectPath`
  again, `writeAtomic`; an existing file needs `overwrite`, a folder is
  refused. Probed in the scratch copy: a folder link to outside
  (`out/x.bas`, `out/new/y.bas`), a file link into `.git`, a dangling link:
  all refused for both tools, nothing written outside.
- `defines` validation: `checkDefines` runs in `buildTarget` before any
  tool: at most 32, names `[A-Za-z_][A-Za-z0-9_]*` up to 64 bytes, values in
  int32, languages sbasic, asm and C only; keyed errors with EN and PL
  strings and `prjMessage` cases. JSON floats or out-of-int64 values fail in
  `decode`. The incremental key (`newIncr`) hashes the merged defines, the
  entry is per target and profile, so the next build without defines builds
  again; structured BASIC is not cacheable. A failed restore keeps
  `res.Defines`. `buildNeeds` clears the overrides for the needed targets;
  Rebuild All builds the other targets before `bopts.Defines` is set.
- `Workspace.SetDefines` copies the map; every MCP call opens a fresh
  workspace, so defines never leak into a later call.
- Boot attach state: `attachRefusal` after the build (debug, non-C64 or
  non-VICE, cartridge, dialect, guest, loader, non-disk output); the attach
  run is never reused (`!job.Attach` in the reuse condition) and attempt 0
  ends the earlier emulator; `watched`, `watchedMC`, `viaMonitor`, `entry`
  and SYS starts are all off, so no monitor watch or checkpoint is left
  behind; `launchSig` includes `Disk8`, so a later plain run never reuses
  the attach emulator; `setStartGate(ws, nil)` clears the gate, so
  `waitAutostart` returns at once and `type` is not held back.
  `type_after_boot` goes through `petsciiKeys` (512 keys).
- `Complete: whole` only switches off the undefined-name check: the
  undocumented-opcode and origin checks were already off for an incomplete
  scope (`IllegalOK` is set, `External` is nil). A file of a project that the
  scope does not cover gets `Complete: false` from `asmOptionsFor`, so a file
  past the 256-file limit is not judged either.
- `prgExportListing` gives the same bytes as before (`ExportText` with zero
  options is `l.Text`, `ExportName` is the old naming). `UpperOutsideCodes`
  is one pass.
- CLAUDE.md: no regex added, no listener, no ROM bytes; the real-VICE test
  `TestRealBootAttach` uses `realRig` (sound off); the new UI strings are in
  `en.toml` and `pl.toml` (and the `.z` files changed with them).

## Blockers

None.

## Should fix

### R76-P1: a define in another case than the structured BASIC const is ignored (profile) or reported as unknown (call)

`internal/lang/sbasic/compile.go:373-396` (`applyDefine` looks up
`c.opts.Overrides[name]` and `c.opts.Defines[name]` with the lower-case token
text), `:399-413` (`checkOverrides`), `internal/build/defines.go:33-42`
(`checkDefines` accepts upper case), `docs/manual.md:3287` (the 8.1 example
right above the new text uses `defines = { DEBUG = 1 }`).

Structured BASIC names are lower case after the lexer (`tokens.go`:
"a variable, constant, label or sub name, lower case"), but define names keep
their case. Scenario: `pagezero.toml` has the manual's own style,
`[profiles.release] defines = { DEBUG = 0 }`, and the program has
`const DEBUG = 1` with `if debug then ... end if`. `build` with
`profile: "release"` gives a program that still contains the debug block,
with no warning (a profile define that matches no const is ignored by
design). The same name in the MCP `defines` argument gives the error "the
define DEBUG is not a const of the program" although the program has
`const DEBUG = 1`.

Reproduced (scratch copy, `sbasic.Compile` of `const DEBUG = 1\nif debug
then print "dbg"\nprint 1\n`): `Defines {"DEBUG": 0}` gives consts
`map[debug:1]` and `10 print"dbg":print 1`; `Overrides {"DEBUG": 0}` gives
`error: the define DEBUG is not a const of the program`; only `debug` works.

Fix: in `applyDefine` and `checkOverrides` compare names case-insensitively
(build lower-cased copies of `Defines` and `Overrides` once in `Compile`;
when two defines differ only in case, the override wins, and two overrides
that fold to the same name are an error). Say in manual 3.5 and 8.1 that
structured BASIC names ignore case. Test: `DEBUG` in `Defines` and in
`Overrides` against `const debug` and `const DEBUG`.

### R76-P2: `run` with `defines` builds the preload targets with them

`internal/ide/controller.go:944` (`bopts.Defines = job.Defines`) and `:1013`
(`resolveRunPreload(..., realBuild, bopts, ...)`).

The overrides are documented as "only the target asked for gets them, not
the targets it needs", and `buildNeeds` clears them, but the preload targets
are built with the same `bopts`. Scenario: `run {"target": "game", "defines":
{"debug": 0}}` where `game` (structured BASIC) has `preload = ["music"]`:
when `music` is BASIC, Prog8, a cartridge or any language other than sbasic,
asm or C, the run fails with `preload target "music": build: language ...
takes no defines`; when it is structured BASIC without `const debug`, it
fails with "it does not build (1 errors)"; when it is assembler, it is built
with `-Ddebug=0` and its incremental entry is replaced. The same holds for
the MCP `preload` argument.

Reproduced (scratch copy, `ide` rig: `main` sbasic with `preload = ["lib"]`,
`lib` plain BASIC, `Job{Run: true, Defines: {"debug": 0}}`): status
`KindError`, `preload target "lib": build: language "basic" takes no
defines`.

Fix: hand `resolveRunPreload` a copy of `bopts` with `Defines = nil` (as
`buildNeeds` does). Test: the rig above must start.

### R76-P3: `basic_cost` and the IDE's structured BASIC views compile without the profile defines the build now applies

`internal/basiccost/source.go:41` (`sbasic.Compile` without `Defines`),
called by `costStatic` (`internal/mcp/basiccost.go:200`) and by the IDE's
BASIC cost (`internal/ui/basiccost.go:327-333`); also
`internal/preview/basic.go:79`.

Until 1.10.4 a profile's defines never reached structured BASIC, so a second
compile without them matched the build. Since f243 the build replaces the
consts, the second compiles do not. Scenario: `default_profile = "release"`,
`[profiles.release] defines = { debug = 0 }`, `const debug = 1` and an
`if debug then` block. `basic_cost` builds the release program and then
reports the static costs (bytes, line numbers, the source map, and with
`profile: "builtin"` the attribution of CURLIN cycles to lines) of the debug
program, which is not what runs.

Reproduced (scratch copy, MCP rig with that project): `listing` gives one
line, `10 print"done"` (about 15 bytes), while `basic_cost` reports
`bytes: 29`, `end: 2078`: the costs of `print"a":print"b":print"c":print"done"`.

Fix: pass the profile's defines (and, where a call has them, its overrides)
to `basiccost.Source` (a `Defines` field handed to `sbasic.Compile`), from
`costStatic` with `p.Profiles[doc.Profile].Defines`; the IDE cost gutter and
the preview take the profile the IDE builds with. Test: the rig above,
`basic_cost` total equals the listing.

### R76-P4: manual 3.5 lists `defines` and `profile` without `export_listing` (and `profile` without `listing`)

`docs/manual.md:589`, `:649-654`, `:900-911`.

The `profile` paragraph says it applies to "`build`, `test`, `run` and
`game_test`", the `defines` paragraph to "`build`, `run` and `listing`";
`listing` and `export_listing` take both (CHANGELOG says `profile` on
`listing`; the `export_listing` CHANGELOG entry and its manual paragraph do
not mention either). Line 589 ("A call that needs BASIC (`listing`,
`basic_cost`, ...)") leaves out `export_listing`. The `definesProp` comment
says "build, run and listing" (`internal/mcp/buildtools.go:117`).

Fix: name all four tools in both paragraphs and in the CHANGELOG lines, add
`export_listing` to line 589 and the comment.

### R76-P5: `type_after_boot` is documented as at most 1024 bytes, which is not checked

`internal/mcp/debug.go:267-274`; `docs/manual.md` 3.5 (`run` `boot`),
CHANGELOG ("1024 bytes, 512 keys"), the tool description.

The schema's `maxLength` is not enforced by the server (the `type` tool
checks `len(a.Text) > maxTypeText` itself), so `run` takes any length up to
512 keys. Reproduced: `{"boot": "attach", "type_after_boot": "{clr}" x 300}`
(1500 bytes) passes the key check and reaches the target check. Harmless (the
key cap holds and `petsciiKeys` is linear), but the documented limit is
wrong.

Fix: add the same `len(a.TypeBoot) > maxTypeText` refusal as `type`.

## Remarks

- R76-R1: `run` `boot: "attach"` with `preload` (argument or the target's
  `preload` key) accepts it and drops it without a word: the blocks are
  resolved (and their targets built) but nothing writes them, because
  `viaMonitor`, `watched` and reuse are all off for attach
  (`internal/ide/controller.go:1193-1194`). By code reading. Fix: refuse
  preload with attach in MCP and in `attachRefusal`, or write the blocks
  after READY before the keys are typed.
- R76-R2: the READY wait does not report a miss. `typeGuest` drops the
  `seen` result of `TypeWhenReady` (`internal/ide/controller.go:213`), which
  types the keys anyway after 30 s; `run` then answers `started: true`
  although the manual says it returns "once `READY.` shows" (for example
  with a cartridge or a JiffyDOS-like ROM configured in VICE that never shows
  READY.). Fix: return `seen` and add `"ready": false` with a warning.
- R76-R3: `listing` with `path` and `overwrite` can replace any writable
  project file, sources included (probed: a link `build/src.txt` to
  `src/main.sbas` replaced the source with JSON; a direct path does the same),
  while the tool is marked neither destructive nor read only, unlike
  `export_listing` (`internal/mcp/listing.go:199`). Fix: mark it
  `destructive: true`, or limit `path` to `.json` (or to `build/`, as
  `screen` does for its png).
- R76-R4: Apply Changes on a run that MCP started with `profile` and
  `defines` builds with the job's defines but not the job's profile
  (`internal/ide/hotreload.go:505-511`: only `job.Debug` picks a profile).
  The profile part is older than this release; with f243 the reload now
  mixes the default profile with the release overrides. Fix: set
  `bopts.Profile = job.Profile` when it is not empty, as `run` does.
- R76-R5: `mcassist.MaxIncludes` cuts the include list of one file at 256
  without telling the scope (`internal/lang/mcassist/asm_scope.go:69-75`);
  `whole` stays true when the files past the cut are duplicates of earlier
  ones, and then names defined after the cut are reported as undefined
  again. Rare (it needs more than 256 include lines with at most 256 distinct
  files). `TestMachineDiagnosticsTooManyFiles` passes because of the file
  limit, not the include cut. Fix: a `Scan.IncludesCut` flag that sets
  `whole = false`.
- R76-R6: an incomplete scope (a missing include, for example a generated
  file before the first build, or an include outside the project) now
  switches the undefined-name check off for the whole target without any
  hint. That is better than the false reports of 1.10.4, but a user loses the
  check silently. Fix (later): an info diagnostic once per target ("names are
  not checked: include X was not found").
- R76-R7: the CHANGELOG says the default `listing` result is "the same as
  before plus `total_lines`"; it also has `profile` now (always, since the
  build reports the profile it used). With `parts` without `source_lines`
  and `variables`, the second compile is skipped and `stale` is no longer
  reported.
- R76-R8: `writeProjectText`'s size refusal suggests `from_line, to_line`
  also for `export_listing`, which has no such arguments
  (`internal/mcp/listing.go:159`); unreachable in practice for a BASIC
  listing, but the text should name only what the tool has. `export_listing`'s
  `lines` is `strings.Count(text, "\n")`, one short when the last line has no
  newline.
- R76-R9: `attachRefusal` returns English strings as a `RunError`
  (`internal/ide/controller.go:2318-2331`); only MCP sets `Attach` today, so
  no UI shows them, but a future menu command needs keyed errors
  (ux-principles 2.1).

## Order of work

1. R76-P1 (case-insensitive define names in structured BASIC) and R76-P2
   (no defines for preload targets), each with its test.
2. R76-P3 (profile defines in `basiccost.Source`, MCP and IDE), with the rig
   test.
3. R76-P4 and R76-P5 (documentation, the byte check).
4. Remarks when convenient; R76-R1, R76-R2 and R76-R3 first.
