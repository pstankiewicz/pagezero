package comal

import (
	"fmt"
	"sort"
	"strconv"

	"pagezero/internal/lang/basic"
)

// Finding is a diagnostic; the type is the BASIC assistant's, so the editor
// and the Problems panel treat COMAL findings alike.
type Finding = basic.Finding

// Limits of the checks.
const (
	MaxBytes    = 1 << 20
	MaxFindings = 500
	// MaxLineNumber is the largest line number of the interpreter.
	MaxLineNumber = 9999
)

// Message keys; the window translates them (cml_*). Each %s is one of the
// finding's Args in order.
var english = map[string]string{
	"cml_unclosed":   "%s is never closed: %s is missing",
	"cml_unexpected": "%s without %s",
	"cml_mismatch":   "%s ends the %s of line %s, but it needs %s",
	"cml_stray":      "%s outside %s",
	"cml_else_twice": "second ELSE for the IF of line %s",
	"cml_exit":       "EXIT works only inside LOOP",
	"cml_return":     "RETURN works only inside FUNC",
	"cml_string":     "the string is never closed (it must end on its line)",
	"cml_non_ascii":  "this character is not ASCII: it is written to the disk as ?",
	"cml_mixed":      "this line has no line number, the others have: it gets the next one",
	"cml_number_max": "line number %s is over 9999",
	"cml_number_ord": "line number %s does not follow the one before it",
	"cml_group":      "COMAL",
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
	b        Block
	line     int
	col, end int
	elseSeen bool
}

// Check runs the light checks: a block that is not closed, a closer without
// its opener or with another one's, ELIF, ELSE, WHEN, OTHERWISE and HANDLER
// outside their block, EXIT outside LOOP, RETURN outside FUNC, a string that
// is never closed, a character that is not ASCII, and the line numbers of a
// numbered source (over 9999, out of order, or missing on some lines). It is
// linear in the size of the source.
func Check(src []byte) []Finding {
	if len(src) > MaxBytes {
		return nil
	}
	var out []Finding
	add := func(f Finding) {
		if len(out) < MaxFindings {
			out = append(out, f)
		}
	}
	var stack []open
	inside := func(b Block) bool {
		for _, o := range stack {
			if o.b == b {
				return true
			}
		}
		return false
	}
	last := -1 // the last line number
	numbered, plain := 0, 0
	Scan(src, func(ln int, text []byte, toks []Token) {
		if len(toks) == 0 {
			return
		}
		// A line with a line number but nothing else is blank; the other
		// lines are counted for the mix of numbered and plain lines.
		if toks[0].Kind == KLineNo {
			numbered++
			n, err := strconv.Atoi(string(toks[0].Text(text)))
			switch {
			case err != nil || n > MaxLineNumber:
				add(mk(ln, toks[0].Start, toks[0].End, basic.Error, "cml_number_max", string(toks[0].Text(text))))
			case n <= last:
				add(mk(ln, toks[0].Start, toks[0].End, basic.Warning, "cml_number_ord", string(toks[0].Text(text))))
			default:
				last = n
			}
		} else if toks[0].Kind != KComment {
			plain++
			if numbered > 0 {
				add(mk(ln, toks[0].Start, toks[0].End, basic.Warning, "cml_mixed"))
			}
		}
		for _, t := range toks {
			if t.Kind == KString && t.Open {
				add(mk(ln, t.Start, t.End, basic.Error, "cml_string"))
			}
		}
		for i := 0; i < len(text) && i < maxLine; i++ {
			if text[i] >= 0x80 {
				add(mk(ln, i, i+1, basic.Warning, "cml_non_ascii"))
				break
			}
		}
		li := Classify(text, toks)
		first := li.First
		switch {
		case li.Close != BNone:
			w := li.Close.Closer()
			var top *open
			if len(stack) > 0 {
				top = &stack[len(stack)-1]
			}
			switch {
			case top != nil && top.b == li.Close:
				stack = stack[:len(stack)-1]
			case inside(li.Close):
				add(mk(ln, first.Start, first.End, basic.Error, "cml_mismatch", w, top.b.Opener(), strconv.Itoa(top.line+1), top.b.Closer()))
				stack = stack[:len(stack)-1]
			default:
				add(mk(ln, first.Start, first.End, basic.Error, "cml_unexpected", w, li.Close.Opener()))
			}
		case li.Open != BNone:
			stack = append(stack, open{b: li.Open, line: ln, col: first.Start, end: first.End})
		case li.Mid != "":
			var need Block
			switch li.Mid {
			case "elif", "else":
				need = BIf
			case "when", "otherwise":
				need = BCase
			case "handler":
				need = BTrap
			}
			if len(stack) == 0 || stack[len(stack)-1].b != need {
				add(mk(ln, first.Start, first.End, basic.Error, "cml_stray", upper(li.Mid), need.Opener()))
			} else if li.Mid == "else" {
				if stack[len(stack)-1].elseSeen {
					add(mk(ln, first.Start, first.End, basic.Error, "cml_else_twice", strconv.Itoa(stack[len(stack)-1].line+1)))
				}
				stack[len(stack)-1].elseSeen = true
			}
		}
		for _, t := range toks {
			if t.Kind != KWord {
				continue
			}
			switch Lower(text, t) {
			case "exit":
				if !inside(BLoop) {
					add(mk(ln, t.Start, t.End, basic.Warning, "cml_exit"))
				}
			case "return":
				if !inside(BFunc) {
					add(mk(ln, t.Start, t.End, basic.Warning, "cml_return"))
				}
			}
		}
	})
	for _, o := range stack {
		add(mk(o.line, o.col, max(o.end, o.col+1), basic.Error, "cml_unclosed", o.b.Opener(), o.b.Closer()))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		return out[i].Col < out[j].Col
	})
	return out
}

func upper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 'a' + 'A'
		}
	}
	return string(b)
}
