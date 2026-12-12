package xmega65

import (
	"errors"
	"fmt"
	"strings"
)

// The replies of Xemu's uartmon are parsed here by hand: short lines of
// fixed shape, checked field by field. Everything Xemu sends is untrusted
// and bounded (see monitor.go for the line and reply caps).

// Regs are the 45GS02 registers as the "r" command and a breakpoint hit
// print them.
type Regs struct {
	PC         uint16
	A, X, Y, Z uint8
	B          uint8  // base page (high byte of the zero page address)
	SP         uint16 // stack pointer: SPH in the high byte, SPL in the low
	MapHi      uint16 // MAPH as printed (mask and offset of $8000-$FFFF)
	MapLo      uint16 // MAPL as printed (mask and offset of $0000-$7FFF)
	LastOp     uint8  // the opcode of the last instruction run
	P          uint8  // status flags (bit 5 is E, the 8-bit stack flag)
}

// regHeader starts the header line of a register dump.
const regHeader = "PC   A  X  Y  Z  B  SP   MAPH MAPL"

// errBadRegs is returned for a register line that is not Xemu's.
var errBadRegs = errors.New("xmega65: malformed register line")

// parseHex reads a field of exactly n hex digits.
func parseHex(s string, n int) (uint32, bool) {
	if len(s) != n || n == 0 || n > 8 {
		return 0, false
	}
	var v uint32
	for i := 0; i < n; i++ {
		c := s[i]
		var d byte
		switch {
		case c >= '0' && c <= '9':
			d = c - '0'
		case c >= 'A' && c <= 'F':
			d = c - 'A' + 10
		case c >= 'a' && c <= 'f':
			d = c - 'a' + 10
		default:
			return 0, false
		}
		v = v<<4 | uint32(d)
	}
	return v, true
}

// fields splits s at runs of spaces into at most max fields; ok is false
// when there are more.
func fields(s string, max int) ([]string, bool) {
	out := make([]string, 0, max)
	i := 0
	for i < len(s) {
		for i < len(s) && s[i] == ' ' {
			i++
		}
		if i >= len(s) {
			break
		}
		j := i
		for j < len(s) && s[j] != ' ' {
			j++
		}
		if len(out) == max {
			return nil, false
		}
		out = append(out, s[i:j])
		i = j
	}
	return out, true
}

// ParseRegLine parses the values line of a register dump:
//
//	PC   A  X  Y  Z  B  SP   MAPH MAPL LAST-OP     P  P-FLAGS   RGP uS IO
//	2011 00 00 00 00 00 01F8 0000 0000 EA       22 00 --E--I--
//
// (Xemu prints the P byte, a zero and the flags as letters; the letters are
// not used, P is.)
func ParseRegLine(line string) (Regs, error) {
	f, ok := fields(line, 14)
	if !ok || len(f) < 12 {
		return Regs{}, errBadRegs
	}
	widths := [...]int{4, 2, 2, 2, 2, 2, 4, 4, 4, 2, 2, 2}
	var v [12]uint32
	for i, w := range widths {
		x, ok := parseHex(f[i], w)
		if !ok {
			return Regs{}, fmt.Errorf("%w: field %d", errBadRegs, i+1)
		}
		v[i] = x
	}
	return Regs{
		PC: uint16(v[0]), A: uint8(v[1]), X: uint8(v[2]), Y: uint8(v[3]), Z: uint8(v[4]),
		B: uint8(v[5]), SP: uint16(v[6]), MapHi: uint16(v[7]), MapLo: uint16(v[8]),
		LastOp: uint8(v[9]), P: uint8(v[10]),
	}, nil
}

// lastRegs finds the last register dump in the lines of a reply: a header
// line followed by its values line. A trace step whose instruction sits on
// the breakpoint prints two dumps (the hit's, before the instruction, and
// the step's, after it): the last one is the state now.
func lastRegs(lines []string) (Regs, error) {
	for i := len(lines) - 2; i >= 0; i-- {
		if strings.HasPrefix(lines[i], regHeader) {
			return ParseRegLine(lines[i+1])
		}
	}
	return Regs{}, errors.New("xmega65: no registers in the reply")
}

// ParseMemLine parses one line of the "m" and "M" commands:
// ":0777C000:" and 16 bytes as 32 hex digits.
func ParseMemLine(line string) (addr uint32, data [16]byte, err error) {
	if len(line) != 1+8+1+32 || line[0] != ':' || line[9] != ':' {
		return 0, data, errors.New("xmega65: malformed memory line")
	}
	a, ok := parseHex(line[1:9], 8)
	if !ok || a > 0xFFFFFFF {
		return 0, data, errors.New("xmega65: malformed memory address")
	}
	for i := 0; i < 16; i++ {
		b, ok := parseHex(line[10+2*i:12+2*i], 2)
		if !ok {
			return 0, data, errors.New("xmega65: malformed memory byte")
		}
		data[i] = byte(b)
	}
	return a, data, nil
}

// replyError returns the error a reply reports: Xemu starts its error
// messages with "?SYNTAX ERROR".
func replyError(lines []string) error {
	for _, l := range lines {
		if strings.HasPrefix(l, "?SYNTAX ERROR") {
			msg := strings.TrimSpace(strings.TrimPrefix(l, "?SYNTAX ERROR"))
			if len(msg) > 120 {
				msg = msg[:120]
			}
			return fmt.Errorf("xmega65: monitor: %s", msg)
		}
	}
	return nil
}
