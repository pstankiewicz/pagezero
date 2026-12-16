package cli

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"pagezero/internal/toolchain"
)

// maxProblems bounds the problems one command prints: a tool that prints
// thousands of messages must not flood a log. The counts still include all.
const maxProblems = 1000

// maxMessage bounds one message, in bytes.
const maxMessage = 1000

// Problem is one message about a file, in the form both outputs use.
type Problem struct {
	// File is relative to the project, with forward slashes; empty when the
	// message has no place.
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Col      int    `json:"col,omitempty"`
	Severity string `json:"severity"` // "error", "warning" or "info"
	Message  string `json:"message"`
	Tool     string `json:"tool,omitempty"`
}

// problemsOf converts the diagnostics of a tool.
func problemsOf(ds []toolchain.Diagnostic) []Problem {
	out := make([]Problem, 0, len(ds))
	for _, d := range ds {
		file := d.File
		msg := oneLine(d.Message, maxMessage)
		if file == "" && d.Where != "" {
			// A file outside the project: name it in the message.
			msg = oneLine(d.Where, 300) + ": " + msg
		}
		out = append(out, Problem{File: file, Line: d.Line, Col: d.Col, Severity: d.Severity.String(), Message: msg, Tool: d.Tool})
	}
	return out
}

// String is the text form: file:line:col: severity: message. A part that is
// unknown is left out.
func (p Problem) String() string {
	var b strings.Builder
	if p.File != "" {
		b.WriteString(p.File)
		if p.Line > 0 {
			b.WriteString(":" + strconv.Itoa(p.Line))
			if p.Col > 0 {
				b.WriteString(":" + strconv.Itoa(p.Col))
			}
		}
		b.WriteString(": ")
	}
	b.WriteString(p.Severity + ": " + p.Message)
	return b.String()
}

// printProblems writes the problems in text form, at most maxProblems.
func (c *cmd) printProblems(ps []Problem) {
	for i, p := range ps {
		if i == maxProblems {
			c.out("... and %d more\n", len(ps)-i)
			break
		}
		c.out("%s\n", p)
	}
}

// capProblems bounds a list for the JSON output.
func capProblems(ps []Problem) []Problem {
	if ps == nil {
		return []Problem{}
	}
	if len(ps) > maxProblems {
		return ps[:maxProblems]
	}
	return ps
}

// printJSON writes one JSON document and a line break.
func (c *cmd) printJSON(doc any) {
	b, err := json.Marshal(doc)
	if err != nil {
		// Cannot happen with these types; keep the output valid anyway.
		b = []byte(`{"ok":false,"error":"internal error"}`)
	}
	c.out("%s\n", b)
}

// count returns the numbers of errors and warnings.
func count(ps []Problem) (errs, warns int) {
	for _, p := range ps {
		switch p.Severity {
		case "error":
			errs++
		case "warning":
			warns++
		}
	}
	return errs, warns
}

// plural writes "1 error", "2 errors".
func plural(n int, one string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %ss", n, one)
}
