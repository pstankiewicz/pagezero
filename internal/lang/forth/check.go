package forth

import (
	"fmt"
	"sort"

	"pagezero/internal/lang/basic"
)

// Finding is a diagnostic; the type is the BASIC assistant's, so the editor
// and the Problems panel treat Forth findings alike.
type Finding = basic.Finding

// Limits of the checks.
const (
	MaxBytes    = 1 << 20
	MaxFindings = 500
)

// Message keys; the window translates them (fth_*). Each %s is one of the
// finding's Args in order.
var english = map[string]string{
	"fth_unclosed":   "%s is never closed: %s is missing",
	"fth_unexpected": "%s without %s",
	"fth_mismatch":   "%s ends the %s of line %s, but it needs %s",
	"fth_outside":    "%s works only inside a definition (control words are compile-time only in durexForth)",
	"fth_nested":     ": inside the definition of line %s",
	"fth_else_twice": "second else for the if of line %s",
	"fth_comment":    "the ( comment is never closed",
	"fth_string":     "the string is never closed (it must end on its line)",
	"fth_unknown":    "%s is not defined here; it may come from an include",
	"fth_self":       "%s is not found inside its own definition until ; (use recurse)",
	"fth_non_ascii":  "this character is not ASCII: it is written to the disk as ?",
	"fth_group":      "Forth",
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

type block struct {
	word string // what opened it: if else do begin while case of : code
	line int
	col  int
	end  int
}

// closers names what ends a block, for the messages.
var closers = map[string]string{
	"if": "then", "else": "then", "do": "loop", "?do": "loop", "begin": "until, again or repeat",
	"while": "repeat", "case": "endcase", "of": "endof", ":": ";", ":noname": ";", "code": "end-code", "defcode": "end-code",
}

// Check runs the light checks: a : without its ;, if/else/then, do/loop,
// begin/until/again/while/repeat and case/of/endof/endcase that do not
// match, control words outside a definition, an unterminated ( comment or
// string, and a word that is not defined (a warning: it may come from an
// include). It is linear in the size of the source.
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
	defined := map[string]bool{}
	var stack []block
	var pendingName string
	commentLine, commentCol := -1, 0
	skipNext := false // the word after postpone, ' and [']: not a block word
	inColon := func() bool {
		for _, b := range stack {
			if b.word == ":" || b.word == ":noname" {
				return true
			}
		}
		return false
	}
	inCode := func() bool { return len(stack) > 0 && (stack[0].word == "code" || stack[0].word == "defcode") }
	pop := func() block {
		b := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		return b
	}
	top := func() string {
		if len(stack) == 0 {
			return ""
		}
		return stack[len(stack)-1].word
	}
	unclosed := func(b block) {
		add(mk(b.line, b.col, max(b.end, b.col+1), basic.Error, "fth_unclosed", b.word, closers[b.word]))
	}
	// closing reports a closer whose opener is not at the top.
	closing := func(ln int, t Token, w string, want ...string) bool {
		tp := top()
		for _, x := range want {
			if tp == x {
				return true
			}
		}
		for _, b := range stack {
			for _, x := range want {
				if b.word == x {
					top := stack[len(stack)-1]
					add(mk(ln, t.Start, t.End, basic.Error, "fth_mismatch", w, top.word, fmt.Sprint(top.line+1), closers[top.word]))
					return false
				}
			}
		}
		add(mk(ln, t.Start, t.End, basic.Error, "fth_unexpected", w, want[0]))
		return false
	}
	Scan(src, func(ln int, text []byte, toks []Token) {
		for i := 0; i < len(text); i++ {
			if text[i] >= 0x80 {
				if text[i] == 0xC2 && i+1 < len(text) && text[i+1] == 0xA3 {
					i++
					continue
				}
				add(mk(ln, i, i+1, basic.Info, "fth_non_ascii"))
				break
			}
		}
		for ti, t := range toks {
			switch t.Kind {
			case KComment:
				if t.Open && commentLine < 0 {
					commentLine, commentCol = ln, t.Start
				} else if !t.Open && ti == 0 && commentLine >= 0 {
					commentLine = -1
				}
				continue
			case KString:
				if t.Open {
					add(mk(ln, t.Start, max(t.End, t.Start+1), basic.Error, "fth_string"))
				}
				continue
			case KName:
				pendingName = string(t.Text(text))
				if len(stack) > 0 && (top() == ":" || top() == "code" || top() == "defcode") {
					defined[lowerName(pendingName)] = top() != ":" // a colon word counts at ;
				} else {
					defined[lowerName(pendingName)] = true
				}
				if len(stack) > 0 && stack[len(stack)-1].end == 0 {
					stack[len(stack)-1].line, stack[len(stack)-1].col, stack[len(stack)-1].end = ln, t.Start, t.End
				}
				continue
			case KFile, KChar, KNumber:
				continue
			}
			w := Lower(text, t)
			if w == "" {
				continue
			}
			skip := skipNext
			skipNext = false
			switch w {
			case "postpone", "'", "[']":
				skipNext = true
			}
			if !skip && !inCode() {
				switch w {
				case ":", ":noname":
					if inColon() {
						for _, b := range stack {
							if b.word == ":" || b.word == ":noname" {
								add(mk(ln, t.Start, t.End, basic.Error, "fth_nested", fmt.Sprint(b.line+1)))
								break
							}
						}
					} else {
						stack = append(stack, block{word: w, line: ln, col: t.Start, end: t.End})
						if w == ":noname" {
							continue
						}
						// the name follows; the block's place moves to it
						stack[len(stack)-1].end = 0
						continue
					}
				case ";":
					if !inColon() {
						add(mk(ln, t.Start, t.End, basic.Error, "fth_unexpected", ";", ":"))
						continue
					}
					for top() != ":" && top() != ":noname" {
						unclosed(pop())
					}
					b := pop()
					if b.word == ":" && pendingName != "" {
						defined[lowerName(pendingName)] = true
					}
					continue
				case "code", "defcode":
					stack = append(stack, block{word: w, line: ln, col: t.Start, end: 0})
					continue
				case "if", "do", "?do", "begin", "case":
					if !inColon() {
						add(mk(ln, t.Start, t.End, basic.Error, "fth_outside", w))
					}
					stack = append(stack, block{word: w, line: ln, col: t.Start, end: t.End})
					continue
				case "then":
					if closing(ln, t, w, "if", "else") {
						pop()
					}
					continue
				case "else":
					if top() == "else" {
						add(mk(ln, t.Start, t.End, basic.Error, "fth_else_twice", fmt.Sprint(stack[len(stack)-1].line+1)))
					} else if closing(ln, t, w, "if") {
						b := pop()
						b.word = "else"
						stack = append(stack, b)
					}
					continue
				case "loop", "+loop":
					if closing(ln, t, w, "do", "?do") {
						pop()
					}
					continue
				case "until", "again":
					if closing(ln, t, w, "begin") {
						pop()
					}
					continue
				case "while":
					if closing(ln, t, w, "begin", "while") {
						b := pop()
						b.word = "while"
						stack = append(stack, b)
					}
					continue
				case "repeat":
					if closing(ln, t, w, "while") {
						pop()
					}
					continue
				case "of":
					if closing(ln, t, w, "case") {
						stack = append(stack, block{word: w, line: ln, col: t.Start, end: t.End})
					}
					continue
				case "endof":
					if closing(ln, t, w, "of") {
						pop()
					}
					continue
				case "endcase":
					if closing(ln, t, w, "case") {
						pop()
					}
					continue
				}
			}
			if inCode() && w == "end-code" {
				for len(stack) > 0 && !inCodeTop(top()) {
					unclosed(pop())
				}
				if len(stack) > 0 {
					pop()
				}
				continue
			}
			if !skip && inCode() {
				if Known(w) || defined[w] {
					continue
				}
			}
			if inCode() {
				continue // labels and operands of the assembler
			}
			if Known(w) || defined[w] || t.Kind != KWord {
				continue
			}
			if pendingName != "" && lowerName(pendingName) == w && inColon() {
				add(mk(ln, t.Start, t.End, basic.Warning, "fth_self", string(t.Text(text))))
				continue
			}
			add(mk(ln, t.Start, t.End, basic.Warning, "fth_unknown", string(t.Text(text))))
		}
	})
	for len(stack) > 0 {
		unclosed(pop())
	}
	if commentLine >= 0 {
		add(mk(commentLine, commentCol, commentCol+1, basic.Error, "fth_comment"))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		return out[i].Col < out[j].Col
	})
	return out
}

func inCodeTop(w string) bool { return w == "code" || w == "defcode" }

func lowerName(s string) string { return lower([]byte(s)) }
