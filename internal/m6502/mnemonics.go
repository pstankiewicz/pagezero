// Package m6502 describes the MOS 6502/6510 CPU: mnemonics, the full opcode
// matrix with addressing modes, sizes, cycle counts and flags, and a
// disassembler.
//
// The opcode table and the disassembler follow c64_asm/opcodes.py and
// c64_asm/disasm.py of the C64 Studio plugin for Untitled 3000 (MIT License,
// Copyright (c) 2026 Marcin Staniszczak and contributors), extended to all
// 256 opcodes; see THIRD_PARTY_NOTICES.md for the license text. Some tests
// in this package are ported from the plugin's tests.
package m6502

// legal lists the 56 documented mnemonics.
var legal = []string{
	"adc", "and", "asl", "bcc", "bcs", "beq", "bit", "bmi", "bne", "bpl",
	"brk", "bvc", "bvs", "clc", "cld", "cli", "clv", "cmp", "cpx", "cpy",
	"dec", "dex", "dey", "eor", "inc", "inx", "iny", "jmp", "jsr", "lda",
	"ldx", "ldy", "lsr", "nop", "ora", "pha", "php", "pla", "plp", "rol",
	"ror", "rti", "rts", "sbc", "sec", "sed", "sei", "sta", "stx", "sty",
	"tax", "tay", "tsx", "txa", "txs", "tya",
}

// illegal lists the undocumented mnemonics under the names used by ACME,
// 64tass, KickAssembler and ca65 (several opcodes have more than one name).
var illegal = []string{
	"slo", "rla", "sre", "rra", "sax", "lax", "dcp", "isc", "isb", "ins",
	"anc", "anc2", "alr", "asr", "arr", "xaa", "ane", "axs", "sbx", "las",
	"lae", "tas", "shs", "shy", "sya", "sha", "ahx", "axa", "shx", "sxa",
	"jam", "kil", "hlt", "lxa", "dcm", "lse", "dop", "top", "skb", "skw",
	"sbc2", "usbc",
}

var mnemonics = func() map[string]bool {
	m := make(map[string]bool, len(legal)+len(illegal))
	for _, s := range legal {
		m[s] = true
	}
	for _, s := range illegal {
		m[s] = true
	}
	return m
}()

// IsMnemonic reports whether the lower-case word is a 6502 mnemonic,
// documented or not.
func IsMnemonic(lower string) bool { return mnemonics[lower] }

// IsLegal reports whether the lower-case word is a documented mnemonic.
func IsLegal(lower string) bool {
	for _, s := range legal {
		if s == lower {
			return true
		}
	}
	return false
}

// IsMnemonicFold reports whether w, in any ASCII case, is a mnemonic.
// It does not allocate.
func IsMnemonicFold(w []byte) bool {
	var buf [4]byte
	if len(w) < 3 || len(w) > len(buf) {
		return false
	}
	for i, c := range w {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		buf[i] = c
	}
	return mnemonics[string(buf[:len(w)])]
}
