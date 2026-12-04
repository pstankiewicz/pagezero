package preview

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"pagezero/internal/toolchain"
)

const fakeP8 = "main {\n}\n"

func fakeProg8(t *testing.T) Prog8 {
	t.Helper()
	_, tools := fakeTools(t)
	return Prog8{Tools: ToolSource{Prog8: func() (toolchain.Prog8Tools, *toolchain.Diagnostic) { return tools, nil }}}
}

func p8Req() Request {
	return Request{Entry: "src/main.p8", Files: files{"src/main.p8": fakeP8}}
}

func TestProg8Provider(t *testing.T) {
	l, err := fakeProg8(t).Build(context.Background(), p8Req())
	if err != nil {
		t.Fatal(err)
	}
	if l.Errors != 0 {
		t.Fatalf("diags %v", l.Diags)
	}
	// Lines 5 and 6 of main.p8 have code; the rts belongs to lib.p8.
	var instrs []string
	for _, r := range l.Rows {
		if r.Kind == KindInstr {
			instrs = append(instrs, r.Text)
		}
	}
	want := []string{"LDA #$26", "LDY #$08", "JSR p8b_txt.p8s_print", "INC $d020"}
	if strings.Join(instrs, "|") != strings.Join(want, "|") {
		t.Fatalf("instructions: %v", instrs)
	}
	if s := SumLines(l, "src/main.p8", 5, 5); s.Bytes != 7 || s.MinCycles != 2+2+6 {
		t.Errorf("line 5: %+v", s)
	}
	if s := SumLines(l, "src/main.p8", 6, 6); s.Bytes != 3 || s.MinCycles != 6 {
		t.Errorf("line 6: %+v", s)
	}
	if got := l.RowsOfLine("src/lib.p8", 2); len(got) != 0 {
		t.Errorf("another file's line is in the listing: %v", got)
	}
	// The label of the start comes from the VICE file.
	if first, _ := l.FirstRowOfLine("src/main.p8", 5); l.Rows[first].Text != "p8b_main.p8s_start:" {
		t.Errorf("first row: %+v", l.Rows[first])
	}
	for _, r := range l.Rows {
		if r.Line > 0 && r.File != "src/main.p8" {
			t.Errorf("row %+v", r)
		}
	}
}

func TestProg8ProviderFailure(t *testing.T) {
	p := fakeProg8(t)
	t.Setenv("FAKE_FAIL", "1")
	l, err := p.Build(context.Background(), p8Req())
	if err != nil || l.Errors == 0 || len(l.Rows) != 0 {
		t.Errorf("%v %+v", err, l)
	}
}

func TestProg8ProviderMissingTools(t *testing.T) {
	for _, ts := range []ToolSource{
		{},
		{Prog8: func() (toolchain.Prog8Tools, *toolchain.Diagnostic) {
			return toolchain.Prog8Tools{}, &toolchain.Diagnostic{Message: "prog8c not found", Key: "prog8_no_prog8c", Arg: "x"}
		}},
		{Prog8: func() (toolchain.Prog8Tools, *toolchain.Diagnostic) { return toolchain.Prog8Tools{Prog8c: "/x"}, nil }},
	} {
		_, err := Prog8{Tools: ts}.Build(context.Background(), p8Req())
		var mt *MissingTool
		if !errors.Is(err, ErrNoTool) || !errors.As(err, &mt) || mt.Tool != "prog8c" {
			t.Errorf("%v", err)
		}
	}
	// The key and its argument travel with the error.
	ts := ToolSource{Prog8: func() (toolchain.Prog8Tools, *toolchain.Diagnostic) {
		return toolchain.Prog8Tools{}, &toolchain.Diagnostic{Message: "m", Key: "prog8_bad_java", Arg: "/j"}
	}}
	var mt *MissingTool
	if _, err := (Prog8{Tools: ts}).Build(context.Background(), p8Req()); !errors.As(err, &mt) || mt.Key != "prog8_bad_java" || mt.Arg != "/j" || mt.Hint != "m" {
		t.Errorf("key: %v", err)
	}
	// No settings function: the program itself is the missing part.
	if _, err := (Prog8{}).Build(context.Background(), p8Req()); !errors.As(err, &mt) || mt.Part != toolchain.PartTool {
		t.Errorf("part: %v", err)
	}
}

func TestProg8ProviderTimeout(t *testing.T) {
	p := fakeProg8(t)
	t.Setenv("FAKE_SLEEP", "1")
	p.Tools.Timeout = 300 * time.Millisecond
	if _, err := p.Build(context.Background(), p8Req()); !errors.Is(err, toolchain.ErrTimeout) {
		t.Errorf("%v", err)
	}
}

func TestProg8ProviderGarbled(t *testing.T) {
	p := fakeProg8(t)
	t.Setenv("FAKE_PRG", "short")
	if _, err := p.Build(context.Background(), p8Req()); !errors.Is(err, ErrNoProgram) {
		t.Errorf("%v", err)
	}
	// A program too small for the addresses in the listing: clipped, no panic.
	t.Setenv("FAKE_PRG", "\x01\x08\xea\xea\xea")
	l, err := p.Build(context.Background(), p8Req())
	if err != nil || len(l.Rows) != 0 {
		t.Errorf("%v %+v", err, l)
	}
}

func TestProg8SiblingsAreCopied(t *testing.T) {
	p := fakeProg8(t)
	dir := t.TempDir()
	mk := func(rel, text string) {
		t.Helper()
		writeTree(t, dir, rel, text)
	}
	mk("src/main.p8", fakeP8)
	mk("src/lib.p8", "on disk")
	mk("src/-evil.p8", "x")
	mk("src/notes.txt", "x")
	t.Setenv("FAKE_EXPECT_SIBLING", "lib.p8")
	req := Request{
		Entry: "src/main.p8", Options: map[string]string{"root": dir},
		Files: files{"src/main.p8": fakeP8, "src/lib.p8": "in a buffer", "src/-evil.p8": "x"},
	}
	l, err := p.Build(context.Background(), req)
	if err != nil || l.Errors != 0 || len(l.Rows) == 0 {
		t.Fatalf("with the sibling: %v %+v", err, l)
	}
	// Without the root nothing is copied and the compiler complains.
	req.Options = nil
	l, err = p.Build(context.Background(), req)
	if err != nil || l.Errors == 0 {
		t.Errorf("without the sibling: %v %+v", err, l)
	}
}

func TestPlainFileName(t *testing.T) {
	for s, ok := range map[string]bool{
		"lib.p8": true, "my-lib_2.p8": true, "-x.p8": false, ".hidden.p8": false, "a b.p8": false,
		"": false, `a\b.p8`: false, "a/b.p8": false, strings.Repeat("a", 101): false,
	} {
		if plainFileName(s) != ok {
			t.Errorf("%q", s)
		}
	}
}
