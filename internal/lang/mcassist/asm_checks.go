package mcassist

import (
	"strconv"
	"strings"

	"pagezero/internal/lang/asm"
	"pagezero/internal/m6502"
	"pagezero/internal/memdoc"
)

// operandSpan is the columns of the operand of an instruction line.
func (s *sline) operandSpan() (int, int) { return s.opCol, s.opCol + len(s.operand) }

// checkBranches finds a branch whose target is out of its reach. The
// distance is the least one: lines whose size is not known count as empty,
// so a report is certain.
func (u *unit) checkBranches() {
	for i := range u.lines {
		s := &u.lines[i]
		if s.kind != kInstr || s.macro || !(isBranch(s.mn) || s.mn == "BRA" && u.opt.CPU != m6502.NMOS6502) || s.operand == "" {
			continue
		}
		target := strings.TrimSpace(s.operand)
		if !simpleTarget(target) {
			continue
		}
		j, ok := u.find(target, i)
		if !ok || j == i || u.lines[j].macro {
			continue
		}
		lo, hi := min(i, j), max(i, j)
		if u.orig[hi+1]-u.orig[lo] > 0 {
			continue // the program counter moves in between
		}
		var dist int
		if j > i {
			dist = u.pre[j] - u.pre[i+1]
			if dist <= 127 {
				continue
			}
		} else {
			dist = u.pre[i] - u.pre[j] + 2
			if dist <= 128 {
				continue
			}
		}
		c0, c1 := s.operandSpan()
		f := mk(i, c0, c1, Error, CodeBranchRange, "mc_branch_range", "mc_why_branch", "",
			s.mn, target, strconv.Itoa(dist))
		if s.mn == "BRA" { // always taken: no opposite branch to jump over
			u.add(f)
			continue
		}
		inv := invertBranch(s.mn)
		jmp := u.styled(i, "jmp")
		text := u.styled(i, inv) + " *+5" + s.eol + u.indentOf(i) + jmp + " " + s.operand
		f.Fixes = []Fix{newFix("mc_fix_far_branch", []Edit{{Start: u.at(i, s.mnCol), End: u.at(i, c1), Text: text}}, strings.ToUpper(inv), target)}
		u.add(f)
	}
}

// simpleTarget reports a branch operand that is one name, or a run of + or
// - signs, or ca65's :+ and :-.
func simpleTarget(t string) bool {
	if t == "" {
		return false
	}
	if allSign(t) {
		return true
	}
	if t[0] == ':' {
		return len(t) > 1 && allSign(t[1:])
	}
	for i := 0; i < len(t); i++ {
		c := t[i]
		if !(c == '_' || c == '@' || c == '.' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return !(t[0] >= '0' && t[0] <= '9')
}

// immediate reports an instruction with an immediate operand and the
// expression after the #, with its column.
func (s *sline) immediate() (expr string, col int, ok bool) {
	if s.kind != kInstr || !s.l.HasMode || s.l.Mode != m6502.Immediate || !strings.HasPrefix(s.operand, "#") || s.illegal {
		return "", 0, false
	}
	e := s.operand[1:]
	lead := len(e) - len(strings.TrimLeft(e, " \t"))
	return strings.TrimSpace(e), s.opCol + 1 + lead, true
}

// checkImmediate finds #$1234: a value that is more than a byte.
func (u *unit) checkImmediate() {
	for i := range u.lines {
		s := &u.lines[i]
		expr, col, ok := s.immediate()
		if !ok || s.macro || expr == "" || expr[0] == '<' || expr[0] == '>' || strings.HasPrefix(expr, ".") {
			continue
		}
		v, ok := asm.Value(expr, u.prog.Symbols)
		if !ok || v >= -128 && v <= 255 {
			continue
		}
		f := mk(i, s.opCol, s.opCol+len(s.operand), Error, CodeImm16, "mc_imm_16bit", "mc_why_imm", "",
			expr, strconv.Itoa(v)+" ("+hexOf(v)+")")
		at := u.at(i, s.opCol) + 1 // right after the #
		f.Fixes = []Fix{
			newFix("mc_fix_imm_lo", []Edit{{Start: at, End: at, Text: "<"}}, expr),
			newFix("mc_fix_imm_hi", []Edit{{Start: at, End: at, Text: ">"}}, expr),
		}
		_ = col
		u.add(f)
	}
}

func hexOf(v int) string {
	if v < 0 {
		return "-" + hex4(-v)
	}
	if v > 0xFFFF {
		return "$" + strings.ToUpper(strconv.FormatInt(int64(v), 16))
	}
	return hex4(v)
}

// loadsWithImmediate are the instructions where a forgotten # is a likely
// slip: those that take a value from a number.
var loadsWithImmediate = map[string]bool{
	"LDA": true, "LDX": true, "LDY": true, "CMP": true, "CPX": true, "CPY": true,
	"ADC": true, "SBC": true, "AND": true, "ORA": true, "EOR": true,
}

// checkMissingHash finds LDA 5 where LDA #5 was meant: an operand that is a
// decimal or binary number or a character.
func (u *unit) checkMissingHash() {
	for i := range u.lines {
		s := &u.lines[i]
		if s.kind != kInstr || s.macro || !loadsWithImmediate[s.mn] || s.illegal {
			continue
		}
		o := s.operand
		if o == "" || !obviousConstant(o) {
			continue
		}
		f := mk(i, s.opCol, s.opCol+len(o), Warning, CodeMissingHash, "mc_missing_hash", "mc_why_hash", "",
			s.mn, o, o)
		at := u.at(i, s.opCol)
		f.Fixes = []Fix{newFix("mc_fix_hash", []Edit{{Start: at, End: at, Text: "#"}}, o)}
		u.add(f)
	}
}

// obviousConstant reports an operand that is a small decimal number, a
// binary number or a character: written that way it is rarely an address.
func obviousConstant(o string) bool {
	switch {
	case len(o) == 3 && o[0] == '\'' && o[2] == '\'':
		return true
	case len(o) >= 2 && o[0] == '%':
		for i := 1; i < len(o); i++ {
			if o[i] != '0' && o[i] != '1' {
				return false
			}
		}
		return true
	}
	if len(o) > 3 {
		return false
	}
	for i := 0; i < len(o); i++ {
		if o[i] < '0' || o[i] > '9' {
			return false
		}
	}
	n, err := strconv.Atoi(o)
	return err == nil && n <= 255
}

// checkZeroPage finds the zero page and indirect mistakes: a pointer at $FF
// or above $FF, JMP ($xxFF), and an absolute address that is on the zero
// page.
func (u *unit) checkZeroPage() {
	for i := range u.lines {
		s := &u.lines[i]
		if s.kind != kInstr || s.macro || s.illegal || !s.l.HasMode || s.operand == "" {
			continue
		}
		c0, c1 := s.operandSpan()
		switch s.l.Mode {
		case m6502.IndirectY, m6502.IndirectX:
			o := stripBlanks(s.operand)
			k := strings.LastIndexByte(o, ')')
			if len(o) < 3 || o[0] != '(' || k < 0 {
				continue
			}
			inner := o[1:k]
			if s.l.Mode == m6502.IndirectX && len(inner) > 2 {
				inner = inner[:len(inner)-2]
			}
			if len(inner) > 2 && inner[1] == ':' {
				inner = inner[2:]
			}
			v, ok := asm.Value(inner, u.prog.Symbols)
			switch {
			case !ok:
			case v > 0xFF:
				u.add(mk(i, c0, c1, Error, CodeZPPointerBig, "mc_zp_pointer_big", "mc_why_zp_need", "", inner, hexOf(v)))
			case v == 0xFF && s.l.Mode == m6502.IndirectY:
				u.add(mk(i, c0, c1, Warning, CodeZPPointerFF, "mc_zp_pointer_ff", "mc_why_zp_wrap", "", inner))
			}
		case m6502.Indirect:
			o := stripBlanks(s.operand)
			if s.mn != "JMP" || len(o) < 3 || o[0] != '(' || o[len(o)-1] != ')' {
				continue
			}
			if v, ok := asm.Value(o[1:len(o)-1], u.prog.Symbols); ok && v&0xFF == 0xFF && v >= 0 {
				u.add(mk(i, c0, c1, Warning, CodeJmpIndirect, "mc_jmp_indirect", "mc_why_jmp_ind", "", hexOf(v)))
			}
		case m6502.Absolute, m6502.AbsoluteX, m6502.AbsoluteY, m6502.ZeroPage, m6502.ZeroPageX, m6502.ZeroPageY:
			if u.opt.Dialect != ACME && u.opt.Dialect != Tass64 {
				continue // only these two read leading zeros as "absolute"
			}
			u.checkAbsForZP(i, s)
		}
	}
}

func stripBlanks(s string) string {
	if !strings.ContainsAny(s, " \t") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != ' ' && s[i] != '\t' {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// checkAbsForZP reports $0020 where $20 is shorter.
func (u *unit) checkAbsForZP(i int, s *sline) {
	o := s.operand
	end := len(o)
	if n := len(o); n > 2 && o[n-2] == ',' {
		end = n - 2
	}
	tok := strings.TrimSpace(o[:end])
	if len(tok) < 5 || tok[0] != '$' {
		return
	}
	for k := 1; k < len(tok); k++ {
		c := tok[k]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return
		}
	}
	v, err := strconv.ParseInt(tok[1:], 16, 32)
	if err != nil || v > 0xFF {
		return
	}
	in, ok := asm.LookupCPU(u.opt.CPU, s.mn)
	if !ok {
		return
	}
	zp := m6502.ZeroPage
	switch s.l.Mode {
	case m6502.AbsoluteX, m6502.ZeroPageX:
		zp = m6502.ZeroPageX
	case m6502.AbsoluteY, m6502.ZeroPageY:
		zp = m6502.ZeroPageY
	}
	if _, has := in.ModeOf(zp); !has {
		return
	}
	at := strings.Index(s.operand, tok)
	short := "$" + tok[len(tok)-2:]
	f := mk(i, s.opCol+at, s.opCol+at+len(tok), Info, CodeAbsForZP, "mc_abs_for_zp", "mc_why_zp_short", "", tok, short)
	f.Fixes = []Fix{newFix("mc_fix_zp", []Edit{{Start: u.at(i, s.opCol+at), End: u.at(i, s.opCol+at+len(tok)), Text: short}}, short)}
	u.add(f)
}

// storeMnemonics write memory; rmw read, change and write it.
var storeMnemonics = map[string]bool{"STA": true, "STX": true, "STY": true, "SAX": true}
var rmwMnemonics = map[string]bool{"INC": true, "DEC": true, "ASL": true, "LSR": true, "ROL": true, "ROR": true}

// writesMemory reports an instruction that writes the memory of a plain
// address operand, and the address.
func (u *unit) writeTarget(s *sline) (int, bool) {
	if s.kind != kInstr || s.macro || s.operand == "" || s.illegal {
		return 0, false
	}
	if !storeMnemonics[s.mn] && !rmwMnemonics[s.mn] {
		return 0, false
	}
	if !s.l.HasMode || s.l.Mode != m6502.Absolute && s.l.Mode != m6502.ZeroPage {
		return 0, false
	}
	return operandBase(s.operand, u.prog.Symbols)
}

// checkWrites finds stores that do nothing or go under a ROM, using the
// documentation of the memory cells.
func (u *unit) checkWrites() {
	set := memdoc.Default()
	banks := false // the file writes $01: it switches ROMs itself
	for i := range u.lines {
		if a, ok := u.writeTarget(&u.lines[i]); ok && a == 1 {
			banks = true
		}
	}
	for i := range u.lines {
		s := &u.lines[i]
		a, ok := u.writeTarget(s)
		if !ok || a < 0 || a > 0xFFFF {
			continue
		}
		c0, c1 := s.operandSpan()
		switch {
		case a >= 0xD02F && a <= 0xD03F || a >= 0xD41D && a <= 0xD41F:
			u.add(mk(i, c0, c1, Warning, CodeWriteUnused, "mc_write_unused", "mc_why_readonly", "", s.mn, hex4(a)))
			u.out[len(u.out)-1].Addr = a
			continue
		}
		cell := set.Cell(uint16(a))
		for _, r := range cell.Roles {
			if r.Port != cell.DefaultPort {
				continue
			}
			switch {
			case r.Read == memdoc.LayerIO && r.Doc.Entry != nil && r.Doc.Entry.Access == memdoc.ReadOnly:
				f := mk(i, c0, c1, Warning, CodeWriteReadOnly, "mc_write_readonly", "mc_why_readonly", "", s.mn, hex4(a), r.Doc.Entry.Name)
				f.Addr = a
				u.add(f)
			case !banks && (r.Read == memdoc.LayerBASIC || r.Read == memdoc.LayerKERNAL) && r.Write == memdoc.LayerRAM:
				rom := "KERNAL"
				if r.Read == memdoc.LayerBASIC {
					rom = "BASIC"
				}
				f := mk(i, c0, c1, Info, CodeWriteROM, "mc_write_rom", "mc_why_rom", "", s.mn, hex4(a), rom)
				f.Addr = a
				u.add(f)
			}
		}
	}
}
