package mcassist

import (
	"strconv"
	"strings"

	"pagezero/internal/memdoc"
)

// ctok is a token of a C source.
type ctok struct {
	text      string
	ident     bool
	num       bool
	off, end  int // byte offsets in the source
	line, col int
}

// lexC splits C into identifiers, numbers and punctuation. Comments, strings
// and character constants are skipped. It is one pass.
func lexC(src []byte) []ctok {
	var out []ctok
	line, ls := 0, 0
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '\n':
			line++
			i++
			ls = i
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			i += 2
			for i < len(src) && !(src[i] == '*' && i+1 < len(src) && src[i+1] == '/') {
				if src[i] == '\n' {
					line++
					ls = i + 1
				}
				i++
			}
			i = min(i+2, len(src))
		case c == '"' || c == '\'':
			q := c
			i++
			for i < len(src) && src[i] != q && src[i] != '\n' {
				if src[i] == '\\' {
					i++
				}
				i++
			}
			i++
		case isWordByte(c):
			j := i
			for j < len(src) && (isWordByte(src[j]) || src[j] == '.' && c >= '0' && c <= '9') {
				j++
			}
			out = append(out, ctok{text: string(src[i:j]), ident: !(c >= '0' && c <= '9'), num: c >= '0' && c <= '9',
				off: i, end: j, line: line, col: i - ls})
			i = j
		default:
			j := i + 1
			if j < len(src) && (c == '+' && src[j] == '+' || c == '+' && src[j] == '=' || c == '=' && src[j] == '=' ||
				c == '<' && src[j] == '=' || c == '!' && src[j] == '=' || c == '>' && src[j] == '=') {
				j++
			}
			out = append(out, ctok{text: string(src[i:j]), off: i, end: j, line: line, col: i - ls})
			i = j
		}
	}
	return out
}

// cNumber reads a C integer constant.
func cNumber(s string) (int, bool) {
	s = strings.TrimRight(s, "uUlL")
	if s == "" {
		return 0, false
	}
	base := 10
	switch {
	case strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X"):
		base, s = 16, s[2:]
	case strings.HasPrefix(s, "0b") || strings.HasPrefix(s, "0B"):
		base, s = 2, s[2:]
	}
	v, err := strconv.ParseInt(s, base, 32)
	return int(v), err == nil
}

var cTypeWords = map[string]bool{
	"unsigned": true, "signed": true, "char": true, "int": true, "short": true, "long": true, "const": true,
	"volatile": true, "uint8_t": true, "int8_t": true, "uint16_t": true, "int16_t": true, "byte": true, "word": true,
	"void": true, "bool": true, "static": true, "register": true, "uint32_t": true, "int32_t": true,
}

// C checks a C source for the pitfalls of the 6502 compilers. It returns the
// findings sorted by line and column.
func C(src []byte) []Finding {
	if len(src) > MaxBytes || len(src) == 0 {
		return nil
	}
	toks := lexC(src)
	var out []Finding
	out = append(out, cPointers(toks)...)
	out = append(out, cLocals(src, toks)...)
	out = append(out, cLoops(toks)...)
	return finish(out)
}

// cPointers finds casts of a hardware address to a pointer without volatile,
// and assignments through such an address to registers that ignore them.
func cPointers(toks []ctok) []Finding {
	var out []Finding
	set := memdoc.Default()
	for i := 1; i+1 < len(toks); i++ {
		t := toks[i]
		if !t.num {
			continue
		}
		addr, ok := cNumber(t.text)
		if !ok || addr < 0 || addr > 0xFFFF {
			continue
		}
		// the cast before the number: ( type words * )
		vol := false
		castStart := -1
		if toks[i-1].text == ")" {
			k := i - 2
			if k >= 0 && toks[k].text == "*" {
				for k--; k >= 0 && cTypeWords[toks[k].text]; k-- {
					vol = vol || toks[k].text == "volatile"
					castStart = k
				}
				if castStart < 0 || k < 0 || toks[k].text != "(" {
					castStart = -1
				}
			}
		}
		if castStart >= 0 && addr >= 0xD000 && addr <= 0xDFFF && !vol {
			tk := toks[castStart]
			f := mk(tk.line, tk.col, toks[i-1].col+1, Warning, CodeCVolatile, "mc_c_volatile", "mc_why_c_vol", "", hex4(addr))
			f.Addr = addr
			f.Fixes = []Fix{newFix("mc_fix_volatile", []Edit{{Start: tk.off, End: tk.off, Text: "volatile "}})}
			out = append(out, f)
		}
		// an assignment to the address
		j := i + 1
		for j < len(toks) && toks[j].text == ")" {
			j++
		}
		isPoke := i >= 2 && toks[i-1].text == "(" && toks[i-2].text == "POKE" && toks[i+1].text == ","
		if isPoke || castStart >= 0 && j < len(toks) && toks[j].text == "=" && i >= 3 {
			if name, bad := cDeadWrite(set, addr); bad {
				f := mk(t.line, t.col, t.col+len(t.text), Warning, CodeCWrite, "mc_c_write", "mc_why_readonly", "", "assignment", hex4(addr), name)
				f.Addr = addr
				out = append(out, f)
			}
		}
	}
	return out
}

// cDeadWrite reports an address whose write does nothing, with its name.
func cDeadWrite(set *memdoc.Set, addr int) (string, bool) {
	if addr >= 0xD02F && addr <= 0xD03F || addr >= 0xD41D && addr <= 0xD41F {
		return "no register", true
	}
	c := set.Cell(uint16(addr))
	for _, r := range c.Roles {
		if r.Port == c.DefaultPort && r.Read == memdoc.LayerIO && r.Doc.Entry != nil && r.Doc.Entry.Access == memdoc.ReadOnly {
			return r.Doc.Entry.Name + ", read-only", true
		}
	}
	return "", false
}

// cTypeSize is the size of the element of an array declaration.
func cTypeSize(words []string, pointer bool) int {
	if pointer {
		return 2
	}
	long, short := false, false
	size := 0
	for _, w := range words {
		switch w {
		case "char", "uint8_t", "int8_t", "byte", "bool":
			size = 1
		case "int", "uint16_t", "int16_t", "word":
			if size == 0 {
				size = 2
			}
		case "short":
			short = true
		case "long", "uint32_t", "int32_t":
			long = true
		}
	}
	switch {
	case long:
		return 4
	case size > 0:
		return size
	case short || contains(words, "unsigned") || contains(words, "signed"):
		return 2
	}
	return 0
}

func contains(ws []string, w string) bool {
	for _, x := range ws {
		if x == w {
			return true
		}
	}
	return false
}

// cLocals finds large arrays declared inside a function.
func cLocals(src []byte, toks []ctok) []Finding {
	var out []Finding
	var stack []bool // true: the block belongs to a function body
	stmtStart := 0
	for i := 0; i < len(toks); i++ {
		switch toks[i].text {
		case "{":
			in := false
			if len(stack) > 0 {
				in = stack[len(stack)-1]
			} else {
				in = i > 0 && toks[i-1].text == ")"
			}
			if len(stack) < 1024 {
				stack = append(stack, in)
			}
			stmtStart = i + 1
			continue
		case "}":
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			stmtStart = i + 1
			continue
		case ";":
			stmtStart = i + 1
			continue
		}
		if len(stack) == 0 || !stack[len(stack)-1] || toks[i].text != "[" || i == 0 || !toks[i-1].ident {
			continue
		}
		// type words ... name [ n ] ... ;  with the type at the statement start
		name := toks[i-1]
		var words []string
		pointer, static := false, false
		for k := stmtStart; k < i-1; k++ {
			w := toks[k].text
			switch {
			case w == "*":
				pointer = true
			case w == "static" || w == "extern" || w == "const":
				static = true
			case cTypeWords[w]:
				words = append(words, w)
			default:
				words = nil
				k = i // not a plain declaration
			}
		}
		es := cTypeSize(words, pointer)
		if es == 0 || static || len(words) == 0 {
			continue
		}
		total := es
		k := i
		for k+2 < len(toks) && toks[k].text == "[" && toks[k+1].num && toks[k+2].text == "]" {
			n, ok := cNumber(toks[k+1].text)
			if !ok || n <= 0 {
				total = 0
				break
			}
			total *= n
			k += 3
		}
		if total < 256 {
			continue
		}
		first := toks[stmtStart]
		f := mk(name.line, name.col, name.col+len(name.text), Warning, CodeCLocal, "mc_c_local", "mc_why_c_local", "", name.text, strconv.Itoa(total))
		f.Fixes = []Fix{newFix("mc_fix_static", []Edit{{Start: first.off, End: first.off, Text: "static "}}, name.text)}
		out = append(out, f)
		i = k - 1
	}
	return out
}

// cLoops finds for (int i = 0; i < 100; i++) where unsigned char would do.
func cLoops(toks []ctok) []Finding {
	var out []Finding
	wide := map[string]bool{"int": true, "short": true, "unsigned": true, "signed": true, "uint16_t": true, "int16_t": true}
	for i := 0; i+12 < len(toks); i++ {
		if toks[i].text != "for" || toks[i+1].text != "(" {
			continue
		}
		k := i + 2
		ts := k
		for k < len(toks) && (wide[toks[k].text] || toks[k].text == "long" && false) {
			k++
		}
		if k == ts || k+10 >= len(toks) {
			continue
		}
		te := k
		v := toks[k]
		if !v.ident || toks[k+1].text != "=" || !toks[k+2].num || toks[k+3].text != ";" ||
			toks[k+4].text != v.text || (toks[k+5].text != "<" && toks[k+5].text != "<=") || !toks[k+6].num || toks[k+7].text != ";" {
			continue
		}
		inc := toks[k+8].text == v.text && toks[k+9].text == "++" || toks[k+8].text == "++" && toks[k+9].text == v.text
		if !inc {
			continue
		}
		init, ok1 := cNumber(toks[k+2].text)
		bound, ok2 := cNumber(toks[k+6].text)
		if !ok1 || !ok2 || init < 0 {
			continue
		}
		if toks[k+5].text == "<=" {
			bound++
		}
		if bound > 255 || init >= bound {
			continue
		}
		f := mk(toks[ts].line, toks[ts].col, toks[te-1].col+len(toks[te-1].text), Info, CodeCLoop, "mc_c_loop", "mc_why_c_loop", "", v.text, strconv.Itoa(bound))
		f.Fixes = []Fix{newFix("mc_fix_uchar", []Edit{{Start: toks[ts].off, End: toks[te-1].end, Text: "unsigned char"}})}
		out = append(out, f)
	}
	return out
}
