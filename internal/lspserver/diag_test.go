package lspserver

import (
	"strings"
	"testing"

	"pagezero/internal/lsp"
)

func TestDedupeDiagsKeepsTheSpecificOne(t *testing.T) {
	at := func(l, c int) lsp.Range {
		return lsp.Range{Start: lsp.Position{Line: l, Character: c}, End: lsp.Position{Line: l, Character: c + 1}}
	}
	in := []diagnostic{
		{Range: at(3, 13), Severity: sevError, Message: "syntax error: unexpected '$'"},
		{Range: at(3, 13), Severity: sevError, Message: "'$' must be followed by hexadecimal digits"},
		{Range: at(3, 13), Severity: sevWarning, Message: "a warning stays"},
		{Range: at(4, 1), Severity: sevError, Message: "other line"},
	}
	out := dedupeDiags(in)
	if len(out) != 3 || out[0].Message != "'$' must be followed by hexadecimal digits" || out[2].Message != "other line" {
		t.Errorf("%+v", out)
	}
	in2 := []diagnostic{
		{Range: at(1, 1), Severity: sevError, Message: "'$' must be followed by hexadecimal digits"},
		{Range: at(1, 1), Severity: sevError, Message: "syntax error: unexpected '$'"},
	}
	if out := dedupeDiags(in2); len(out) != 1 || strings.HasPrefix(out[0].Message, "syntax error") {
		t.Errorf("%+v", out)
	}
	// Equally specific errors at one position all stay.
	in3 := []diagnostic{
		{Range: at(2, 2), Severity: sevError, Message: "first specific"},
		{Range: at(2, 2), Severity: sevError, Message: "second specific"},
		{Range: at(5, 0), Severity: sevError, Message: "syntax error: a"},
		{Range: at(5, 0), Severity: sevError, Message: "syntax error: b"},
	}
	if out := dedupeDiags(in3); len(out) != 4 {
		t.Errorf("%+v", out)
	}
}
