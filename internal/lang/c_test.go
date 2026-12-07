package lang

import "testing"

func TestForPathC(t *testing.T) {
	for _, p := range []string{"main.c", "dir/UTIL.H", `C:\x\a.c`} {
		if l := ForPath(p); l.ID != "c" || l.Lexer == nil {
			t.Errorf("%s: %+v", p, l)
		}
	}
	if ForPath("x.cpp").Lexer != nil {
		t.Error(".cpp has no lexer yet")
	}
}
