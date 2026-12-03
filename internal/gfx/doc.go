// Package gfx is the UI-independent graphics core of PageZero: the VIC-II
// graphics models (charset, text screen, hires and multicolour bitmap,
// sprite sets with animations), drawing tools on them, unlimited undo, and
// the change sets the editors push to VICE memory.
//
// Every model keeps its state as the bytes the C64 sees (plus a small "meta"
// part for editor-only attributes). All edits become byte pokes, so one
// mechanism gives constraint checking, byte-exact files, diff-based undo and
// live-edit patches.
//
// # Colour values ("pens")
//
// Canvas values are colours (0-15) for the bitmaps, because the C64 colour
// limits per cell are what the editor must enforce. For charset and sprites
// the colours are global attributes, so values are pixel indexes: 0/1 for
// hires, 0-3 for multicolour (see each type). For text screens a value is
// the screen byte | colour<<8.
//
// The behaviour of the pixel helpers, transforms, screen codes, flood fill,
// line and rectangle points and sprite byte handling is ported from the
// c64_asm plugin of C64 Studio for Untitled 3000 (web/gfx_logic.js,
// sprite.py and their tests), which is licensed under the MIT License:
//
//	Copyright (c) 2026 Marcin Staniszczak and contributors
//
// See THIRD_PARTY_NOTICES.md.
package gfx
