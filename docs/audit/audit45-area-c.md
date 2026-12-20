# Audit 45, area C (texts, docs, release tooling after audit 44)

Branch f67-audit-c from f28-int (734e12ed). Read-only except this file. No GUI run, no CLI probe.

## Scope

Locales (en/pl, `.z` data), CHANGELOG `[Unreleased]`, the AppImage work (`docs/release.md`, README, `tools/release/install.go`, `appimage.go`, `linux.go`, `linux/build.sh`), HANDOVER, manual, README, spec sync, the `go vet` linux failure, and hard-coded English in `internal/ui`. Diff base for "new in audit 44": `git diff 4cbd3776..734e12ed`.

## Method

- Locale parity by script (tomllib): flattened keys, `{{.X}}` and `%` placeholders, `[[Name:a|b]]` plural groups (en 2 forms, pl 3 forms), whitespace and empty values. Keys used in Go code were compared with `en.toml`. `go run ./tools/zdata` was run and `git status` checked.
- CHANGELOG: every `[Unreleased]` bullet measured in characters; `git diff v1.5.0 -- CHANGELOG.md` read for removed lines; each bullet matched to the code diff.
- AppImage: names, URLs, versions and SHA-256 values compared by eye across `appimage.go`, `release.md`, `build.sh`, `install.go`, README and manual; `gh release view v1.5.0 --json assets`; `.gitignore` checked with `git check-ignore`; the exit path of a missing tool traced through `main.go`.
- Docs: HANDOVER, manual and README read against the audit 44 fix list (`git log 4cbd3776..734e12ed`); spec files compared line by line (heading level, bullet, code-span count).
- Vet: `GOOS=linux go vet ./...` and per-package runs on the host (macOS arm64, cgo on).
- English text: regex scans of `internal/ui` for capitalised multi-word literals and for status/note/err assignments.
- `go test ./internal/i18n ./tools/release` (both pass).

## Key findings

Totals: BUG 0, PROBLEM 5, PROPOSAL 6.

- PROBLEM-1 README Linux table row is broken by an unescaped `|`.
- PROBLEM-2 HANDOVER "Deferred to after 1.5.0" lists three items that audit 44 fixed; no audit 44 state.
- PROBLEM-3 Manual does not describe three audit 44 behaviours (history rebuild, single Replace and Rename Symbol skipping read-only files, foreign import refusing links out).
- PROBLEM-4 CHANGELOG bullet cites a 1.5.0 wording that is not in the released texts.
- PROBLEM-5 Manual section 22 still says the AppImage was not built.
- Locale parity, `.z` data, CHANGELOG length and history, AppImage pins and release failure path: clean.

## Results by task

1. Locales: en and pl both 5347 keys, no missing or extra key, no empty value, no whitespace mismatch. `go run ./tools/zdata` leaves no diff. The keys added or changed by audit 44 (`findfiles_file_readonly`, `hist_damaged_toast`, `side_follow_failed`, `side_follow_why_outside`, `side_follow_why_readonly`, and the changed `rename_done_skipped`) have the same placeholders in both files; the changed `rename_done_skipped` keeps a 2-form group in en and a 3-form group in pl; all new keys are used in Go (`findfiles.go` 557 and 616, `commands.go` 73, `tomlfollow.go` 131-135). Placeholder differences that remain are expected: `_one` plural forms where pl prints `{{.N}}` and en says "one"; literal braces and `%` in some strings. See PROPOSAL-1 for plural groups that en has and pl rewrote away.
2. CHANGELOG: 12 bullets, 86 to 286 characters, all at most 400. `git diff v1.5.0 -- CHANGELOG.md` has 15 added lines and 0 removed; only Unreleased changed. Claims match the code except PROBLEM-4. See PROPOSAL-2 (three bullets hold more than one topic).
3. AppImage: names, URLs, versions and the four SHA-256 values agree in `appimage.go`, `release.md` and `build.sh` (which now takes them from the environment). `install.go`, manual 3.3 and README use `pagezero-X.Y.Z-linux-<x86_64|aarch64>.AppImage`; the FUSE note is in `install.go`, manual and `build.sh`, not in README (PROPOSAL-3). v1.5.0 has both AppImages. A missing tool fails three ways: `ensureAppImageTools` (before the containers), `build.sh` (exit 1 on a missing tool or runtime), and `checkAppImages`; `main.go` 183-196 then exits 1 and never publishes. See PROBLEM-1, PROPOSAL-3, PROPOSAL-4.
4. Docs: see PROBLEM-2, PROBLEM-3, PROBLEM-5. `spec-en.md` and `spec-pl.md` are both 459 lines with the same headings and bullets; the only structural differences are two bullets of the scratchpad paragraph (lines 203-204) split in another place, which is translation, not drift. Neither file changed since 4cbd3776.
5. Vet linux: expected, see PROPOSAL-5.
6. Hard-coded English: see PROPOSAL-6 and the known open item.

## Findings

### PROBLEM-1 README Linux row contains an unescaped pipe (S)

`README.md:114`: the row ends with `` `pagezero-X.Y.Z-linux-<x86_64|aarch64>.AppImage` ``. In a GFM table a `|` splits the cell even inside a code span unless it is written `\|`. Failure: GitHub renders the cell cut after `<x86_64`, with `aarch64>.AppImage` as an extra third cell (ignored or shown as a stray column), so the one row that names the AppImage is wrong on the project's front page. The same name is written with a comma in manual line 163, which is fine. Fix: write `pagezero-X.Y.Z-linux-x86_64.AppImage` and `...-aarch64.AppImage` as two spans joined with "or", or escape the pipe.

### PROBLEM-2 HANDOVER is not current after audit 44 (S)

`docs/HANDOVER.md:34-41` ("Deferred to after 1.5.0"): says `gfxed.WriteFileAtomic` replaces links with plain files, Rename Symbol and single-hit Replace still write read-only files, and `WriteSet` is not transactional. Audit 44 fixed all three (`292376ec`, `bdffd8a9`, `gfxed/files.go`, CHANGELOG Unreleased bullets 4 and 5). Failure: the next session plans work that is done, or distrusts the writers. Also missing: any mention of audit 44 (`docs/audit/audit44-*.md`), and the two items that `progress.md:98` says stay open (localhist case-sensitive keys, the English-only foreign import warning). Lines 200: "`appimagetool` (in `tools/release/linux/`, git-ignored)" is listed as something to install; since `1ce1369c` the release tool downloads and verifies it (needs network on the host). The header date (2026-12-19) is a day behind. Fix: delete the three fixed items, add one audit 44 line with the open items, reword line 200.

### PROBLEM-3 Manual lacks three audit 44 behaviours (S)

- `docs/manual.md:3708-3710` says only "Replace in Files leaves read-only files alone and counts them". Since `292376ec` a single Replace (Mod+Enter) and Rename Symbol also leave a read-only file alone, with the status `findfiles_file_readonly` and the changed `rename_done_skipped` text. A user who marks a file read-only and runs Rename Symbol will not find this documented.
- `docs/manual.md:4469`: "A damaged index or copy is ignored, never shown." Since `71d468ca` and `87cae2aa` a damaged index is rebuilt from the saved versions, kept as `index.json.bad`, and a toast says so once; a missing index is rebuilt silently. A user who finds `index.json.bad` in the cache folder has no explanation.
- `docs/manual.md:2885-2910` (import from C64 Studio / CBM prg Studio): no word that a file behind a folder link out of the project is skipped and named in `IMPORT.md`, that a failed import is removed again, or that Windows device names are refused (`a9ccfb74`).

Fix: one sentence each at those places. Portability Fix (manual 8.7, line 2543-2548) also does not say that a file with unsaved edits is refused and that the toast offers Undo (`53a8e0b7`); same fix, one more sentence.

### PROBLEM-4 CHANGELOG cites a 1.5.0 wording that cannot be found (S)

`CHANGELOG.md:19`: "This corrects the 1.5.0 wording, which said such a set could end half new." `git grep -i 'half new\|together\|WriteSet' v1.5.0 -- CHANGELOG.md docs/manual.md README.md` finds no such sentence; the only trace is `HANDOVER.md` ("`WriteSet` is not transactional"), which is an internal note, not release text. Failure: the release notes of the next version claim a correction of text that users never read. Fix: drop the sentence, or name the place that said it.

### PROBLEM-5 Manual still says the AppImage was not built (S)

`docs/manual.md:7727-7728`: "The AppImage was not built in the last verified run." `gh release view v1.5.0` lists `pagezero-1.5.0-linux-x86_64.AppImage` and `...-aarch64.AppImage`, and `release.md` (Linux row of the verified table) says both were built and smoke-tested. The manual contradicts README, `install.go` and `release.md`. Fix: delete the sentence, or say the AppImage ran only in the container smoke test, not on a desktop.

### PROPOSAL-1 Plural groups that en has and pl rewrote away (S)

Script output of keys whose en text has a `[[Name:a|b]]` group that pl lacks or counts differently: `rt_fam_aslax`, `rt_fam_asrax`, `rt_fam_shlax`, `rt_fam_shrax` (`N`), `status_build_crt` and `status_build_crt_warnings` (`Banks`), `prg_export_done` (`N`), `status_apply_ok*` (`Bytes`), `hot_patch_applied` (`Arg5`) and `rename_confirm` (`Closed`: pl names the count in brackets instead). All read correctly; none is new in audit 44. Risk: a later edit that adds a group to one language only passes the tests. Fix: let `internal/i18n` tests list the deliberate exceptions, so a new difference fails.

### PROPOSAL-2 Three CHANGELOG bullets hold more than one topic (S)

`CHANGELOG.md:12` (portability fix: safe writer, hard link, sync), `:13` (guard, history, reload, Undo), `:25` (import cleanup and Windows device names), `:26` (rename: inside project only, status line, history). Each is under 400 characters but mixes two or three changes; the project rule is one topic per bullet. Fix: split bullets 12/13 into "how it writes" and "what it guards", and 25 into two.

### PROPOSAL-3 README Install steps lack the FUSE note; `-publish-only` does not check the package set (S/M)

- `README.md:129` says "`chmod +x` the AppImage and run it", with no `--appimage-extract-and-run` hint; `install.go:86`, manual line 328 and `build.sh` have it. Fix: add one clause.
- `tools/release/publish.go:115-135` (`verifySums`) only checks that every file in the folder is listed and matches. A folder built with `-os macos` or from an older run (no AppImage, no `.deb`) passes and is published. The "no AppImage fails the release" rule holds for a build (`linux.go:103`) but not for `-publish-only`. Fix (M): `verifySums` also requires the expected names for the version (dmg, both zips and setups, both tarballs, both debs, both AppImages) unless a flag says "partial".

### PROPOSAL-4 `runtime-*` and `appimagetool-*` are ignored by name pattern only (S)

`.gitignore:8-9` ignores `/tools/release/linux/appimagetool-*` and `/tools/release/linux/runtime-*`. The `.part` temp file of `downloadFile` (`appimage.go:93`) is covered by both patterns, so no leak today. Failure scenario: a rename of the pinned file names (new upstream naming) would put a 40 MB binary in `git status` unnoticed. Fix: ignore everything in that folder except the tracked files (`!` list), or add a test that every `appimageInput.File` is ignored (`git check-ignore`).

### PROPOSAL-5 `vet linux` is never really run on the host; the SKIP is correct but wide (M)

Why it fails: `third_party/gioui.org/internal/vk` has `//go:build linux || freebsd` and `import "C"` (cgo, `vulkan.go`). When `GOOS` differs from the host, Go turns cgo off, so every file of the package is excluded, and `gioui.org/app` imports it. Expected, not a bug. Reproduce: `GOOS=linux go vet ./...` prints "build constraints exclude all Go files in .../internal/vk" for `cmd/pagezero`.

`tools/verify/main.go:251-252` handles it: a cross-vet step (`crossCgo`) whose output contains that text becomes SKIP with "needs a cgo cross toolchain". On the host that is right, and `vet windows` runs because Gio on Windows needs no cgo for vet.

The weak point: Go aborts the whole `go vet ./...` on a package load error, so no package of the 130 non-Gio ones is vetted for linux either. `GOOS=linux go vet ./internal/procstat ./internal/teensyrom ./internal/fsutil ./internal/ui/appearance` runs clean, but `verify` never runs it. Files that exist only on linux (`internal/procstat/procstat_linux.go`, `internal/teensyrom/serial_linux.go`, `internal/ui/appearance/system_linux.go`, the `_unix.go` files) are therefore vetted only by the Docker `go test` (which runs a vet subset). Fix: on SKIP, rerun `go vet` over `go list -e -f '{{if not .DepsErrors}}{{.ImportPath}}{{end}}' ./...` for that GOOS and report "SKIP (Gio packages)" with the count vetted. Report-only; nothing was changed.

### PROPOSAL-6 English text outside i18n (S)

Scan of `internal/ui` found no user-facing literal outside `tr.T`. What remains is generated file content: the snippet file template (`snippets.go:293`, `# name = "Fill the screen"`) and the script template (`scripts.go:509-514`, a Lua comment, the command title "Upper Case Selection" and `pz.status("Select some text first")`). They are written into the user's files, so English is a choice, but the Polish UI writes an English example. Fix: decide and state it in the manual, or put the templates through i18n like the project comments (manual line 1626 says comments follow the language).

### Known open item (recorded, not new)

The English-only foreign import warnings: `internal/foreignproj/c64studio.go` (371-531), `cbmprg.go` (75-140), `foreignproj.go` (399-461) and the `IMPORT.md` text. The audit 44 fix adds one more English string in the same style (`foreignproj.go`, "a link in its path leads outside the project folder"). Same open item, same fix: key the warnings and render them in the UI language.

## Checked and fine

- en and pl keys equal (5347); no missing, extra or empty value; `.z` files match (`go run ./tools/zdata` leaves a clean tree); `go test ./internal/i18n ./tools/release` pass.
- Every new audit 44 key is used in code; the toast key `hist-damaged` is fired once per store (`TakeDamaged`).
- CHANGELOG released sections unchanged since `v1.5.0` (15 added lines, 0 removed); no bullet over 400 characters.
- AppImage pins: appimagetool 1.9.1 and type2-runtime 20251108 with the same four SHA-256 values in code, `release.md` and (through the environment) `build.sh`; names `pagezero-<v>-linux-<arch>.AppImage` agree in code, manual 3.1/3.3, install notes and `release.md`; a missing tool fails the release in three places.
- Specs in sync.

## Not checked

- Polish wording of the new strings beyond term and placeholder checks (grammar of the third plural form of `rename_done_skipped` was read, not tested with numbers).
- Whether the download in `ensureAppImageTools` works against GitHub today (no network call was made; the release of 1.5.0 shows that the build side works).
- The tooltips and accessible names the CHANGELOG claims for the Git and Help panels (`gitpanel_view.go`, `helppanel.go`) were read in the diff, not run.
- Manual sections not touched by audit 44 against the code; the full list of CHANGELOG bullets of 1.5.0 and older.
- `docs/competition.md` after its audit 44 rewrite beyond reading the diff.
- Hard-coded English outside `internal/ui` (CLI, MCP, LSP, DAP texts, `internal/ide` messages): the CLI claims to follow the UI language and was not run.
- `tools/verify` and the full `go test ./...` were not run; only the two packages named above.
