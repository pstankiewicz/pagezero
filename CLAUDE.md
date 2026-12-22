# PageZero – working rules

PageZero is a lightweight C64 IDE in Go and Gio. Read `docs/HANDOVER.md` for
the current state and `docs/spec-en.md` (English) or `docs/spec-pl.md` (the
original) for the spec.

## Talking and writing

- Talk to the owner in Polish, briefly.
- Everything persisted is in English: code, comments, commits, docs, PRs and
  issues. The exception is `docs/spec-pl.md`, which stays Polish. Keep
  `docs/spec-en.md` in sync with it.

## Git

- Commit as `void <piotr.stankiewicz@gmail.com>`, with no trailers at all: no
  Co-Authored-By and no "Generated with" lines, in commits or PR bodies.
- Use merges (`--no-ff`), never rebases. Never force-push.
- Push only when the owner asks. Never merge PRs; that is the owner's call.
- Never commit or ship ROM data. C64 ROMs come only from the user's VICE
  install or from ROM files the user points to, at runtime (owner,
  2026-12-22, for the built-in emulator).

## How the work is done

- The main session does not write code. It hands each piece of work to
  Sonnet agents, one git worktree per agent, and reviews their diffs against
  the spec and these rules. Independent pieces run in parallel. An
  integration branch merges them.
- Verify locally with one command: `go run ./tools/verify` (`-quick`, `-all`,
  `-bench=false`); it runs gofmt, go vet (host and `GOOS=windows`), `go test`,
  `go test -race` and `tools/bench`. GitHub Actions minutes are used up, so
  do not push to trigger CI and do not chase CI failures.
- Keep the budgets: startup 400 ms, RAM 75 MB without a project and 120 MB
  with a 50-file project (macOS lifetime peak), idle CPU 0.5 %, binary 40 MB.
  Do not change how the bench measures. Usability comes before tight numbers,
  but there must be no memory leaks: keep the soak tests passing.

## UX rules

- Every interface change follows `docs/ux-principles.md`. Agents read it
  before they start, and reviews check each diff against it.

## Code rules

- No regexes that can go quadratic. Prefer hand-written scanners and keep
  everything linear.
- Validate everything read from external processes: cap lengths and parse
  defensively.
- Support Windows paths (drive letters, backslashes) and CRLF from day one.
  Paths from projects never escape the project root.
- Project files never name programs to run.
- Monitors and sockets listen on 127.0.0.1 only.
- VICE in tests runs with `-sounddev dummy`. Exception (owner, 2026-12-16): a test that must read the SID (dummy does not clock it) may use `-sounddev wav` writing into a temp folder.
- Screenshots show only the app's own window, built from synthetic data, and
  are checked for personal data.
- Code ported from the C64 Studio plugin (MIT) gets an attribution in
  `THIRD_PARTY_NOTICES.md`.
- UI strings go through i18n, with English and Polish TOML locales.
