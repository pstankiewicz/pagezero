package ide

import (
	"strconv"
	"strings"

	"pagezero/internal/lang/asm"
)

// Inlay hints for the languages with no provider of their own: the address
// of a label, the value of a constant, the size of a data line. They read one
// source line (and ask the environment for symbols and the line's bytes), so
// the window may call them for every visible line on every frame.

// InlayEnv is what the hints ask the window.
type InlayEnv struct {
	// Symbol finds the value of a name: a label's address or a constant.
	Symbol func(name string) (value int64, ok bool)
	// Cell gives the address and size of the code or data the line produced,
	// from the last assembly or build; ok is false when it has none.
	Cell func() (addr, bytes int, ok bool)
	// Tr translates a message; nil gives the message identifier.
	Tr func(id string, data map[string]any) string
}

func (e InlayEnv) tr(id string, data map[string]any) string {
	if e.Tr != nil {
		return e.Tr(id, data)
	}
	return id
}

func hex4(v int64) string {
	s := strings.ToUpper(strconv.FormatInt(v, 16))
	for len(s) < 4 {
		s = "0" + s
	}
	return "$" + s
}

// valueText is "$D020 · 53280", or only the other notation when the text of
// the value already is a plain number.
func valueText(v int64, expr string) string {
	expr = strings.TrimSpace(expr)
	dec := strconv.FormatInt(v, 10)
	switch {
	case v < 0:
		return dec
	case strings.HasPrefix(expr, "$") || strings.HasPrefix(strings.ToLower(expr), "0x"):
		return dec
	case expr == dec:
		return hex4(v)
	}
	return hex4(v) + " · " + dec
}

var dataWords = map[string]bool{
	"byte": true, "word": true, "text": true, "fill": true, "pet": true, "scr": true, "dbyt": true,
	"null": true, "ptext": true, "addr": true, "lbyte": true, "hbyte": true, "hex": true,
	"dc.b": true, "dc.w": true, "ds": true, "db": true, "dw": true, "8": true, "16": true, "24": true,
	"32": true, "dcb": true, "res": true, "dword": true, "long": true, "char": true, "rta": true,
}

// idents lists the identifiers of an expression.
func idents(expr string) []string {
	var out []string
	for i := 0; i < len(expr); {
		c := expr[i]
		switch {
		case c == '$' || c == '%' || c >= '0' && c <= '9':
			// a number: skip its digits and letters ($d0ff, 0x1F)
			i++
			for i < len(expr) && (expr[i] >= '0' && expr[i] <= '9' || expr[i] >= 'a' && expr[i] <= 'f' || expr[i] >= 'A' && expr[i] <= 'F' || expr[i] == 'x' || expr[i] == 'X') {
				i++
			}
		case c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			j := i + 1
			for j < len(expr) && (expr[j] == '_' || expr[j] >= '0' && expr[j] <= '9' || expr[j] >= 'a' && expr[j] <= 'z' || expr[j] >= 'A' && expr[j] <= 'Z') {
				j++
			}
			out = append(out, expr[i:j])
			i = j
		default:
			i++
		}
		if len(out) > 16 {
			break
		}
	}
	return out
}

// evalExpr evaluates an assembler expression with the symbols of env.
func evalExpr(expr string, env InlayEnv) (int64, bool) {
	syms := map[string]int{}
	if env.Symbol != nil {
		for _, id := range idents(expr) {
			if v, ok := env.Symbol(id); ok {
				syms[id] = int(v)
			}
		}
	}
	v, ok := asm.Value(expr, syms)
	return int64(v), ok
}

// InlayAsm is the hint of an assembly line: the address of a label, the value
// of a constant, the size of a data line.
func InlayAsm(row string, env InlayEnv) string {
	if len(row) == 0 || len(row) > 400 {
		return ""
	}
	p := asm.ParseRows([]string{row})
	ln := &p.Lines[0]
	if ln.Constant != nil {
		if v, ok := evalExpr(ln.Constant[1], env); ok {
			return "= " + valueText(v, ln.Constant[1])
		}
		return ""
	}
	var parts []string
	if ln.Label != nil {
		name := strings.TrimRight(ln.Label.Text, ":")
		if name != "" && name[0] != '@' && name[0] != '.' {
			if addr, _, ok := env.cell(); ok && ln.Mnemonic != nil {
				parts = append(parts, hex4(int64(addr)))
			} else if v, ok := env.symbol(name); ok && v >= 0 && v <= 0xFFFF {
				parts = append(parts, hex4(v))
			}
		}
	}
	if ln.Directive != nil && ln.Mnemonic == nil {
		d := strings.ToLower(strings.TrimLeft(ln.Directive.Text, ".!"))
		if dataWords[d] {
			_, n, ok := env.cell()
			if !ok || n <= 0 {
				// No assembly yet: count the items of the line itself.
				n, ok = dataSizeOf(d, ln.Args, env)
			}
			if ok && n > 0 {
				if n == 1 {
					parts = append(parts, env.tr("inlay_byte", nil))
				} else {
					parts = append(parts, env.tr("inlay_bytes", map[string]any{"N": n}))
				}
			}
		}
	}
	return strings.Join(parts, "  ")
}

func (e InlayEnv) cell() (int, int, bool) {
	if e.Cell == nil {
		return 0, 0, false
	}
	return e.Cell()
}

func (e InlayEnv) symbol(name string) (int64, bool) {
	if e.Symbol == nil {
		return 0, false
	}
	return e.Symbol(name)
}

// InlayC is the hint of a C line: the value of a "#define NAME value".
func InlayC(row string, env InlayEnv) string {
	t := strings.TrimSpace(row)
	if len(t) > 400 || !strings.HasPrefix(t, "#") {
		return ""
	}
	t = strings.TrimSpace(t[1:])
	if !strings.HasPrefix(t, "define") {
		return ""
	}
	t = strings.TrimSpace(t[len("define"):])
	i := 0
	for i < len(t) && (t[i] == '_' || t[i] >= 'a' && t[i] <= 'z' || t[i] >= 'A' && t[i] <= 'Z' || i > 0 && t[i] >= '0' && t[i] <= '9') {
		i++
	}
	if i == 0 || i >= len(t) || t[i] == '(' {
		return ""
	}
	expr := cutComment(strings.TrimSpace(t[i:]))
	if expr == "" {
		return ""
	}
	if v, ok := evalExpr(expr, env); ok {
		return "= " + valueText(v, expr)
	}
	return ""
}

// InlayProg8 is the hint of a Prog8 line: the value of a constant.
func InlayProg8(row string, env InlayEnv) string {
	t := strings.TrimSpace(row)
	if len(t) > 400 || !strings.HasPrefix(t, "const ") {
		return ""
	}
	k := strings.IndexByte(t, '=')
	if k < 0 {
		return ""
	}
	expr := cutComment(strings.TrimSpace(t[k+1:]))
	if v, ok := evalExpr(expr, env); ok {
		return "= " + valueText(v, expr)
	}
	return ""
}

// cutComment removes a trailing "//" or ";" comment.
func cutComment(s string) string {
	if i := strings.Index(s, "//"); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexByte(s, ';'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// dataSizeOf estimates the bytes of a data line from its text: the items of
// .byte/.text (a string is its length), two bytes for each .word item, and the
// count of .fill/.res/ds. ok is false when it cannot tell.
func dataSizeOf(dir, args string, env InlayEnv) (int, bool) {
	items := splitItems(args)
	if len(items) == 0 {
		return 0, false
	}
	switch dir {
	case "byte", "db", "dc.b", "text", "pet", "scr", "hex", "8", "char", "null", "ptext", "lbyte", "hbyte":
		n := 0
		for _, it := range items {
			if l := len(it); l >= 2 && it[0] == '"' && it[l-1] == '"' {
				n += l - 2
			} else {
				n++
			}
		}
		if dir == "null" || dir == "ptext" {
			n++
		}
		return n, true
	case "word", "dw", "dc.w", "addr", "dbyt", "rta", "16":
		return 2 * len(items), true
	case "fill", "ds", "res":
		if v, ok := evalExpr(items[0], env); ok && v > 0 && v <= 0x10000 {
			return int(v), true
		}
	}
	return 0, false
}

// splitItems splits a directive's arguments at the commas outside quotes and
// cuts a trailing comment.
func splitItems(args string) []string {
	var out []string
	start := 0
	var quote byte
	for i := 0; i < len(args); i++ {
		c := args[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == ';':
			args = args[:i]
		case c == ',':
			out = append(out, strings.TrimSpace(args[start:i]))
			start = i + 1
		}
	}
	if last := strings.TrimSpace(args[start:]); last != "" {
		out = append(out, last)
	}
	return out
}
