package basic

import "fmt"

// Severity ranks a Diagnostic.
type Severity int

// Severities, from the most to the least serious.
const (
	Error Severity = iota
	Warning
	Info
)

func (s Severity) String() string {
	switch s {
	case Error:
		return "error"
	case Warning:
		return "warning"
	}
	return "info"
}

// Diagnostic codes. They are stable, so callers can map them to messages.
const (
	CodeLineNumber   = "line-number"  // number above 63999
	CodeOrder        = "order"        // number not above the previous one
	CodeDuplicate    = "duplicate"    // number used before
	CodeNoNumber     = "no-number"    // line without a number (petcat numbers it)
	CodeControlCode  = "control-code" // unknown {code}
	CodeUnterminated = "unterminated" // { without }
	CodeLongLine     = "long-line"    // more bytes than a BASIC line holds
	CodeScreenLine   = "screen-line"  // LIST shows more than the editor takes
	CodeNul          = "nul"          // NUL byte: petcat drops the rest of the line
	CodeProgramSize  = "program-size" // program does not fit in BASIC memory
	CodeRenumber     = "renumber"     // reference to a missing line
	CodeDialect      = "dialect"      // a #dialect directive that is unknown or in the wrong place
)

// Diagnostic is a problem found in BASIC source. Line and Col are 0-based
// and count bytes; End is the column after the last byte of the problem.
type Diagnostic struct {
	Line, Col, End int
	Severity       Severity
	Code           string
	Message        string
}

func (d Diagnostic) String() string {
	return fmt.Sprintf("%d:%d: %s: %s", d.Line+1, d.Col+1, d.Severity, d.Message)
}

// HasErrors reports whether any diagnostic is an Error.
func HasErrors(ds []Diagnostic) bool {
	for _, d := range ds {
		if d.Severity == Error {
			return true
		}
	}
	return false
}

// directiveDiags reports what is wrong with a #dialect directive.
func directiveDiags(dir Directive) []Diagnostic {
	switch {
	case dir.Name == "":
		return []Diagnostic{{Line: dir.Line, Col: dir.Col, End: dir.End, Severity: Error, Code: CodeDialect,
			Message: "#dialect needs a name: v2, simons, tsb or tsbneo"}}
	case dir.Dialect == nil:
		return []Diagnostic{{Line: dir.Line, Col: dir.Col, End: dir.End, Severity: Error, Code: CodeDialect,
			Message: fmt.Sprintf("unknown dialect %q: use v2, simons, tsb or tsbneo", dir.Name)}}
	case !dir.Effect:
		return []Diagnostic{{Line: dir.Line, Col: dir.Col, End: dir.End, Severity: Warning, Code: CodeDialect,
			Message: "#dialect is ignored here: only the first one, before the first program line, counts"}}
	}
	return nil
}
