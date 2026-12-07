package ide

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestFindWordRefs(t *testing.T) {
	root, _ := symProject(t, map[string]string{
		"a.asm": "start\tjsr util ; util in a comment\r\n\tlda #'u'\r\n\tjsr utility\r\n\tjsr util\r\nstr .text \"util\"\r\n",
		"b.asm": "util\trts\n",
		"c.c":   "int util(void) { return 1; } // util\n/* util\n util */ int x = util();\n",
	})
	refs, trunc := FindWordRefs(root, []RefSource{{Rel: "a.asm"}, {Rel: "b.asm"}, {Rel: "c.c"}}, "util", "asm")
	if trunc {
		t.Fatal("truncated")
	}
	var got []string
	for _, r := range refs {
		got = append(got, fmt.Sprintf("%s:%d:%d", r.File, r.Line, r.Col))
	}
	if strings.Join(got, " ") != "a.asm:0:10 a.asm:3:5 b.asm:0:0" {
		t.Errorf("asm refs: %v", got)
	}
	refs, _ = FindWordRefs(root, []RefSource{{Rel: "c.c"}}, "util", "c")
	if len(refs) != 2 || refs[0].Line != 0 || refs[1].Line != 2 {
		t.Errorf("c refs: %+v", refs)
	}
	// An unsaved buffer stands in for the file.
	refs, _ = FindWordRefs(root, []RefSource{{Rel: "b.asm", Data: []byte("x jsr util\n")}}, "util", "asm")
	if len(refs) != 1 || refs[0].Col != 6 {
		t.Errorf("buffer refs: %+v", refs)
	}
	// BASIC ignores case; a path outside the project is not read.
	refs, _ = FindWordRefs(root, []RefSource{{Rel: "../x.bas", Data: nil}, {Rel: "m.bas", Data: []byte("10 SCORE=1:print score\n")}}, "Score", "basic")
	if len(refs) != 2 {
		t.Errorf("basic refs: %+v", refs)
	}
}

func TestFindWordRefsCapAndLinear(t *testing.T) {
	root, _ := symProject(t, map[string]string{"a.asm": "x\n"})
	big := []byte(strings.Repeat("jsr foo\n", 5000))
	refs, trunc := FindWordRefs(root, []RefSource{{Rel: "a.asm", Data: big}}, "foo", "asm")
	if len(refs) != MaxWordRefs || !trunc {
		t.Errorf("%d refs, truncated %v", len(refs), trunc)
	}
	long := []byte(strings.Repeat("a", 400000))
	t0 := time.Now()
	FindWordRefs(root, []RefSource{{Rel: "a.asm", Data: long}}, "a", "asm")
	if time.Since(t0) > time.Second {
		t.Error("a long line is slow")
	}
}
