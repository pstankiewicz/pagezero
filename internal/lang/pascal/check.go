package pascal

import (
	"fmt"
	"sort"
	"strconv"

	"pagezero/internal/lang/basic"
)

// Finding is a diagnostic; the type is the BASIC assistant's, so the editor
// and the Problems panel treat Pascal findings alike.
type Finding = basic.Finding

// Limits of the checks.
const (
	MaxBytes    = 1 << 20
	MaxFindings = 500
	// MaxLineNumber is the largest line number of a BASIC program.
	MaxLineNumber = 63999
)

// Message keys; the window translates them (pas_*). Each %s is one of the
// finding's Args in order.
var english = map[string]string{
	"pas_unclosed":   "%s is never closed: %s is missing",
	"pas_unexpected": "%s without %s",
	"pas_mismatch":   "%s ends the %s of line %s, but it needs %s",
	"pas_comment":    "the comment that starts here is never closed",
	"pas_string":     "the string is never closed (it must end on its line)",
	"pas_no_header":  "no PROGRAM line; Oxford Pascal and Pascal 64 accept that, standard Pascal does not",
	"pas_non_ascii":  "this character is not ASCII: it is written to the disk as ?",
	"pas_number_max": "line number %s is over 63999",
	"pas_number_ord": "line number %s does not follow the one before it",
	"pas_brace":      "Oxford Pascal has only (* *) comments; { } is not a comment there",
	"pas_untypable":  "this character is not on the C64 keyboard: the program cannot be typed into the emulator",
}

// Keys lists the message keys, sorted (for the tests of the locales).
func Keys() []string {
	out := make([]string, 0, len(english))
	for k := range english {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// MessageText returns the English text of a key.
func MessageText(key string, args ...string) string {
	vals := make([]any, len(args))
	for i, a := range args {
		vals[i] = a
	}
	return fmt.Sprintf(english[key], vals...)
}

func mk(line, col, end int, sev basic.Severity, key string, args ...string) Finding {
	return Finding{
		Diagnostic: basic.Diagnostic{Line: line, Col: col, End: end, Severity: sev, Code: key,
			Message: MessageText(key, args...), Key: key, Args: args},
		Addr: -1,
	}
}

type open struct {
	word     string // begin, case, record or repeat
	line     int
	col, end int
}

func closerOf(w string) string {
	if w == "repeat" {
		return "UNTIL"
	}
	return "END"
}

func upperOf(w string) string {
	b := []byte(w)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 'a' + 'A'
		}
	}
	return string(b)
}

// Check runs the light checks with no dialect.
func Check(src []byte) []Finding { return CheckDialect(src, "") }

// CheckDialect runs the light checks: a BEGIN, CASE, RECORD or REPEAT that is
// never closed, an END or UNTIL without its opener or with another one's, a
// comment or string that is never closed, a file without a PROGRAM line
// (Info: both dialects allow it), a character that is not ASCII, the line
// numbers of a Pascal 64 source (over 63999, out of order), and for
// dialect "oxford" the { } comment it does not have and the characters that
// cannot be typed on a C64. It is linear in the size of the source.
func CheckDialect(src []byte, dialect string) []Finding {
	if len(src) > MaxBytes {
		return nil
	}
	var out []Finding
	add := func(f Finding) {
		if len(out) < MaxFindings {
			out = append(out, f)
		}
	}
	toks, openLine, openCol := Flatten(src)
	if openLine >= 0 {
		add(mk(openLine, openCol, openCol+2, basic.Error, "pas_comment"))
	}
	var stack []open
	hasProgram := false
	last := -1
	for _, t := range toks {
		switch t.Kind {
		case KString:
			if t.Open {
				add(mk(t.Line, t.Col, t.End, basic.Error, "pas_string"))
			}
		case KLineNo:
			n, err := strconv.Atoi(t.Text)
			switch {
			case err != nil || n > MaxLineNumber:
				add(mk(t.Line, t.Col, t.End, basic.Error, "pas_number_max", t.Text))
			case n <= last:
				add(mk(t.Line, t.Col, t.End, basic.Warning, "pas_number_ord", t.Text))
			default:
				last = n
			}
		case KWord:
			switch t.Word {
			case "program":
				hasProgram = true
			case "begin", "record", "repeat":
				stack = append(stack, open{t.Word, t.Line, t.Col, t.End})
			case "case":
				if n := len(stack); n > 0 && stack[n-1].word == "record" {
					break // the variant part of a record shares its END
				}
				stack = append(stack, open{t.Word, t.Line, t.Col, t.End})
			case "end", "until":
				need := "repeat"
				if t.Word == "end" {
					need = ""
				}
				n := len(stack)
				switch {
				case n == 0:
					opener := "BEGIN"
					if need != "" {
						opener = "REPEAT"
					}
					add(mk(t.Line, t.Col, t.End, basic.Error, "pas_unexpected", upperOf(t.Word), opener))
				case (stack[n-1].word == "repeat") == (need == "repeat"):
					stack = stack[:n-1]
				default:
					top := stack[n-1]
					add(mk(t.Line, t.Col, t.End, basic.Error, "pas_mismatch", upperOf(t.Word), upperOf(top.word), strconv.Itoa(top.line+1), closerOf(top.word)))
					stack = stack[:n-1]
				}
			}
		}
	}
	for _, o := range stack {
		add(mk(o.line, o.col, max(o.end, o.col+1), basic.Error, "pas_unclosed", upperOf(o.word), closerOf(o.word)))
	}
	if len(toks) > 0 && !hasProgram {
		add(mk(toks[0].Line, toks[0].Col, toks[0].End, basic.Info, "pas_no_header"))
	}
	charChecks(src, dialect, add)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		return out[i].Col < out[j].Col
	})
	return out
}

// charChecks looks at the bytes of the source line by line: non-ASCII
// characters (one finding per line), and for Oxford Pascal the braces and
// the characters a C64 keyboard has no key for. Text inside comments is
// skipped for the keyboard check only when it is plain (a comment is typed
// too, so it counts).
func charChecks(src []byte, dialect string, add func(Finding)) {
	Scan(src, func(ln int, text []byte, toks []Token, _ uint8) {
		for i := 0; i < len(text) && i < maxLine; i++ {
			if text[i] >= 0x80 {
				add(mk(ln, i, i+1, basic.Warning, "pas_non_ascii"))
				break
			}
		}
		if dialect != Oxford {
			return
		}
		for _, t := range toks {
			if t.Kind == KComment && text[t.Start] == '{' {
				add(mk(ln, t.Start, t.Start+1, basic.Warning, "pas_brace"))
			}
		}
		for i := 0; i < len(text) && i < maxLine; i++ {
			if Untypable(text[i]) {
				add(mk(ln, i, i+1, basic.Warning, "pas_untypable"))
				break
			}
		}
	})
}

// Untypable says a byte has no key on a C64: braces, bar, tilde, backtick.
// (The backslash is the Oxford Pascal escape of a hex character constant and
// is typed as the pound key's code; it is not checked.)
func Untypable(c byte) bool { return c == '{' || c == '}' || c == '|' || c == '~' || c == '`' }
