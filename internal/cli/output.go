package cli

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"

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
		file := oneLine(d.File, 300)
		msg := oneLine(d.Message, maxMessage)
		if file == "" && d.Where != "" {
			// A file outside the project: name it in the message.
			msg = oneLine(d.Where, 300) + ": " + msg
		}
		out = append(out, Problem{File: file, Line: d.Line, Col: d.Col, Severity: d.Severity.String(), Message: msg, Tool: oneLine(d.Tool, 100)})
	}
	return out
}

// problems is problemsOf with the messages PageZero words itself (a missing
// tool) in the language of the settings.
func (c *cmd) problems(ds []toolchain.Diagnostic) []Problem {
	out := problemsOf(ds)
	for i, d := range ds {
		if t := c.keyedText(d.Key, d.Arg); t != "" && i < len(out) {
			if d.File == "" && d.Where != "" {
				t = oneLine(d.Where, 300) + ": " + t
			}
			out[i].Message = t
		}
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
		// Errors go to stderr, so a script that keeps only stdout still
		// sees the results and the terminal still shows the reason.
		if p.Severity == "error" {
			c.err("%s\n", p)
		} else {
			c.out("%s\n", p)
		}
	}
}

// capProblems bounds a list for the JSON output. Errors come first when the
// list is cut, so warnings never push an error out.
func capProblems(ps []Problem) []Problem {
	if ps == nil {
		return []Problem{}
	}
	if len(ps) <= maxProblems {
		return ps
	}
	out := make([]Problem, 0, maxProblems)
	for _, p := range ps {
		if p.Severity == "error" && len(out) < maxProblems {
			out = append(out, p)
		}
	}
	for _, p := range ps {
		if p.Severity != "error" && len(out) < maxProblems {
			out = append(out, p)
		}
	}
	return out
}

// printJSON writes one JSON document and a line break.
func (c *cmd) printJSON(doc any) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // "File > Trust" stays readable
	if err := enc.Encode(doc); err != nil {
		// Cannot happen with these types; keep the output valid anyway.
		buf.Reset()
		buf.WriteString(`{"ok":false,"error":"internal error"}` + "\n")
	}
	c.out("%s", buf.Bytes())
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

// MiddleEllipsis shortens a path longer than max bytes by cutting out its
// middle, so the start and the last folders stay visible.
func MiddleEllipsis(s string, max int) string {
	if len(s) <= max || max < 12 {
		return s
	}
	head := max / 4
	tail := max - head - 3
	for head > 0 && !utf8.RuneStart(s[head]) {
		head--
	}
	cut := len(s) - tail
	for cut < len(s) && !utf8.RuneStart(s[cut]) {
		cut++
	}
	// Start the tail at a folder boundary when one is near, so the last
	// folder is whole.
	if i := strings.IndexAny(s[cut:], `/\`); i > 0 && i < tail/2 {
		cut += i
	}
	return s[:head] + "..." + s[cut:]
}
