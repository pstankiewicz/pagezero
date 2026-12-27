package mcp

import "testing"

// type_in_check on a real VICE: the program's own listing types in to the
// same bytes; a listing file with one changed line reports that line.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/mcp/ -run RealTypeInCheck -v
func TestRealTypeInCheck(t *testing.T) {
	long := `100 print "0123456789012345678901234567890123456789012345678901234567890123456789":rem x`
	r := realRig(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/a.bas\"]\n",
		"src/a.bas":     "10 print \"hello\"\n20 for i=1 to 3:print i;:next\n30 print \"{clr}{rvon}x{rvof}\"\n40 end\n" + long + "\n",
		"lst/in.txt":    "10 PRINT \"HELLO\"\n20 FOR I=1 TO 3:PRINT I;:NEXT\n30 PRINT \"{clr}{rvon}X{rvof}\"\n40 GOTO 10\n",
	})
	got := r.ok("type_in_check", map[string]any{"lines": "10-40"})
	if got["ok"] != true || got["matched"].(float64) != 4 || got["mismatch_count"].(float64) != 0 || got["missing_count"].(float64) != 0 {
		t.Fatalf("own listing %v", got)
	}
	got = r.ok("type_in_check", map[string]any{})
	if got["too_long_count"].(float64) != 1 || got["ok"] != false || got["matched"].(float64) != 4 {
		t.Fatalf("too long %v", got)
	}
	got = r.ok("type_in_check", map[string]any{"file": "lst/in.txt"})
	mm, _ := got["mismatches"].([]any)
	if got["ok"] != false || got["matched"].(float64) != 3 || len(mm) != 1 || mm[0].(map[string]any)["line"].(float64) != 40 {
		t.Fatalf("file listing %v", got)
	}
	if _, isErr, _ := r.tool("type_in_check", map[string]any{"file": "../x.txt"}); !isErr {
		t.Error("accepted a path outside the project")
	}
}
