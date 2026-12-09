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
- The second frame came at most starts, about 250-300 ms after the first one.
  Its cause (found in 1.1, see "The second frame" below) is
  `windowDidChangeScreen:`, which Gio answered with a full redraw. The 1.0
  analysis took it for an unavoidable redraw by the window system.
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
a `FrameEvent` that is not answered with `Frame` is drawn as an empty frame,
so a frame cannot be skipped from PageZero; a redraw is not requested by
PageZero (`Invalidate` is not called); `drawableSize` is already set to the
same size only when Gio asks for `Refresh`, which is once. The fix for the
second frame is in Gio itself, see below.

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

## The second frame (1.1, 2026-12-08)

1.1 added the native NSMenu bar and measured 62-72 MB: the two-drawable mode
had become the usual one (11 of 12 idle runs at 62-63 MB in one sample).

Where the memory goes, 1.1, idle, two drawables (`footprint`, `vmmap`):
IOSurface 18 MB (2 x 9.06 MB `CAMetalLayer Display Drawable`, 1800x1260 px),
Malloc Small 13-14 MB (default zone: about 60-70 thousand allocations, 8.4-9.2
MB allocated, 36 % fragmentation), Untagged 10-11 MB (Go heap and runtime;
the Go heap in use is only 4.5 MB of 11.7 MB taken), CoreAnimation 3 MB,
dirty framework data (`__DATA`, `__DATA_DIRTY`, `__AUTH`) 4.2 MB, graphics
unmapped 1.8 MB, IOAccelerator 1.3 MB (3.9 MB during start-up), the rest
(page table, malloc metadata, CoreUI images, stacks) about 2.6 MB.

The footprint during a launch, sampled every 5 ms in the process: about 30 MB
when the first frame is handed over, 44 MB 5 ms later (the first drawable and
Metal's set-up), 53.5 MB 60 ms later (mostly the native menu bar, installed
right after the first frame) and 62-63 MB at a second frame (the second
drawable). `-bench-startup` runs exit at about 30 MB; the budget number comes
from the idle run.

The native menu bar costs about 4.2 MB (53.5 against 49.3 MB with one
drawable): about 23 thousand more malloc allocations (2.3 MB) and framework
state. The bar has 285 rows. Leaving out the Services menu or the Help menu
(and so its search field) saved nothing measurable; the cost is AppKit's menu
bar itself, not single items.

Why the second frame came: no `Invalidate`, no animation and no input came
before it. A stack trace of the second `displayLayer:` led to Gio's own
`setNeedsDisplay`, called from `gio_onChangeScreen`, the handler of
`windowDidChangeScreen:`. macOS sends that notification shortly after the
first frame although the window stays on the same screen at the same scale
(2 and 2). Installing the menu bar makes it likely: 6 of 8 launches with the
native menu bar, 1 of 8 without it. Every second frame in those runs followed
the notification.

Fix: the vendored Gio (`third_party/gioui.org`,
`pagezero-macos-screenchange.patch`) still moves the display link to the new
display, but redraws only when the window's backing scale differs from the
scale of the last frame (0 before the first frame, which keeps the redraw
there). A move to a screen with another scale still redraws.

After the fix, 26 idle launches with tracing: 25 had a single frame and
peaked at 53.0-54.3 MB (median about 53.4); the notification still came and
was skipped. One launch had a second frame from a focus change (the window
lost the keyboard during the run) and peaked at 61.7 MB; that redraw is
needed (the window looks different without focus) and stays. Interleaved
stripped builds, 10 idle launches each on a loaded machine, peak MB: before
53.4 53.5 53.6 53.6 53.7 53.9 54.2 63.5 63.5 63.9; after 52.9 53.0 53.3 53.3
53.3 53.4 53.4 62.9 63.2 63.3 (the remaining high runs are not explained by
this measurement; the traced runs point at focus changes). The usual peak is
about 9 MB lower; the worst case (a focus change during the run) is the same
as before.

## Full screen (1.2, 2026-12-08)

The cap of two drawables made every full screen transition stall. Gio drew a
frame at the old size in `windowWillEnterFullScreen:` (and
`windowWillExitFullScreen:`), presented inside the open Core Animation
transaction; AppKit resized the view in the same run loop turn and the frame
at the new size waited in `nextDrawable` for 1.0 s on the main thread, with
the stretched snapshot of the old size on screen. Instrumented runs: 1.0 s in
each of 4 transitions with the cap; none (0.4 ms) without the cap or with the
fix. The fix (vendored Gio, `pagezero-macos-fullscreen.patch`) only marks the
view for display there, so one frame is drawn, at the new size. The cap stays.

## Not checked

- A real window with real input after a focus change or resize: the tests
  drive Gio headless. The cap only changes how many drawables Core Animation
  may hand out; with 2, `nextDrawable` can block until the window server
  returns one (`allowsNextDrawableTimeout` is NO in Gio), which is the normal
  double-buffering behaviour.
- The screen-change fix with real displays: moving the window between
  screens of the same and of different scale, a DisplayLink display, and
  plugging a display in and out. Without the redraw the window keeps its last
  frame; a stale picture would show there first.
- Windows and Linux are not affected (no CAMetalLayer).
- The external-display scale problem is separate, see
  `gio-macos-configure-scale.md`.
