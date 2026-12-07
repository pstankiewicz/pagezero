package binmon

import (
	"errors"
	"fmt"
	"strings"
)

// MaxCondition is the longest condition accepted. VICE takes up to 255
// bytes; the shorter limit keeps a pasted blob from reaching the monitor.
const MaxCondition = 200

// conditionChars are the characters of VICE's monitor expression grammar
// that a condition may use: register names (A X Y PC SP RL CY), numbers
// ($20, %0010, a plain number is hexadecimal), memory (@cpu:$d012, @io:...),
// comparisons, && and ||, parentheses, and the arithmetic operators.
const conditionChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789$%@:()=!<>&| _+-*/^~."

// ErrCondition is wrapped by every error of [ValidateCondition].
var ErrCondition = errors.New("binmon: invalid condition")

// ValidateCondition checks that text may be sent to VICE as a checkpoint
// condition and returns it trimmed. The grammar itself is VICE's (it
// refuses what it cannot parse, and the answer is a [CommandError]); this
// check bounds length and characters and balances the parentheses, so that
// nothing but an expression reaches the monitor. Measured on VICE 3.10:
// each comparison needs parentheses around it when joined with && or ||
// ("(A == $20) && (X == 1)"), and ".A", "FL" and bitwise "&" are refused.
// An empty condition is valid and means "none".
func ValidateCondition(text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", nil
	}
	if len(text) > MaxCondition {
		return "", fmt.Errorf("%w: at most %d characters", ErrCondition, MaxCondition)
	}
	for i := 0; i < len(text); i++ {
		if strings.IndexByte(conditionChars, text[i]) < 0 {
			return "", fmt.Errorf("%w: character %q is not allowed", ErrCondition, text[i])
		}
	}
	depth := 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return "", fmt.Errorf("%w: unbalanced parentheses", ErrCondition)
			}
		}
	}
	if depth != 0 {
		return "", fmt.Errorf("%w: unbalanced parentheses", ErrCondition)
	}
	if !strings.Contains(text, "==") && !strings.Contains(text, "!=") &&
		!strings.ContainsAny(text, "<>") {
		return "", fmt.Errorf("%w: a condition compares, as in A == $20", ErrCondition)
	}
	return text, nil
}
