package logo

import (
	"fmt"
	"sort"
	"strings"

	"pagezero/internal/lang/basic"
)

// Finding is a diagnostic; the type is the BASIC assistant's, so the editor
// and the Problems panel treat Logo findings alike.
type Finding = basic.Finding

// Limits of the checks.
const (
	MaxBytes    = 1 << 20
	MaxFindings = 500
	// MaxLine is the longest command line Logo takes at its prompt.
	MaxLine = 255
)

// Message keys; the window translates them (lgo_*). Each %s is one of the
// finding's Args in order.
var english = map[string]string{
	"lgo_no_end":        "TO %s has no END before the next TO or the end of the file",
	"lgo_end_alone":     "END without TO",
	"lgo_to_nested":     "TO inside the procedure of line %s",
	"lgo_bracket_open":  "[ is not closed on its line (every line is typed into Logo on its own)",
	"lgo_bracket_close": "] without [",
	"lgo_unknown":       "%s is not a Logo primitive or a procedure of this file; it may come from a file you READ",
	"lgo_long":          "this line is %s characters; Logo takes %s at most",
	"lgo_non_ascii":     "this character is not ASCII: it is typed as ?",
	"lgo_group":         "Logo",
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

// control words after which the lists on the line hold commands.
var controlWords = map[string]bool{"repeat": true, "run": true, "if": true, "else": true, "iftrue": true, "ift": true, "iffalse": true, "iff": true}

// Check runs the light checks: a TO without its END, END without TO,
// brackets that do not close on their line, lines too long for Logo's
// prompt and words that are neither primitives nor procedures of the file
// (a warning: they may come from a file the program READs). It is linear in
// the size of the source.
func Check(src []byte) []Finding {
	if len(src) > MaxBytes {
		return nil
	}
	defs := Definitions(src)
	defined := map[string]bool{}
	for _, d := range defs {
		if d.Kind == "proc" {
			defined[strings.ToLower(d.Name)] = true
		}
	}
	var out []Finding
	add := func(f Finding) {
		if len(out) < MaxFindings {
			out = append(out, f)
		}
	}
	openLine, openCol, openEnd, openName := -1, 0, 0, ""
	Scan(src, func(ln int, text []byte, toks []Token) {
		if len(text) > MaxLine {
			add(mk(ln, MaxLine, len(text), basic.Warning, "lgo_long", fmt.Sprint(len(text)), fmt.Sprint(MaxLine)))
		}
		for i := 0; i < len(text); i++ {
			if text[i] >= 0x80 {
				add(mk(ln, i, i+1, basic.Info, "lgo_non_ascii"))
				break
			}
		}
		depth := 0
		var code []bool // per open [: holds commands
		ctl := map[int]bool{}
		var stack []int
		for ti, t := range toks {
			switch t.Kind {
			case KOpen:
				stack = append(stack, t.Start)
				code = append(code, ctl[depth])
				depth++
			case KClose:
				if depth == 0 {
					add(mk(ln, t.Start, t.End, basic.Error, "lgo_bracket_close"))
					continue
				}
				depth--
				stack = stack[:len(stack)-1]
				code = code[:len(code)-1]
			case KWord:
				w := Lower(text, t)
				if w == "" {
					continue
				}
				switch {
				case w == "to" && ti == 0:
					if openLine >= 0 {
						add(mk(openLine, openCol, openEnd, basic.Error, "lgo_no_end", openName))
					}
					openLine, openCol, openEnd = ln, t.Start, t.End
					openName = ""
					if ti+1 < len(toks) && toks[ti+1].Kind == KName {
						openName = string(toks[ti+1].Text(text))
					}
				case w == "end" && ti == 0:
					if openLine < 0 {
						add(mk(ln, t.Start, t.End, basic.Error, "lgo_end_alone"))
					}
					openLine = -1
				default:
					if controlWords[w] {
						ctl[depth] = true
					}
					inData := depth > 0 && !code[len(code)-1]
					if !inData && !Known(w) && !defined[w] {
						add(mk(ln, t.Start, t.End, basic.Warning, "lgo_unknown", string(t.Text(text))))
					}
				}
			}
		}
		for _, c := range stack {
			add(mk(ln, c, c+1, basic.Error, "lgo_bracket_open"))
		}
	})
	if openLine >= 0 {
		add(mk(openLine, openCol, openEnd, basic.Warning, "lgo_no_end", openName))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		return out[i].Col < out[j].Col
	})
	return out
}
