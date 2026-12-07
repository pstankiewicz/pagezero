// Package tools holds the logic of the built-in programmer's tools: the
// table generator, the colour gradient designer, the text to PETSCII and
// screen code converter, the programmer's calculator, the hex document, the
// .prg disassembly export and the 6502 performance lint. It has no window
// code: package ui draws the dialogs and the tabs and only calls this
// package, so everything here is tested without a display.
//
// All scanners are hand written and linear; no regular expressions are used.
// Every input has a cap (see the Max constants), so a hostile file or a
// mistyped size costs a bounded amount of time and memory.
package tools
