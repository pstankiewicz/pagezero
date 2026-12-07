package vim

import (
	"strings"
	"unicode"
)

// RegKind says how a register's text is put: as characters, whole lines or a
// block.
type RegKind uint8

const (
	Charwise RegKind = iota
	Linewise
	Blockwise
)

// Register is the content of a register. Linewise text ends with a newline;
// blockwise text holds one line of the block per text line.
type Register struct {
	Text string
	Kind RegKind
}

// maxRegister bounds the text of one register.
const maxRegister = 64 << 20

// registers holds Vim's registers.
type registers struct {
	named    [26]Register
	numbered [10]Register
	small    Register // "-
	unnamed  byte     // the register '"' points at
	last     Register // what was last written, for '"'
	// lastInsert is ".", lastEx ":" (both read-only).
	lastInsert string
	lastEx     string
	// clip is what was last written to the system clipboard, so that a put
	// of the same text keeps its kind.
	clip Register
}

// validReg reports whether c names a register.
func validReg(c rune) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	}
	return strings.ContainsRune(`"-_+*/:.%#`, c)
}

// writableReg reports whether a yank or delete can name c.
func writableReg(c rune) bool {
	return validReg(c) && !strings.ContainsRune(`/:.%#`, c)
}

// isClipboard reports whether c is a system clipboard register.
func isClipboard(c byte) bool { return c == '+' || c == '*' }

// store records yanked or deleted text. reg is the register named with '"'
// (0 for none); yank tells a yank from a delete; small marks a delete within
// one line, which goes to "- instead of "1.
func (r *registers) store(reg byte, rg Register, yank, small bool) {
	if len(rg.Text) > maxRegister {
		return
	}
	switch {
	case reg == '_':
		return
	case reg >= 'a' && reg <= 'z':
		r.named[reg-'a'] = rg
	case reg >= 'A' && reg <= 'Z':
		p := &r.named[unicode.ToLower(rune(reg))-'a']
		switch {
		case p.Kind == Linewise && rg.Kind != Linewise:
			p.Text += rg.Text + "\n"
		case p.Kind != Linewise && rg.Kind == Linewise && p.Text != "":
			p.Text += "\n" + rg.Text
			p.Kind = Linewise
		default:
			p.Text += rg.Text
			if p.Kind == Charwise {
				p.Kind = rg.Kind
			}
		}
		rg = *p
	case reg >= '1' && reg <= '9':
		r.numbered[reg-'0'] = rg
	case reg == '-':
		r.small = rg
	}
	r.last = rg
	if reg != 0 && reg != '"' {
		// A named register takes the text alone: "0 and "1 stay.
		r.unnamed = reg
		if isClipboard(reg) {
			r.clip = rg
		}
		return
	}
	if yank {
		r.numbered[0] = rg
		r.unnamed = '0'
		return
	}
	if small && rg.Kind != Linewise {
		r.small = rg
		r.unnamed = '-'
		return
	}
	copy(r.numbered[2:], r.numbered[1:9])
	r.numbered[1] = rg
	r.unnamed = '1'
}

// get returns the content of a readable register other than the clipboard.
func (r *registers) get(reg byte, lastSearch, path string) (Register, bool) {
	switch {
	case reg == 0 || reg == '"':
		return r.last, r.last.Text != "" || r.last.Kind == Linewise
	case reg >= 'a' && reg <= 'z':
		g := r.named[reg-'a']
		return g, g.Text != ""
	case reg >= 'A' && reg <= 'Z':
		g := r.named[unicode.ToLower(rune(reg))-'a']
		return g, g.Text != ""
	case reg >= '0' && reg <= '9':
		g := r.numbered[reg-'0']
		return g, g.Text != ""
	case reg == '-':
		return r.small, r.small.Text != ""
	case reg == '/':
		return Register{Text: lastSearch}, lastSearch != ""
	case reg == ':':
		return Register{Text: r.lastEx}, r.lastEx != ""
	case reg == '.':
		return Register{Text: r.lastInsert}, r.lastInsert != ""
	case reg == '%':
		return Register{Text: path}, path != ""
	}
	return Register{}, false
}
