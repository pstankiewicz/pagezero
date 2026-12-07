# Gio 0.10: no way to receive files dropped on a window

Status: checked against `gioui.org v0.10.3` (the version PageZero uses). This
note is written so it can be filed upstream (https://todo.sr.ht/~eliasnaur/gio)
with little change. The code references are to that version.

## What PageZero wants

A user drags a `.sid`, `.mus`, `.prg`, source or image file from the file
manager onto the window. The application gets the paths (or the bytes) and
opens them. Every desktop IDE does this, and for the SID player it is the most
natural way to play a tune.

## What Gio 0.10 has

- `io/transfer` is the only drag and drop API. Its protocol is between widgets
  of one window: a source widget answers `transfer.RequestEvent` with
  `transfer.OfferCmd`, a target widget filters with `transfer.TargetFilter` and
  gets a `transfer.DataEvent`. `InitiateEvent` and `CancelEvent` are sent "when
  a pointer-guided drag and drop transfer" starts inside the window.
- `transfer.DataEvent` has a MIME `Type` and `Open func() io.ReadCloser`. Every
  place in `app/` that creates a `DataEvent` does it as the answer of
  `ReadClipboard`: `os_macos.go` (`ReadClipboard`), `os_windows.go`
  (`processDataEvent`, from the clipboard), `os_x11.go` (selection reply),
  `os_wayland.go` (`clipReads`), `os_android.go`, `os_ios.go`, `os_js.go`. So a
  `DataEvent` carries text of the clipboard (`text/plain`), never a drop from
  outside.

## What is missing, by platform

Nothing of the operating system's drop protocol is handled:

- Wayland: the `wl_data_device` listener is installed, but `gio_onDataDeviceEnter`
  only stores the serial and drops the offers, and `gio_onDataDeviceMotion`,
  `gio_onDataDeviceLeave` and `gio_onDataDeviceDrop` are empty functions
  (`app/os_wayland.go`). The offer of a drop (`text/uri-list`) is never
  accepted (`wl_data_offer_accept`, `wl_data_offer_set_actions`) or read.
- X11: no XDND (`XdndAware` property, `XdndEnter`, `XdndPosition`, `XdndDrop`,
  `XdndStatus`, `XdndFinished`) in `app/os_x11.go`.
- Windows: no `DragAcceptFiles` or `WM_DROPFILES`, and no OLE `IDropTarget`
  (`RegisterDragDrop`) in `app/os_windows.go`.
- macOS: the view is not registered for dragged types
  (`registerForDraggedTypes:`) and does not implement `NSDraggingDestination`
  (`draggingEntered:`, `performDragOperation:`) in `app/os_macos.m`.
- Android, iOS, js: not handled either (not needed by PageZero).

There is also no event for it: `app.FileDropEvent` or a `transfer.DataEvent`
with `Type == "text/uri-list"` (or a list of paths) and a position in the
window. Without the position a widget cannot tell which of its targets was hit.

## Proposal

1. A window option or event source for the platform's file drop: the platform
   code registers the window as a drop target and, on a drop, sends a
   `transfer.DataEvent` of type `text/uri-list` to the target at the drop
   position (the same hit test as the pointer events), so that
   `transfer.TargetFilter{Target: tag, Type: "text/uri-list"}` works as for any
   other transfer. `Open` returns the list, one URI per line (RFC 2483), with
   `file://` URIs; on Windows and macOS the platform code converts the paths.
2. `InitiateEvent` and `CancelEvent` to potential targets while a foreign drag
   is over the window, so a widget can show a drop highlight.
3. Per platform: Wayland (accept the offer, `wl_data_offer_receive` of
   `text/uri-list` on the drop), X11 (XDND version 5), Windows
   (`WM_DROPFILES` is enough; OLE gives the position and a highlight),
   macOS (`NSDraggingDestination` with `NSPasteboardTypeFileURL`).

Security note for the receiver: the paths come from another program, so an
application must treat them as untrusted input (cap the number and the length,
accept only local files).

## What PageZero does instead

A tune and any other file can still be opened with File > Open, the recent
list, the explorer, the command palette (quick open) and the HVSC browser. Drag and drop of files onto the window is listed under
"Not done" in `docs/sid.md` and is to be built when Gio has it. PageZero now receives drops itself, from the native window handle that
`app.ViewEvent` gives (`internal/ui/nativedrop*.go`):

- macOS: the methods of `NSDraggingDestination` are added to Gio's view class
  at run time and the view registers for `NSPasteboardTypeFileURL`.
- Windows: `DragAcceptFiles` and a window procedure that answers
  `WM_DROPFILES` and forwards the rest to Gio's.
- X11: XDND version 5 on a second connection. The Gio window gets `XdndAware`
  and an `XdndProxy` naming a window of that connection, because messages sent
  to the Gio window would go to Gio's connection.
- Wayland: not done. Gio's `WaylandViewEvent` gives the display and the
  surface, but the seat and the data-device manager are private to Gio. A drop
  target needs its own registry, a seat, a `wl_data_device` and an event queue
  dispatched on a thread of its own next to Gio's dispatch on the same
  `wl_display`, and it can only be tried with a compositor and a real drag
  source. A build with `-tags nowayland` uses X11 (XWayland) and has the drop.

All of them hand the paths to one queue that the UI drains each frame, so the
caps and the `.sid` rules are those of `dropPaths`.
