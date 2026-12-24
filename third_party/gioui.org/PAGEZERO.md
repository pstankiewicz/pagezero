# Gio, patched for PageZero

This directory is a copy of the Gio module `gioui.org` at **v0.10.3** (the
version in `go.mod`), used through a `replace` directive in the root `go.mod`.
License: Unlicense OR MIT, see `LICENSE`. Everything is unchanged except the
files named below.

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

`app/os_macos.go` and the new `app/keyrepeat.go` (with `app/keyrepeat_test.go`):
in `gio_onKeys`, an auto-repeated key down (`isARepeat`) types its characters
(`[event characters]`) directly with `EditorInsert`, the path `insertText:`
takes, instead of going through `interpretKeyEvents`. Only when
`repeatTypesDirectly` agrees: no marked text, no Command or Ctrl, and only
printable characters (not the control characters and private use area
characters macOS gives arrows, Delete, Return, Tab and the function keys). The
first press of every key (Option letters, dead keys, CJK composition), every
repeat while text is marked and every key that does not type text go through
the input method as before.
The diff is `pagezero-macos-keyrepeat.patch` (apply after
`pagezero-macos-scale.patch`).

`app/os_macos.go`, in `gio_onChangeScreen` (`windowDidChangeScreen:`): the
display link still moves to the new display, but the view is marked for
display only when the window's backing scale differs from the scale of the
last frame (`w.scale`, 0 before the first frame). The diff is
`pagezero-macos-screenchange.patch` (apply after
`pagezero-macos-keyrepeat.patch`).

`app/os_macos.m` (with the new `app/fullscreen_test.go`): the window
delegate's `windowWillEnterFullScreen:` and `windowWillExitFullScreen:` mark
the view for display (`setNeedsDisplay:YES`) instead of drawing a frame
synchronously (`gio_onDraw`). The diff is `pagezero-macos-fullscreen.patch`.

`widget/editor.go`: `Editor.SemanticLabel`, a string written as the
accessible name (`semantic.LabelOp`) next to the editor's own
`semantic.Editor` class. The text fields of the find bar and the dialogs use
it (accessibility, audit X19). The diff is `pagezero-editor-label.patch`.

`io/input/key.go`, `io/input/pointer.go` and `io/input/router.go` (with the
new `io/input/release_test.go`): the router clears the arrays it reuses from
frame to frame before truncating them (`keyQueue.Reset`,
`pointerQueue.reset`, the new `Router.clearStale` called from `Frame`). The
diff is `pagezero-router-stale-tags.patch`.

`io/input/router.go`: `Source.FocusTag`, the tag that holds the keyboard
focus (nil when the source is disabled). PageZero uses it to give the keyboard
back to the same widget after a question closes. The diff is
`pagezero-router-focus-tag.patch` (apply after
`pagezero-router-stale-tags.patch`).

`text/lru.go` and `text/shaper.go` (test in `text/lru_test.go`): the glyph
path cache is also bounded by estimated bytes (`pathCacheBytes`, 3 MiB, at
`pathGlyphBytes` per cached glyph), not only by 1000 entries; it held 5.5 MB
after a project session. `lru.PutSized` keeps the byte count, and replacing a
key no longer leaves the old node linked. The diff is
`pagezero-glyph-cache-bytes.patch`.

`app/os_macos.go` and the new `app/keylog.go` (with `app/keylog_test.go`): in
`gio_onKeys`, a key down with Command that `interpretKeyEvents` did not hand
to `doCommandBySelector` (which clears `cmdKeys`) used to be dropped, because
the loop returned for every Command key. It is delivered now. With
`PAGEZERO_KEYLOG=1` each key down, key up and `doCommandBySelector` call is
written to stderr (modifiers, path and the characters only when Ctrl, Cmd or Alt is held or the key is not printable; plain typing logs `<char>`), at most 400 lines. The diff
is `pagezero-macos-cmdkeys.patch` (apply after `pagezero-macos-keyrepeat.patch`).

`app/os_macos.go` and the new `app/shortcutkeys.go` (with
`app/shortcutkeys_test.go` and `app/shortcutkeys_macos_test.go`): `keyDown` and `keyUp` name a key by
`charactersIgnoringModifiers`, which keeps Shift, so Cmd+Alt+Shift+] arrived
as `}` and no shortcut with Shift on a punctuation key matched. In
`gio_onKeys`, while Command or Ctrl is held, `shortcutKeyChars` names the
punctuation keys by the event's `keyCode` (`kVK_ANSI_*`) as the unshifted US
character (`= - ] [ ' ; \ , / .` and the grave accent); a printable ASCII character other than
the key's two US characters (another layout's own key) is kept. A key up
takes the same name when its key down did. Text input is not changed. The
diff is `pagezero-macos-shortcutkeys.patch` (apply after
`pagezero-macos-cmdkeys.patch`).

`app/internal/xkb/xkb_unix.go` and the new `app/internal/xkb/shortcut.go` (with
`shortcut_test.go`): `DispatchKey` named a key by `xkb_state_key_get_one_sym`,
which returns the level the held Shift selects, so Ctrl+Shift+] arrived as
`}` and Alt+Shift+1 as `!`; no shortcut with Shift on a digit or punctuation
key matched on Linux. While Ctrl, Alt or Super is held, `shortcutSym` names
such a key by the symbol of the key's level 1 (the unshifted one,
`xkb_keymap_key_get_syms_by_level`) in the active layout. A level 1 symbol
that is not printable ASCII punctuation or a digit (dead key, letter,
non-Latin) leaves the name as it is, and a digit stays a digit on a layout
with digits on the Shift level (AZERTY). Only a key on the Shift level
(`xkb_state_key_get_level` is 1) is renamed; an AltGr symbol (level 2 and up,
such as `\` on AltGr+8 of AZERTY, on the Nordic layouts, or `]` on AltGr+9 of
German) keeps its name, so Ctrl+AltGr chords still work. Typed text and the compose path are
not changed. The cgo part builds and the tests pass in the Linux arm64 release image;
the mapping is pure Go and tested. The diff is `pagezero-linux-shortcutkeys.patch`
(apply after `pagezero-macos-shortcutkeys.patch`).

The new `app/placement.go`, `app/placement_macos.go`,
`app/placement_windows.go`, `app/placement_x11.go` and
`app/internal/windows/monitors.go` (test in `app/placement_test.go`), with
small hooks in `app/os.go`, `app/os_macos.go`, `app/os_windows.go` and
`app/os_x11.go`: the window's position can be read and set. `Placement` is
the outer frame of the window and the work area of its screen
(`Window.Placement`, run on the window's thread); `WorkAreas` lists the work
areas of the screens before the window exists; the `Position` option (kept
in the unexported `Config.position`) puts the frame's top-left corner there
when the window is created. The coordinates are each platform's own, y down:
points from the top-left of the first screen on macOS (`NSWindow frame`,
`NSScreen visibleFrame`, flipped; `setFrameTopLeftPoint:` before `Configure`,
so a zoomed or full screen window opens on that screen, and again after it
for a windowed one), physical pixels on Windows (`GetWindowRect`,
`MonitorFromRect`/`GetMonitorInfo`, `EnumDisplayMonitors` on a per-monitor
DPI aware thread; `SetWindowPos` of the hidden window before `Configure`,
with the size in the pixels of the monitor there, so a maximised window goes
back to it) and root window pixels on X11 (`XTranslateCoordinates` plus
`_NET_FRAME_EXTENTS`; the work area is `_NET_WORKAREA` or the root window,
since Xinerama and XRandR are not linked; `XCreateWindow` at the position
with `USPosition|PPosition` size hints, kept by the later `Configure`
hints). `x11Init` holds the `XInitThreads` call both paths need. Wayland,
mobile and browsers have no placement: `WorkAreas` is nil (on Linux also
when `WAYLAND_DISPLAY` is set, as the Wayland driver comes first) and
`Position` is ignored. The diff is `pagezero-window-position.patch`.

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

The key repeat change: with press-and-hold on (`ApplePressAndHoldEnabled`,
the macOS default), the input method swallows the auto-repeats of a held
letter inside `interpretKeyEvents`; no `insertText:` follows. A log of a real
held `j` and `k` showed 130 repeated key downs reaching the view and none
typing text, with the Vim mode on and off, so holding `j` in Vim's normal mode
moved the cursor once. Zed types held keys the same way. Every held letter
now repeats, as with press-and-hold off; the accent popup (a held "l" offering
"ł") is not shown. The owner chose predictable repeats over the popup: accented
letters come from the Option keys of the layout.

The screen change: macOS sends `windowDidChangeScreen:` shortly after the
first frame of most launches (in 6 of 8 runs with PageZero's native menu bar
installed, in 1 of 8 without it), with the window still on the same screen.
Gio answered with a full redraw, and that second frame needs a second Metal
drawable while the window server still holds the first: 9 MB more at the
default window size, in the lifetime peak that the RAM budget measures. A
frame at the same scale draws the same pixels, so the redraw is skipped; a
move to a screen with another scale still redraws. See
`docs/notes/macos-drawables-ram.md`.

The full screen change: a full screen transition started with a frame at the
old size, drawn and presented inside the Core Animation transaction that was
still open; AppKit then resized the view in the same turn of the run loop and
the frame at the new size needed a third drawable. With PageZero's limit of
two drawables (`internal/ui/metallayer_darwin.go`), `nextDrawable` blocked the
main thread for 1.0 s on entering and on leaving full screen, and the
stretched snapshot of the old size stayed until then (instrumented runs:
1.0 s in every transition, 1.55 s from `windowWillEnterFullScreen:` to
`windowDidEnterFullScreen:`; 0.4 ms and 0.57 s without the synchronous frame,
the same as with three drawables). The old-size frame was the same picture
again (the window mode is not full screen yet when the notification comes),
so asking for a redraw gives one frame, at the new size.

The router change: `q.key.filter` and the key focus order
(`keyQueue.dirOrder`, `order`), the hit tree, the areas, the state changes
and the scratch filters were cut back with `s = s[:0]` and refilled each
frame. Entries past the new length kept their `event.Tag`, the widget
itself. A frame with fewer filters than the one before left the widgets of
the longer frame there: a file closed with the Vim mode on (its editor
registers more key filters) stayed in memory, document, undo history and
all, until a later frame happened to reuse the slot. The editor soak
(`TestSoakEditorBigFileSplitVimFind`) saw that as a 4 MB step in about one
run of 21. Found with a heap dump (`debug.WriteHeapDump`): the only path to
the closed editor went from the window's `input.Router` through the backing
array of `key.filter`, and after clearing that, through `dirOrder`.

The window position change: the owner wants the IDE window back where it
was closed (2026-12-24), and Gio 0.10.3 has no API for a window's position
or the screens. Wayland cannot have it: only the compositor places
toplevels, so there PageZero keeps the size and the mode only.

## Re-applying on a Gio upgrade

1. Copy the new module over this directory (for example
   `cp -R $(go list -m -f '{{.Dir}}' gioui.org@vX.Y.Z)/. third_party/gioui.org/`
   after `chmod -R u+w`), keeping `PAGEZERO.md` and the patches.
2. From this directory run `patch -p1 < pagezero-wayland-dnd.patch`,
   `patch -p1 < pagezero-macos-scale.patch`,
   `patch -p1 < pagezero-macos-keyrepeat.patch`,
   `patch -p1 < pagezero-macos-screenchange.patch`,
   `patch -p1 < pagezero-macos-fullscreen.patch`,
   `patch -p1 < pagezero-editor-label.patch`,
   `patch -p1 < pagezero-macos-cmdkeys.patch`,
   `patch -p1 < pagezero-macos-shortcutkeys.patch`,
   `patch -p1 < pagezero-linux-shortcutkeys.patch`,
   `patch -p1 < pagezero-router-stale-tags.patch`,
   `patch -p1 < pagezero-router-focus-tag.patch` and
   `patch -p1 < pagezero-window-position.patch`. If one does not apply,
   redo the change by hand as described above and regenerate the patch with
   `diff -ru` against the pristine module.
3. Change the version in the root `go.mod` and in this file, run
   `go mod tidy` and the Wayland drop test (see `docs/notes/gio-drag-drop.md`).
4. If a Gio release keeps drag offers itself (finishes them or leaves them to
   the application) and converts sizes with the window's own scale, drop
   this directory and the `replace` line.
