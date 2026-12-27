package mcp

import (
	"strings"
	"testing"
)

// type_in_check on a real VICE: the program's own listing types in to the
// same bytes; a listing file with one changed line reports that line.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/mcp/ -run RealTypeInCheck -v
func TestRealTypeInCheck(t *testing.T) {
	// 79 keys enter, 80 do not (the screen editor moves to the next line):
	// the number and a space, PRINT, the quotes and the text.
	k79 := `110 print"` + strings.Repeat("x", 79-4-5-2) + `"`
	k80 := `120 print"` + strings.Repeat("x", 80-4-5-2) + `"`
	long := `100 print "0123456789012345678901234567890123456789012345678901234567890123456789":rem x`
	r := realRig(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/a.bas\"]\n",
		"src/a.bas":     "10 print \"hello\"\n20 for i=1 to 3:print i;:next\n30 print \"{clr}{rvon}x{rvof}\"\n40 end\n50 print \"Hello World\"\n60 print \"{CBM-T}{SHIFT-POUND}\\\":a=~*2\n" + long + "\n" + k79 + "\n" + k80 + "\n",
		"lst/mixed.txt": "50 print \"Hello World\"\r\n",
		"lst/in.txt":    "10 PRINT \"HELLO\"\n20 FOR I=1 TO 3:PRINT I;:NEXT\n30 PRINT \"{clr}{rvon}X{rvof}\"\n40 GOTO 10\n",
	})
	got := r.ok("type_in_check", map[string]any{"lines": "10-40"})
	if got["ok"] != true || got["matched"].(float64) != 4 || got["mismatch_count"].(float64) != 0 || got["missing_count"].(float64) != 0 {
		t.Fatalf("own listing %v", got)
	}
	got = r.ok("type_in_check", map[string]any{})
	if got["too_long_count"].(float64) != 2 || got["ok"] != false || got["matched"].(float64) != 7 || got["missing_count"].(float64) != 0 {
		t.Fatalf("too long %v", got)
	}
	got = r.ok("type_in_check", map[string]any{"file": "lst/in.txt"})
	mm, _ := got["mismatches"].([]any)
	if got["ok"] != false || got["matched"].(float64) != 3 || len(mm) != 1 || mm[0].(map[string]any)["line"].(float64) != 40 {
		t.Fatalf("file listing %v", got)
	}
	got = r.ok("type_in_check", map[string]any{"file": "lst/mixed.txt"})
	if got["ok"] != true || got["matched"].(float64) != 1 {
		t.Fatalf("mixed case file %v", got)
	}
	if _, isErr, _ := r.tool("type_in_check", map[string]any{"file": "../x.txt"}); !isErr {
		t.Error("accepted a path outside the project")
	}
}
