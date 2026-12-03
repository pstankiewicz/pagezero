// Package syntaxtest helps testing lexers.
package syntaxtest

import (
	"strings"

	"pagezero/internal/syntax"
)

var names = [...]string{
	syntax.Plain: "", syntax.Keyword: "kw", syntax.Opcode: "op",
	syntax.Directive: "dir", syntax.Label: "lbl", syntax.Number: "num",
	syntax.String: "str", syntax.ControlCode: "ctl", syntax.Comment: "rem",
	syntax.Operator: "opr", syntax.LineNumber: "ln", syntax.Data: "data",
	syntax.Error: "err",
}

// Bad is what Render returns for tokens that are out of order, overlap or
// leave the line.
const Bad = "BAD TOKENS"

// Render shows the tokens of one line as "kind[text] …", skipping Plain
// tokens and the gaps between tokens. It returns Bad when the tokens are
// not in order, overlap or leave the line.
func Render(line string, toks []syntax.Token) string {
	var sb strings.Builder
	prev := 0
	for _, t := range toks {
		if t.Start < prev || t.End < t.Start || t.End > len(line) {
			return Bad
		}
		prev = t.End
		if t.Kind == syntax.Plain {
			continue
		}
		if sb.Len() > 0 {
			sb.WriteByte(' ')
		}
		sb.WriteString(names[t.Kind])
		sb.WriteByte('[')
		sb.WriteString(line[t.Start:t.End])
		sb.WriteByte(']')
	}
	return sb.String()
}
