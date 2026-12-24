package ui

import (
	"strconv"
	"strings"

	"pagezero/internal/m6502"
)

// The mode line of the mnemonic hover: the addressing mode, opcode, bytes and
// cycles of the instruction on the hovered line, read from its operand text.
// A hand-written scanner, linear in the length of the line; a line it cannot
// classify gets no mode line (the table of all modes stays).

// operandModes returns the addressing modes an operand written as text can
// mean, and its expression (without the register, brackets or #). The
// zero page and absolute forms look alike, so a few candidates may come back.
func operandModes(op string) (modes []m6502.Mode, expr string) {
	op = strings.TrimSpace(stripAsmComment(op))
	if op == "" {
		return []m6502.Mode{m6502.Implied}, ""
	}
	if strings.EqualFold(op, "a") {
		return []m6502.Mode{m6502.Accumulator}, ""
	}
	if op[0] == '#' {
		return []m6502.Mode{m6502.Immediate}, strings.TrimSpace(op[1:])
	}
	// A trailing ",x" or ",y" (spaces allowed around the comma).
	index := byte(0)
	if i := strings.LastIndexByte(op, ','); i >= 0 {
		if r := strings.TrimSpace(op[i+1:]); len(r) == 1 && (r[0]|0x20 == 'x' || r[0]|0x20 == 'y') {
			index = r[0] | 0x20
			if !strings.HasPrefix(op, "(") || strings.HasSuffix(strings.TrimSpace(op[:i]), ")") {
				op = strings.TrimSpace(op[:i])
			}
		}
	}
	if strings.HasPrefix(op, "(") {
		// (e,x)  (e),y  (e)
		if strings.HasSuffix(op, ")") {
			in := strings.TrimSpace(op[1 : len(op)-1])
			if i := strings.LastIndexByte(in, ','); i >= 0 {
				if r := strings.TrimSpace(in[i+1:]); len(r) == 1 && r[0]|0x20 == 'x' {
					return []m6502.Mode{m6502.IndirectX, m6502.IndirectAbsX}, strings.TrimSpace(in[:i])
				}
			}
			if index == 'y' {
				return []m6502.Mode{m6502.IndirectY}, in
			}
			if index == 0 {
				return []m6502.Mode{m6502.Indirect, m6502.IndirectZP}, in
			}
		}
		if index == 'y' || index == 'x' {
			// "(e,x" written with the index outside; not a mode of its own.
			return nil, ""
		}
	}
	switch index {
	case 'x':
		return []m6502.Mode{m6502.ZeroPageX, m6502.AbsoluteX}, op
	case 'y':
		return []m6502.Mode{m6502.ZeroPageY, m6502.AbsoluteY}, op
	}
	return []m6502.Mode{m6502.ZeroPage, m6502.Absolute, m6502.Relative}, op
}

// stripAsmComment cuts a ";" comment, skipping quoted characters and strings.
func stripAsmComment(s string) string {
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case ';':
			return s[:i]
		case '"', '\'':
			j := i + 1
			for j < len(s) && s[j] != c {
				j++
			}
			i = j
		}
	}
	return s
}

// exprSize says whether an operand expression is a value that fits a byte:
// size 2 (zero page) or 3 (absolute), or 0 when it cannot tell.
func (s *state) exprSize(expr string) int {
	expr = strings.TrimSpace(expr)
	if expr == "" || len(expr) > 40 {
		return 0
	}
	var v int64
	var err error
	switch {
	case expr[0] == '$':
		v, err = strconv.ParseInt(expr[1:], 16, 32)
	case strings.HasPrefix(expr, "0x") || strings.HasPrefix(expr, "0X"):
		v, err = strconv.ParseInt(expr[2:], 16, 32)
	case expr[0] == '%':
		v, err = strconv.ParseInt(expr[1:], 2, 32)
	case expr[0] >= '0' && expr[0] <= '9':
		v, err = strconv.ParseInt(expr, 10, 32)
	default:
		for i := 0; i < len(expr); i++ {
			c := expr[i]
			if !(c == '_' || c == '.' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
				return 0
			}
		}
		var ok bool
		if v, ok = s.symbolValue(expr); !ok {
			return 0
		}
	}
	if err != nil || v < 0 || v > 0xFFFF {
		return 0
	}
	if v < 0x100 {
		return 2
	}
	return 3
}

// mnemonicOpcode finds the opcode of the instruction at the end of the word:
// text is the source line, end the offset after the mnemonic; bytes is the
// size the gutter knows for the line (0 when it does not). It is nil when the
// operand does not say which opcode it is.
func (s *state) mnemonicOpcode(cpu m6502.Variant, word, text string, end, bytes int) *m6502.Opcode {
	modes, expr := operandModes(text[end:])
	if len(modes) == 0 {
		return nil
	}
	matrix := m6502.TableFor(cpu)
	up := strings.ToUpper(word)
	var found []*m6502.Opcode
	for _, m := range modes {
		for code := 0; code < 256; code++ {
			o := &matrix[code]
			if o.Mnemonic == up && o.Mode == m && (cpu == m6502.NMOS6502 || cpu.Available(o)) && o.Prefix == 0 {
				found = append(found, o)
				break
			}
		}
	}
	if len(found) > 1 {
		want := bytes
		if want == 0 {
			want = s.exprSize(expr)
		}
		var pick []*m6502.Opcode
		for _, o := range found {
			if int(o.Size) == want {
				pick = append(pick, o)
			}
		}
		found = pick
	}
	if len(found) != 1 {
		return nil
	}
	return found[0]
}

// markOpcodeRow bolds the mode cell of the table row of an opcode, so the
// hover shows which row is the one on this line (the same mark the language
// provider's hover makes).
func markOpcodeRow(md string, o *m6502.Opcode) string {
	code := "| $" + strings.ToUpper(strconv.FormatUint(uint64(o.Code)|0x100, 16)[1:])
	rows := strings.Split(md, "\n")
	for i, r := range rows {
		if !strings.HasPrefix(r, "| ") || !strings.Contains(r, code) || strings.Contains(r, "**") {
			continue
		}
		cells := strings.SplitN(r, "|", 3)
		if len(cells) == 3 {
			rows[i] = "| **" + strings.TrimSpace(cells[1]) + "** |" + cells[2]
		}
		break
	}
	return strings.Join(rows, "\n")
}
