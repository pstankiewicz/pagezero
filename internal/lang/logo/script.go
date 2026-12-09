package logo

import "strings"

// Script turns Logo sources into the lines typed at the Logo prompt. Logo's
// editor cannot be left from the keyboard feed (Ctrl-C and RUN/STOP are
// control codes the feed refuses), so each "TO name :a :b ... END" becomes
//
//	DEFINE "NAME [[:A :B] [line 1] [line 2]]
//
// (the reference guide's DEFINE: one list per procedure line, the first the
// inputs). Other lines are typed as they are. Comments, blank lines and END
// are dropped, everything is upper case (the keyboard feed has no lower case
// Logo accepts). A line longer than MaxLine, a line whose brackets do not
// close and a TO without END are reported in Problems; the line is skipped.
func Script(srcs [][]byte) (lines []string, problems []string) {
	for _, src := range srcs {
		var name string
		var in []string
		var body []string
		inProc := false
		flush := func() {
			if !inProc {
				return
			}
			l := "DEFINE \"" + name + " [[" + strings.Join(in, " ") + "]"
			for _, b := range body {
				l += " [" + b + "]"
			}
			l += "]"
			if len(l) > MaxLine {
				problems = append(problems, "procedure "+name+": the DEFINE line is "+itoa(len(l))+" characters, Logo takes "+itoa(MaxLine))
			} else {
				lines = append(lines, l)
			}
			inProc = false
		}
		Scan(src, func(ln int, text []byte, toks []Token) {
			code := text
			if len(toks) > 0 && toks[len(toks)-1].Kind == KComment {
				code = text[:toks[len(toks)-1].Start]
			}
			s := strings.ToUpper(strings.Join(strings.Fields(sanitize(code)), " "))
			if s == "" {
				return
			}
			if !balanced(s) {
				problems = append(problems, "line "+itoa(ln+1)+": brackets do not close on the line")
				return
			}
			switch {
			case len(toks) > 1 && toks[0].Kind == KWord && Lower(text, toks[0]) == "to" && toks[1].Kind == KName:
				flush()
				inProc, name, in, body = true, strings.ToUpper(string(toks[1].Text(text))), nil, nil
				for _, t := range toks[2:] {
					if t.Kind == KVar {
						in = append(in, strings.ToUpper(string(t.Text(text))))
					}
				}
			case len(toks) == 1 && toks[0].Kind == KWord && Lower(text, toks[0]) == "end":
				flush()
			case inProc:
				body = append(body, s)
			default:
				if len(s) > MaxLine {
					problems = append(problems, "line "+itoa(ln+1)+": "+itoa(len(s))+" characters, Logo takes "+itoa(MaxLine))
					return
				}
				lines = append(lines, s)
			}
		})
		flush()
	}
	return lines, problems
}

// sanitize replaces everything but printable ASCII with a space or ?.
func sanitize(b []byte) string {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case c == '\t' || c < 0x20 || c == 0x7F:
			out = append(out, ' ')
		case c >= 0x80:
			for i+1 < len(b) && b[i+1]&0xC0 == 0x80 {
				i++
			}
			out = append(out, '?')
		default:
			out = append(out, c)
		}
	}
	return string(out)
}

func balanced(s string) bool {
	d := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '[':
			d++
		case ']':
			d--
			if d < 0 {
				return false
			}
		}
	}
	return d == 0
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for ; n > 0; n /= 10 {
		i--
		b[i] = byte('0' + n%10)
	}
	return string(b[i:])
}
