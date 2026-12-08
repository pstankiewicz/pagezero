# tools/smoke

Smoke test of the real PageZero window (proposal X3 of `docs/audit-1.0.md`).

```
go run ./tools/smoke -out /tmp/smoke                      # arm64 on Apple silicon
go run ./tools/smoke -out /tmp/smoke -vice-data <VICE data folder>   # also runs VICE
go run ./tools/smoke -arch amd64 -out /tmp/smoke          # under emulation, slow
```

Run it from the repository root. Docker must run. It builds on the image of
`tools/release` (`pagezero-release-<arch>`), adds a window manager, xdotool,
ImageMagick, Weston and VICE (`Dockerfile`), builds PageZero inside, and runs
`check`:

- Xvfb and openbox; PageZero with an isolated `HOME` on a synthetic project
  made from a template; keys through xdotool (XTEST);
- start, open a file, build (Ctrl+Shift+B, built-in assembler), run in VICE
  (Ctrl+F5, `-sounddev dummy` through a wrapper) and stop (Shift+F5);
- XDND drops of a `.asm`, a `.sid` and a folder with `xdnd` (a tiny drag source);
- close with unsaved changes: the window manager's close (WM_DELETE_WINDOW)
  shows the question, Escape keeps the window, Don't Save exits with code 0
  and `session.json` is written;
- Wayland under `weston --backend=headless`: start and SIGTERM only (the
  headless compositor has no input and no close button).

State is read from `pagezero -smoke-report FILE`, a hidden flag that writes
the tabs, project, music entries, the open question and the status as JSON
whenever they change. Screenshots of the app window only go to `-out`.

VICE in Debian ships no ROMs. `-vice-data` names your own VICE data folder
(with `C64/` and `DRIVES/`; it must be a path Docker may mount); the ROMs are
copied into the container for the run and never into the repository. Without
it the VICE checks are skipped.

Windows: `windows.md` and `windows.ps1` (not run yet).
