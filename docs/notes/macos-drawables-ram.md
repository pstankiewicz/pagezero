# macOS RAM: Metal drawables and the bimodal peak

Measured on macOS (Apple Silicon, Retina), Gio v0.10.3, stripped binary,
`go run ./tools/bench -bin <binary>`. The budget is the lifetime peak physical
footprint (`ri_lifetime_max_phys_footprint`, see `internal/procstat`).

## Root cause

- Gio's Metal backend (`app/metal_darwin.go`) leaves `CAMetalLayer`
  `maximumDrawableCount` at its default of 3. Every `nextDrawable` returns an
  IOSurface of window size: 2048x1440 px at 1024x720 dp on a Retina screen,
  11.8 MB each.
- A drawable that was presented stays held by the window server until the next
  one replaces it. The first frame therefore needs 1 drawable, and any later
  frame needs a second one (a third when frames follow each other fast).
- The second frame always comes: about 290 ms after the first one the window
  system asks for a redraw (window ordering, key window, backing store). Gio
  has no way to skip it: a `FrameEvent` that is not answered with
  `Frame` is drawn as an empty frame.
- The first frame also carries a start-up transient of about 6 MB that is gone
  after about a second: IOAccelerator (graphics) 3.9 -> 1.3 MB and "owned
  physical footprint (unmapped)" 3 MB (Metal shader/pipeline set-up). When the
  second drawable arrives inside that window the peak is the sum, and the peak
  is a lifetime maximum.

Distribution with the original code, 1024x720 dp, drawables observed with
`footprint <pid>` (IOSurface line) and `vmmap --summary`:

| drawables | IOSurface | lifetime peak |
|-----------|-----------|---------------|
| 1         | 11 MB     | 49-51 MB      |
| 2         | 23 MB     | 60-63 MB      |
| 3         | 35 MB     | 72-75 MB      |

Bench runs before the change (stripped): 73.6, 72.1, 48.9, 49.2, 49.1, 49.2.

## Fix

1. `internal/ui/metallayer_darwin.go`: on the `app.AppKitViewEvent` set
   `maximumDrawableCount = 2` on the view's layer through our own cgo (no Gio
   patch, no fork, so nothing for `THIRD_PARTY_NOTICES.md`). This removes the
   72-75 MB mode. 2 is the minimum CAMetalLayer accepts.
2. Default window 900x630 dp (was 1024x720). A drawable is 9.1 MB instead of
   11.8 MB, so the 2-drawable mode drops by 5.4 MB.

Candidates that do not work: a single drawable is impossible (minimum is 2);
skipping the redraw on focus or on the second frame is impossible in Gio (see
above); a redraw is not requested by PageZero (`Invalidate` is not called, the
frame comes from the window system); `drawableSize` is already set to the same
size only when Gio asks for `Refresh`, which is once.

Cap alone, 1024x720 dp, 10 bench runs: 60.4, 49.6, 48.9, 49.6, 49.6, 49.7,
59.6, 49.2, 60.6, 60.3. Four of ten at the budget line, so the cap is not
enough.

## After (cap + 900x630 dp)

Two series of 10 bench runs, peak MB: 54.9, 46.6, 46.6, 46.6, 55.0, 46.9,
46.6, 55.2, 46.8, 46.6; and 46.1, 46.9, 46.9, 46.6, 46.3, 46.6, 55.9, 54.9,
46.7 (+ one 55.3 in the full run). The worst is 55.9 MB, 4 MB under budget.
Without the cap the 3-drawable mode would be about 64 MB at this size.

What a smaller window saves, per 1 MB of margin: each 100 dp of width at
630 dp height is 1.0 MB per drawable on a Retina screen. A window of 1024x720
dp costs 5.4 MB more in the 2-drawable mode. Users who enlarge the window
pay for it in the same proportion (a 4K full-screen window is 33 MB per
drawable); the budget is for the default window.

## Not checked

- A real window with real input after a focus change or resize: the tests
  drive Gio headless. The cap only changes how many drawables Core Animation
  may hand out; with 2, `nextDrawable` can block until the window server
  returns one (`allowsNextDrawableTimeout` is NO in Gio), which is the normal
  double-buffering behaviour.
- Windows and Linux are not affected (no CAMetalLayer).
- The external-display scale problem is separate, see
  `gio-macos-configure-scale.md`.
