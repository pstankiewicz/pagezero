# Gio, patched for PageZero

This directory is a copy of the Gio module `gioui.org` at **v0.10.3** (the
version in `go.mod`), used through a `replace` directive in the root `go.mod`.
License: Unlicense OR MIT, see `LICENSE`. Everything is unchanged except the
two files named below.

## What changed

`app/os_wayland.go`, in `wlSeat`: the offers of drag and drop transfers are no
longer destroyed in `flushOffers`. `gio_onDataDeviceEnter` records the offer it
gets (`wlSeat.dnd`) and `flushOffers` skips recorded offers; the oldest one is
let go when more than `maxDNDOffers` (8) exist, and all of them at `destroy`.
The full diff is `pagezero-wayland-dnd.patch` (paths relative to the module
root, apply with `patch -p1`).

`app/os_macos.go`: `Configure` and `Perform(ActionCenter)` convert the stored
pixel size to points with the scale of the window's own screen
(`backingScale`, the view's window) instead of `NSScreen.mainScreen`. The diff
is `pagezero-macos-scale.patch`.

## Why

PageZero takes dropped files with its own `wl_data_device` on a second event
queue (`internal/ui/nativedrop_wayland.go`), because Gio has no file drop.
A compositor based on wlroots (Sway, Hyprland, labwc, ...) destroys the drag
source when a client destroys a version 3 drag offer that was not finished
(`data_offer_destroy` in `types/data_device/wlr_data_offer.c`). Gio destroyed
every offer that is not the clipboard at `enter` and again after the drop, so
each drag over a Gio window was cancelled, with or without PageZero's code. The
clipboard offer is untouched.

The macOS change: `NSScreen.mainScreen` is the screen of the key window. When
another display with another scale is the main one (the terminal that started
PageZero sits there), every `w.Option` after the window exists (a new window
title) resized the window to twice its width on a Retina screen, with
drawables of 3600x1782 px (2 x 24.9 MB instead of 2 x 9 MB). See
`docs/notes/gio-macos-configure-scale.md`.

## Re-applying on a Gio upgrade

1. Copy the new module over this directory (for example
   `cp -R $(go list -m -f '{{.Dir}}' gioui.org@vX.Y.Z)/. third_party/gioui.org/`
   after `chmod -R u+w`), keeping `PAGEZERO.md` and the patches.
2. From this directory run `patch -p1 < pagezero-wayland-dnd.patch` and
   `patch -p1 < pagezero-macos-scale.patch`. If one does not apply, redo the
   change by hand as described above and regenerate the patch with `diff -ru`
   against the pristine module.
3. Change the version in the root `go.mod` and in this file, run
   `go mod tidy` and the Wayland drop test (see `docs/notes/gio-drag-drop.md`).
4. If a Gio release keeps drag offers itself (finishes them or leaves them to
   the application) and converts sizes with the window's own scale, drop
   this directory and the `replace` line.
