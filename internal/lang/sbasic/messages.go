package sbasic

import (
	"fmt"
	"sort"
	"strings"

	"pagezero/internal/lang/basic"
)

// english holds the text of every diagnostic the compiler reports, by the
// message key the UI translates (see Diagnostic.Key). Each %s is one of the
// diagnostic's Args, in order. Keys that start with "bas_" belong to the BASIC
// package (the #dialect line).
var english = map[string]string{
	"sb_too_long":         "the source is too long: over 200000 lines",
	"sb_asm_no_end":       "ASM without its END ASM",
	"sb_inc_quote":        `include "file" needs the file name in quotes`,
	"sb_inc_close":        "the file name has no closing quote",
	"sb_inc_trailing":     "nothing may follow the file name",
	"sb_inc_empty":        "empty file name",
	"sb_inc_deep":         "includes nested deeper than %s",
	"sb_inc_nofs":         "include is not available here: no file access",
	"sb_inc_cycle":        "include cycle: %s includes itself",
	"sb_inc_read":         "cannot read %s: %s",
	"sb_too_many_vars":    "too many variables: BASIC V2 has about 900 two-letter names (%s names found none)",
	"sb_emit_long":        "variable %s would be written as %s, which BASIC V2 reads by its first two letters; this is a compiler fault",
	"sb_emit_reserved":    "variable %s would be written as %s, a reserved variable; this is a compiler fault",
	"sb_emit_keyword":     "variable %s would be written as %s, which contains the keyword %s; this is a compiler fault",
	"sb_unassigned_n":     "%s is used before it gets a value (it starts as 0)",
	"sb_unassigned_s":     "%s is used before it gets a value (it starts as an empty string)",
	"sb_asm_origin":       "asm takes an origin address, e.g. asm $c000",
	"sb_asm_noasm":        "asm holds assembly, but no assembler is available: write hex bytes (a9 00 60)",
	"sb_asm_err":          "asm: %s",
	"sb_asm_empty":        "the asm block is empty",
	"sb_asm_fit":          "the asm block does not fit below $10000",
	"sb_data_settle":      "the DATA addresses did not settle",
	"sb_line_over":        "the program needs line numbers up to %s: over 63999 (a smaller start or step)",
	"sb_long":             "BASIC line %s: %s bytes tokenized: over the 250 a BASIC line can hold",
	"sb_screen":           "BASIC line %s: LIST shows %s characters: over the 80 the C64's screen editor takes (it runs, but cannot be edited on the C64)",
	"sb_machine_dialect":  "structured BASIC makes BASIC V2 for a C64, not %s: use a .bas file with #dialect",
	"sb_first_line":       "the first line number is over 63999",
	"sb_cannot_here":      "'%s' cannot be used here",
	"sb_over_65535":       "%s is over 65535",
	"sb_label_end":        "a label cannot end with %s",
	"sb_const_label":      "%s is a const and a label",
	"sb_label_again":      "label %s again (first on line %s)",
	"sb_const_syntax":     "const NAME = a number, a string or an expression of constants",
	"sb_const_again":      "const %s again",
	"sb_define_unknown":   "the define %s is not used by the program",
	"sb_define_clash":     "the define %s would become a const, but the program uses that name as a variable, array, label or procedure: rename one of them",
	"sb_define_skipped":   "the define %s was not applied: the program uses that name as a variable, array, label or procedure",
	"sb_define_dup":       "the define %s is given twice, in different case",
	"sb_define_string":    "the define %s cannot replace a string const",
	"sb_sub_syntax":       "sub NAME(parameters)",
	"sb_sub_parens":       "sub NAME(parameters): the parameters go in parentheses",
	"sb_sub_params":       "parameters are variable names separated by commas",
	"sb_param_again":      "parameter %s again",
	"sb_no_end":           "%s without its end (%s)",
	"sb_cannot_start":     "%s cannot start a statement here",
	"sb_next_open":        "NEXT inside an open %s block: close it first",
	"sb_sub_nested":       "a SUB cannot be inside another SUB",
	"sb_without":          "%s without %s",
	"sb_else_twice":       "ELSE already came in this IF",
	"sb_elseif_syntax":    "ELSEIF condition THEN",
	"sb_else_alone":       "ELSE stands alone on its line",
	"sb_without_loop":     "%s without DO / WHILE",
	"sb_loop_mismatch":    "WHILE ends with WEND, DO with LOOP",
	"sb_no_condition":     "a condition is missing",
	"sb_cond_syntax":      "WHILE or UNTIL and a condition",
	"sb_label_value":      "%s is a label, not a value",
	"sb_no_numbers":       "no line numbers in structured BASIC: jump to a label",
	"sb_no_numbers_r":     "no line numbers in structured BASIC: restore to a label",
	"sb_no_label":         "there is no label %s",
	"sb_inside_stmt":      "%s cannot be used inside a statement",
	"sb_label_missing":    "a label is missing",
	"sb_exit_outside":     "EXIT outside DO … LOOP / WHILE … WEND / REPEAT … UNTIL / FOR / SUB / PROC / FUNCTION",
	"sb_call_syntax":      "call NAME(arguments)",
	"sb_args_close":       "the argument list has no closing parenthesis",
	"sb_no_sub":           "there is no sub, proc or function %s",
	"sb_arg_count":        "%s takes %s arguments, not %s",
	"sb_arg_missing":      "an argument is missing",
	"sb_proc_syntax":      "proc NAME(parameters)",
	"sb_func_syntax":      "function NAME(parameters)",
	"sb_proc_nested":      "a %s cannot be inside a SUB, PROC or FUNCTION",
	"sb_local_syntax":     "local NAME [= value], NAME …",
	"sb_local_again":      "%s is already a parameter or local of %s",
	"sb_local_clash":      "%s is a label or a const: a parameter or local needs another name",
	"sb_local_outside":    "LOCAL belongs inside a PROC or FUNCTION",
	"sb_func_return":      "RETURN in a FUNCTION needs a value: return expression",
	"sb_proc_return":      "a PROC returns no value: write a FUNCTION",
	"sb_proc_value":       "%s is a PROC: it has no value",
	"sb_no_proc":          "there is no proc or function %s",
	"sb_fn_call":          "DEF FN cannot call a FUNCTION",
	"sb_case_first":       "a CASE must come first in SELECT CASE",
	"sb_case_after_else":  "CASE ELSE must be the last CASE",
	"sb_case_value":       "CASE value, value TO value or IS < value",
	"sb_select_value":     "SELECT CASE needs a value",
	"sb_inc_outside":      "%s is outside the project folder",
	"sb_pack_arg":         "#pack takes on or off",
	"sb_keyword_name":     "%s is a BASIC keyword and cannot be a variable name",
	"sb_for_once":         "the end value is not a constant: in BASIC V2 the loop body runs once even when it is below the start value (for k = 1 to 0); test it before the loop if it can be too small",
	"sb_loop_jump":        "this %s loop jumps back to BASIC line %s, and BASIC V2 finds it by searching %s lines from the start of the program, about %s cycles on every turn; FOR … NEXT has no such search, so use it when the count is known",
	"sb_loop_jump_subs":   "this %s loop jumps back to BASIC line %s, and BASIC V2 finds it by searching %s lines from the start of the program, about %s cycles on every turn; %s of those lines are SUB, PROC or FUNCTION bodies in front of it: write them after the main loop (after END), or use FOR … NEXT",
	"sb_varconst_type":    "var const %s: a string name (ending in $) takes a string, a number name takes a number",
	"sb_const_expr":       "const %s is not a constant expression: use numbers, strings and earlier consts with + - * /, parentheses, AND, OR, NOT and comparisons; every step must give a whole number",
	"sb_const_expr_var":   "const %s uses a name that is not an earlier const: a const can use only numbers, strings and consts defined before it",
	"sb_const_expr_pow":   "const %s uses ^: the C64 computes it in floating point, so it is not a constant here; write the number out",
	"sb_const_expr_frac":  "const %s uses a number with a fraction: const expressions work on whole numbers only",
	"sb_const_expr_div":   "const %s divides by zero or does not divide exactly: every division must give a whole number",
	"sb_const_expr_range": "const %s gives a number beyond +-2147483647, which the C64 may not keep exactly",
	"sb_label_dropped":    "label %s is inside an IF block that its constant condition removes",
	"sb_def_dropped":      "%s is defined inside an IF block that its constant condition removes: define it outside",
}

// MessageKeys lists the keys of every message the compiler reports itself.
func MessageKeys() []string {
	keys := make([]string, 0, len(english))
	for k := range english {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// text returns the English text of a message key with its arguments.
func text(key string, args []string) string {
	if strings.HasPrefix(key, "bas_") {
		return basic.MessageText(key, args...)
	}
	vals := make([]any, len(args))
	for i, a := range args {
		vals[i] = a
	}
	return fmt.Sprintf(english[key], vals...)
}
