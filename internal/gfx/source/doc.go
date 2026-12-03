// Package source finds graphics data in source code and writes it back in
// place: assembler byte directives, C array initializers, BASIC DATA lines
// and references to binary files.
//
// The caret (or a selection) in an editor buffer selects a data block. Find
// returns its segments (the run of byte lines between labels, or one C
// array): the byte values, the source ranges and the layout the author used
// (directive spelling, number style, values per line, indentation, trailing
// comments, line endings). Segment.Rewrite takes new bytes, of the same or
// another length, and returns minimal text edits (offset, old length, new
// text) that keep the directive, the number format, the values per line, the
// comments and the line endings. The edits are meant for one buffer
// transaction, so they are one undo step. Binary references (ACME !binary,
// 64tass .binary, KickAssembler .import binary, ca65 .incbin, DASM incbin)
// are resolved inside the project and read or written with skip and size
// honoured.
//
// Everything that reads text is a hand-written scanner that is linear in the
// input and bounded (see the Max constants); there are no regular
// expressions, so hostile input cannot make a scan slow.
//
// The behaviour is ported from the C64 Studio plugin for Untitled 3000
// (c64_asm/gfx.py and c64_asm/gfxpanes.py), which is licensed under the MIT
// License:
//
//	Copyright (c) 2026 Marcin Staniszczak and contributors
//
//	Permission is hereby granted, free of charge, to any person obtaining a
//	copy of this software and associated documentation files (the
//	"Software"), to deal in the Software without restriction, including
//	without limitation the rights to use, copy, modify, merge, publish,
//	distribute, sublicense, and/or sell copies of the Software, and to
//	permit persons to whom the Software is furnished to do so, subject to
//	the following conditions: The above copyright notice and this permission
//	notice shall be included in all copies or substantial portions of the
//	Software. THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND.
//
// See THIRD_PARTY_NOTICES.md for the full license text. The Go code is new:
// line models instead of regular expressions, per-token edits, BASIC DATA,
// binary references and the other dialects are written for PageZero.
package source
