package basic

import "fmt"

// english holds the text of every diagnostic PageZero reports itself, by the
// message key the UI translates (see Diagnostic.Key). Each %s is one of the
// diagnostic's Args, in order. The text is the fallback for callers that have
// no translation (tests, the command line).
var english = map[string]string{
	"bas_no_line":      "there is no line %s",
	"bas_same_var":     "%s and %s are the same %s %s: BASIC V2 only tells names apart by their first two letters",
	"bas_keyword_name": "%s reads as %s: BASIC V2 finds keywords inside names; rename it or put spaces in",
	"bas_capitals":     "%s is in capitals: in petcat's text form capitals are shifted characters, not a keyword; write %s",
	"bas_dialect_word": "%s is a word of Simons' BASIC or TSB, not of BASIC V2: add #dialect simons (or tsb), or use a .sbs or .tsb file",
	"bas_no_number":    "line without a number, numbered %s",
	"bas_program_size": "program ends at $%s, above BASIC memory ($%s)",
	"bas_line_high":    "line number %s is above %s",
	"bas_line_dup":     "line %s again (first on line %s)",
	"bas_line_order":   "line %s after line %s: numbers must go up",
	"bas_long_line":    "%s bytes tokenized: a BASIC line holds at most %s",
	"bas_screen_line":  "LIST shows %s characters: it runs, but the C64 screen editor takes %s",
	"bas_nul":          "NUL byte: the rest of the line is dropped, as petcat does",
	"bas_unterminated": "{ without }: control codes end with }",
	"bas_cc_unknown":   "unknown control code {%s}",
	"bas_cc_repeat":    "repeat count out of range {%s}",
	"bas_cc_zero":      "{%s} is a zero byte, which would end the BASIC line",
	"bas_dir_name":     "#dialect needs a name: v2, simons, tsb or tsbneo",
	"bas_dir_unknown":  "unknown dialect %q: use v2, simons, tsb or tsbneo",
	"bas_dir_ignored":  "#dialect is ignored here: only the first one, before the first program line, counts",
}

// MessageText returns the English text of a message key with its arguments.
func MessageText(key string, args ...string) string {
	vals := make([]any, len(args))
	for i, a := range args {
		vals[i] = a
	}
	return fmt.Sprintf(english[key], vals...)
}

// newDiag builds a diagnostic from a message key and its arguments.
func newDiag(line, col, end int, sev Severity, code, key string, args ...string) Diagnostic {
	return Diagnostic{Line: line, Col: col, End: end, Severity: sev, Code: code,
		Message: MessageText(key, args...), Key: key, Args: args}
}
