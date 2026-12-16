# Plan: roadmap after 1.4 (twenty features)

Source: `docs/roadmap-1-5.md` (order and description of every item).
Rules: `docs/ux-principles.md`, `CLAUDE.md`.

## How the work runs

- Integration branch: `f27-int`, cut from main at b5b56816.
- Waves of at most three Sonnet agents, one feature each, own worktree,
  branch `f27-<feature>` cut from `f27-int`.
- Each agent: tests, i18n EN+PL, manual, CHANGELOG (Unreleased), check
  against `docs/ux-principles.md`, `go run ./tools/verify -bench=false` green.
- After a wave: review diffs, merge `--no-ff` into `f27-int`, full
  `go run ./tools/verify` with the bench, next wave.

## Waves

1. CLI build/test/run (`f27-cli`), inline debug values (`f27-inline`),
   user snippets (`f27-snippets`).
2. Bookmarks, sticky scroll + breadcrumbs, 6502 scratchpad.
3. Packers + comparison, animated capture, local history.
4. Keyboard macros, MCP server, game routine library.
5. Visual Git asset diff, zero page allocator, language server.
6. Debug adapter, flow view, IRQ loaders / trackmo.
7. More real hardware, cycle-by-cycle VIC view.
