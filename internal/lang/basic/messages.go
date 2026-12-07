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
	"bas_port_word":    "%s is a word of %s, not of BASIC V2: the C64 reads it as a variable; add #dialect to port it, or write it another way",
	"bas_port_hint":    "%s is a word of %s, not of BASIC V2: the C64 reads it as a variable; %s",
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
	"bas_dir_name":     "#dialect needs a name: v2, simons, tsb, tsbneo, basic35 or basic7",
	"bas_dir_unknown":  "unknown dialect %q: use v2, simons, tsb, tsbneo, basic35 or basic7",
	"bas_dir_ignored":  "#dialect is ignored here: only the first one, before the first program line, counts",

	// the assistant (assist.go)
	"bas_overflow":        "%s is beyond the largest number BASIC holds (about 1.7E+38): ?OVERFLOW ERROR",
	"bas_string_long":     "a string of %s characters: a BASIC string holds at most 255 (?STRING TOO LONG ERROR)",
	"bas_address":         "%s address %s is outside 0 to 65535: ?ILLEGAL QUANTITY ERROR",
	"bas_byte":            "%s value %s is outside 0 to 255: ?ILLEGAL QUANTITY ERROR",
	"bas_div_zero":        "division by zero: ?DIVISION BY ZERO ERROR",
	"bas_int_range":       "%s gets %s, but an integer variable holds -32768 to 32767: ?ILLEGAL QUANTITY ERROR",
	"bas_type_str_to_num": "%s is a number variable and gets a string: ?TYPE MISMATCH ERROR",
	"bas_type_num_to_str": "%s is a string variable and gets a number: ?TYPE MISMATCH ERROR",
	"bas_redim":           "DIM %s again (first in line %s): the second DIM that runs stops with ?REDIM'D ARRAY ERROR",
	"bas_dim_after_use":   "DIM %s after its use in line %s: if that line runs first, the array already has 11 elements and this DIM stops with ?REDIM'D ARRAY ERROR",
	"bas_array_bound":     "%s(%s), but DIM in line %s makes the index go up to %s: ?BAD SUBSCRIPT ERROR",
	"bas_array_no_dim":    "%s(%s) without DIM: the array has 11 elements (0 to 10), so this stops with ?BAD SUBSCRIPT ERROR",
	"bas_fn_undefined":    "FN %s has no DEF FN in the program: ?UNDEF'D FUNCTION ERROR",
	"bas_for_depth":       "%s FOR loops open at once: more than 10 may stop with ?OUT OF MEMORY ERROR",
	"bas_next_no_for_any": "NEXT, but the program has no FOR: ?NEXT WITHOUT FOR ERROR",
	"bas_next_no_for":     "NEXT %s, but no FOR sets up that loop: ?NEXT WITHOUT FOR ERROR",
	"bas_next_cross":      "NEXT %s may also end the inner loop FOR %s of line %s: the loops cross",
	"bas_no_data":         "READ, but the program has no DATA: ?OUT OF DATA ERROR",
	"bas_out_of_data":     "the program reads %s items, but its DATA holds %s: ?OUT OF DATA ERROR",
	"bas_fall_into":       "line %s runs on into the subroutine at line %s: its RETURN then stops with ?RETURN WITHOUT GOSUB ERROR",
	"bas_return_main":     "RETURN may run without a GOSUB (the program gets here from line %s): ?RETURN WITHOUT GOSUB ERROR",
	"bas_unreachable":     "line %s never runs: nothing jumps to it, and line %s does not run on (%s)",
	"bas_gosub_recursive": "GOSUB %s can run again before its RETURN (through the subroutine at line %s): deep recursion stops with ?OUT OF MEMORY ERROR",
	"bas_gosub_deep":      "the subroutine at line %s can have %s GOSUBs waiting: that many may stop with ?OUT OF MEMORY ERROR",
	"bas_why_target":      "GOTO, GOSUB, THEN, RUN and LIST must name a line that exists.",
	"bas_why_two_letters": "BASIC V2 keeps only the first two letters of a name, and its $ or %.",
	"bas_why_keywords":    "The C64 finds keywords anywhere in a line, even inside names.",
	"bas_why_capitals":    "In petcat's text, keywords are lower case; capitals are graphics characters.",
	"bas_why_dialect":     "Words of an extension work only with the extension loaded.",
	"bas_why_number":      "BASIC numbers reach about 1.7E+38; integer variables (%) hold -32768 to 32767.",
	"bas_why_string":      "A BASIC string holds at most 255 characters.",
	"bas_why_range":       "BASIC checks every value: a byte is 0 to 255, an address 0 to 65535.",
	"bas_why_div":         "Dividing by zero has no result.",
	"bas_why_type":        "A name that ends in $ holds text; any other holds a number.",
	"bas_why_dim":         "An array used without DIM gets 11 elements (0 to 10), and an array can be made only once.",
	"bas_why_fn":          "FN calls a function that a DEF FN must have defined before.",
	"bas_why_for_stack":   "FOR and GOSUB keep their place on the 6502 stack, which holds about 10 FOR loops.",
	"bas_why_next":        "NEXT goes back to the latest FOR; NEXT X to the FOR of X, closing the loops inside it.",
	"bas_why_data":        "READ takes the DATA items one after the other, in line order.",
	"bas_why_flow":        "BASIC runs line after line unless GOTO, END, STOP or RETURN says otherwise.",
	"bas_why_return":      "RETURN goes back to the latest GOSUB; without one there is nowhere to go.",
	"bas_why_gosub_stack": "Every GOSUB waits on the 6502 stack until its RETURN.",
	"fix_low_byte":        "Use %s (the low byte)",
	"fix_wrap":            "Write %s",
	"fix_port_cls":        "Write PRINT CHR$(147)",
	"fix_add_dim":         "Add DIM %s at the start",
	"fix_def_fn":          "Add %s at the start",
	"fix_insert_end":      "End the program after line %s",
	"fix_nearest_line":    "Jump to line %s instead",
	"fix_create_line":     "Create line %s (%s)",
	"fix_rename":          "Rename %s to %s",
	"fix_grow_dim":        "Make DIM %s go up to %s",

	// run time errors (runtime.go)
	"bas_rt_plain":     "%s IN %s",
	"bas_rt_end":       "the program ended with END in line %s",
	"bas_rt_break":     "BREAK IN %s: the program was stopped (STOP, or the RUN/STOP key)",
	"bas_rt_subscript": "%s IN %s: array %s has %s elements (0 to %s), the index was %s",
	"bas_rt_zero":      "%s IN %s: %s is 0 here",
	"bas_rt_redim":     "%s IN %s: array %s already exists when this DIM runs (an earlier DIM or a use made it)",
	"bas_rt_why_end":   "END stops the program; CONT would go on after it.",
	"bas_rt_why_break": "STOP and the RUN/STOP key stop the program; CONT goes on from there.",
	"bas_rt_why_10":    "NEXT found no open FOR loop of its variable.",
	"bas_rt_why_11":    "BASIC could not read the statement: a misspelt keyword, a missing bracket, or text where a value belongs.",
	"bas_rt_why_12":    "RETURN ran with no GOSUB waiting for it.",
	"bas_rt_why_13":    "READ wanted a value after the last DATA item.",
	"bas_rt_why_14":    "A value is out of its range: a byte above 255, an address above 65535, a negative length.",
	"bas_rt_why_15":    "A result is beyond the largest number BASIC holds (about 1.7E+38).",
	"bas_rt_why_16":    "The program, its variables or the stack (FOR, GOSUB, brackets) filled the memory.",
	"bas_rt_why_17":    "GOTO, GOSUB or THEN named a line that does not exist.",
	"bas_rt_why_18":    "An index is below 0 or above the size of the array (10 without DIM).",
	"bas_rt_why_19":    "DIM ran for an array that already exists.",
	"bas_rt_why_20":    "A division by zero.",
	"bas_rt_why_21":    "The statement works only in a program, not typed at READY.",
	"bas_rt_why_22":    "A string went where a number belongs, or a number where a string belongs.",
	"bas_rt_why_23":    "A string grew past 255 characters.",
	"bas_rt_why_26":    "CONT cannot go on: the program was changed or ended with an error.",
	"bas_rt_why_27":    "FN called a function that no DEF FN has defined yet.",
	"bas_rt_why_other": "The interpreter stopped the program with this error.",
}

// MessageText returns the English text of a message key with its arguments.
func MessageText(key string, args ...string) string {
	if len(args) == 0 {
		return english[key]
	}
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
