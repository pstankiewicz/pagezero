# Gio (macOS): Configure resizes the window with the wrong scale

Draft of an upstream bug report for gioui.org. Not filed.

Version: gioui.org v0.10.3, macOS (Apple Silicon), Metal renderer.

## Symptom

A window created with `app.Size(unit.Dp(1024), unit.Dp(720))` on a machine
with a Retina display (scale 2) and external displays (scale 1) can open at
2048x720 points instead of 1024x720. The CAMetalLayer drawables are then
4096 px wide (3 x 28 MB instead of 3 x 11 MB). A later `w.Option(app.Title(...))`
is enough to trigger it.

## Steps

1. Connect a Retina display and an external display with scale 1.
2. Start the app from a terminal that sits on the external display, so that
   the external display is `NSScreen.mainScreen` while the window is not yet key.
3. Create the window with `w.Option(app.Size(unit.Dp(1024), unit.Dp(720)))`,
   draw a frame, then call `w.Option(app.Title("x"))`.
4. Inspect the window (for example `CGWindowListCopyWindowInfo`) and its
   drawables (`vmmap -v <pid>`).

## Cause

`(*window).Configure` in `app/os_macos.go` does, for `Windowed` mode:

    w.config.Size = cnf.Size                      // stored in pixels
    cnf.Size = cnf.Size.Div(int(screenScale))     // points for setSize

where `screenScale` is `[NSScreen.mainScreen backingScaleFactor]`
(`getScreenBackingScale`). `NSScreen.mainScreen` is the screen of the key
window, not the screen of this window. The pixel size is produced with one
scale (for example 2, when the first call ran with the Retina display as
main) and divided with another (1, when the next call ran while the external
display was main). The result is a window of 2048 points on a 1470 point
wide screen. The reverse case gives a window half the size.

`Perform(ActionCenter)` has the same pattern.

## Proposed fix

Use the scale of the window's own screen (`[window.screen backingScaleFactor]`,
or `getViewBackingScale(w.view)` that `Configure` already has through `w.view`)
instead of `NSScreen.mainScreen`. Better still, do not convert at all for
options that did not change: keep the size in points and convert only when
`app.Size` is given.

## Workaround in PageZero

Set title and size in one `Option` call before the window exists, and send
later title changes only while the window is focused (the key window's screen
is the main screen), see `internal/ui/titlesync.go`.
