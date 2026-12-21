package foreignproj

import (
	"fmt"
	"strings"

	"pagezero/internal/lang/basic"
)

// maxMacroCount is the highest repeat count C64 Studio accepts.
const maxMacroCount = 999

// ConvertBASIC turns a C64 Studio or CBM prg Studio BASIC source into
// PageZero (petcat) text: {CLR}, {RVS ON}, {3 DOWN} ... inside strings become
// the escapes of the BASIC tokenizer ({clr}, {rvon}, {3 down}, {$xx}), lines
// starting with '#' become ';' comments, and capital letters become lower
// case (C64 Studio capitals are the C64's normal letters, which petcat
// writes as lower case). The scan is one pass over the text.
func ConvertBASIC(src []byte) ([]byte, []string) {
	out, ms := convertBASIC(src)
	warns := make([]string, len(ms))
	for i, m := range ms {
		warns[i] = m.String()
	}
	return out, warns
}

// convertBASIC is ConvertBASIC with its warnings as translatable notes.
func convertBASIC(src []byte) ([]byte, []Msg) {
	var warns []Msg
	unknown, outside, meta := 0, 0, 0
	var out strings.Builder
	text := strings.ReplaceAll(string(src), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	for li, line := range lines {
		if strings.HasPrefix(line, "#") {
			rest := strings.TrimSpace(line[1:])
			if w := firstWord(rest); w == "include" || w == "data" || w == "sprite" || w == "chardata" || w == "bin" || w == "binary" {
				meta++
			}
			out.WriteString(";" + line[1:])
		} else {
			quote := false
			for i := 0; i < len(line); i++ {
				c := line[i]
				switch {
				case c == '"':
					quote = !quote
					out.WriteByte(c)
				case c == '{':
					end := strings.IndexByte(line[i:], '}')
					if end < 0 || !quote {
						if !quote && end >= 0 {
							outside++
						}
						out.WriteByte(c)
						continue
					}
					conv, ok := macroToEscape(line[i+1 : i+end])
					if !ok {
						unknown++
						out.WriteString(line[i : i+end+1])
					} else {
						out.WriteString(conv)
					}
					i += end
				case c >= 'A' && c <= 'Z':
					out.WriteByte(c + 0x20)
				default:
					out.WriteByte(c)
				}
			}
		}
		if li < len(lines)-1 {
			out.WriteByte('\n')
		}
	}
	if unknown > 0 {
		warns = append(warns, msg("import_n_basic_unknown", "%d macros are not known to PageZero and were left as they are; the BASIC build will report them", unknown))
	}
	if outside > 0 {
		warns = append(warns, msg("import_n_basic_outside", "%d {macros} outside of strings were left as they are", outside))
	}
	if meta > 0 {
		warns = append(warns, msg("import_n_basic_meta", "%d C64 Studio meta lines (#include, #data ...) became comments and do nothing", meta))
	}
	return []byte(out.String()), warns
}

func firstWord(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' {
			return strings.ToLower(s[:i])
		}
	}
	return strings.ToLower(s)
}

// macroToEscape converts the text between { and } of a C64 Studio macro.
func macroToEscape(inner string) (string, bool) {
	name, count, ok := splitCount(strings.ToUpper(inner))
	if !ok {
		return "", false
	}
	var b byte
	switch {
	case name == "":
		// a plain number: the PETSCII byte, with C64 Studio's mapping
		b = byte(count)
		switch {
		case b >= 96 && b <= 127:
			b += 96
		case b >= 224 && b <= 254:
			b -= 64
		case b == 255:
			b = 126
		}
		count = 1
	case name == "SPACE" || name == "SPACES":
		return strings.Repeat(" ", count), true
	default:
		v, found := c64sMacros[name]
		if !found {
			v, found = c64sAliases[name]
		}
		if !found {
			return "", false
		}
		b = v
	}
	n := ""
	if nm, ok := basic.ControlName(b); ok {
		n = nm
	} else {
		n = fmt.Sprintf("$%02x", b)
	}
	if count > 1 {
		return fmt.Sprintf("{%d %s}", count, n), true
	}
	return "{" + n + "}", true
}

// splitCount separates the repeat count: "4DOWN", "4 DOWN" or "DOWN*4"
// (C64 Studio, DetermineMacroCount). A bare number gives an empty name.
func splitCount(m string) (string, int, bool) {
	if m == "" {
		return "", 0, false
	}
	count := 1
	if m[0] < '0' || m[0] > '9' {
		if star := strings.IndexByte(m, '*'); star >= 0 {
			n, ok := atoi(m[star+1:])
			if !ok || n < 0 || n > maxMacroCount {
				return "", 0, false
			}
			return m[:star], n, true
		}
		return m, 1, true
	}
	i := 0
	for i < len(m) && m[i] >= '0' && m[i] <= '9' {
		i++
	}
	n, ok := atoi(m[:i])
	if !ok {
		return "", 0, false
	}
	count = n
	if i == len(m) {
		return "", count, count <= 255
	}
	if count < 0 || count > maxMacroCount {
		return "", 0, false
	}
	return strings.TrimLeft(m[i:], " "), count, true
}

func atoi(s string) (int, bool) {
	if s == "" || len(s) > 6 {
		return 0, false
	}
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		n = n*10 + int(s[i]-'0')
	}
	return n, true
}

// c64sAliases are the long names of keys that C64 Studio shows in its
// editor and that people type: not in its macro list, taken by their
// meaning.
var c64sAliases = map[string]byte{
	"RVS ON": 18, "RVS OFF": 146, "REVERSE OFF": 146,
	"CURSOR DOWN": 17, "CUR DOWN": 17, "CURSOR UP": 145, "CUR UP": 145,
	"CURSOR LEFT": 157, "CUR LEFT": 157, "CURSOR RIGHT": 29, "CUR RIGHT": 29,
	"RET": 13, "WHI": 5, "LRD": 150, "GR1": 151, "GR2": 152, "GR3": 155,
	"LGR": 153, "LBL": 154, "CLEAR SCREEN": 147,
}
