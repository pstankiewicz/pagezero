# Gio: the Menu (Apps) key never reaches the application

Draft of an upstream feature request for gioui.org. Not filed.

Version: gioui.org v0.10.3.

## Symptom

A keyboard has a context menu key (Windows: `VK_APPS`, X11 and Wayland: the
keysym `Menu`). Pressing it produces no `key.Event` at all, on any desktop
OS, so an application cannot offer the keyboard way to the context menu that
users expect (Shift+F10 is the other, and works).

## Cause

`key.Name` has no constant for it (`gioui.org/io/key/key.go` lists the
arrows, Home, End, the F keys and so on). The per-OS translation of key codes
(`convertKeyCode` in `app/os_windows.go`, the keysym tables of
`app/os_x11.go` and `app/os_wayland.go`) has no case for `VK_APPS` or the
`Menu` keysym, so the event is dropped before it reaches `key.Event`. macOS
keyboards have no such key.

## Request

Add `key.NameContextMenu` and translate `VK_APPS` and the `Menu` keysym to it.

## What PageZero does until then

The editor's context menu opens on a right click, on Ctrl+click on macOS
(`Editor.CtrlClickMenu`: Gio reports it as a primary press with Ctrl held),
on Shift+F10 (VS Code keymap) and Ctrl+Shift+F10 (JetBrains keymap, where
Shift+F10 runs the program), and from Edit > Show Context Menu. The code that
handles the key is the command `edit.contextMenu`, so a binding of the new
key name is one line in `internal/ide/keymap.go` once Gio has it.
