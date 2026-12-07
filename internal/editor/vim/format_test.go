package vim

import (
	"strings"
	"testing"
)

func TestFormatText(t *testing.T) {
	cases := []struct {
		name string
		in   string
		tw   int
		js   bool
		want string
	}{
		{"short line stays", "a b c", 20, false, "a b c"},
		{"breaks at the last blank", "aaa bbb ccc ddd", 7, false, "aaa bbb\nccc ddd"},
		{"exactly the width", "aaaa bbbb", 9, false, "aaaa bbbb"},
		{"one over", "aaaa bbbb", 8, false, "aaaa\nbbbb"},
		{"long word alone", "a bbbbbbbbbb c", 5, false, "a\nbbbbbbbbbb\nc"},
		{"joins short lines", "aa\nbb\ncc", 20, false, "aa bb cc"},
		{"blank line separates", "aa\nbb\n\ncc\ndd", 20, false, "aa bb\n\ncc dd"},
		{"two blank lines stay", "aa\n\n\ncc", 20, false, "aa\n\n\ncc"},
		{"trailing blanks go", "aa  \nbb   ", 20, false, "aa bb"},
		{"indent of the first line", "  aa bb cc dd", 8, false, "  aa bb\n  cc dd"},
		{"later indents follow the first", "  aa\n    bb\ncc", 20, false, "  aa bb cc"},
		{"tab indent counts", "\taa bb", 10, false, "\taa\n\tbb"},
		{"inner blanks stay", "a  b c", 20, false, "a  b c"},
		{"joinspaces", "a.\nb", 20, true, "a.  b"},
		{"no joinspaces", "a.\nb", 20, false, "a. b"},
		{"asm comment", "; aaa bbb ccc ddd", 11, false, "; aaa bbb\n; ccc ddd"},
		{"asm comment joined", "; aaa\n; bbb", 20, false, "; aaa bbb"},
		{"asm comment indent", "    ; aaa bbb ccc", 14, false, "    ; aaa bbb\n    ; ccc"},
		{"double semicolon", ";; aaa bbb ccc", 10, false, ";; aaa bbb\n;; ccc"},
		{"c comment", "// aaa bbb ccc", 10, false, "// aaa bbb\n// ccc"},
		{"leader changes the paragraph", "; aa\ncode bb", 20, false, "; aa\ncode bb"},
		{"code is not joined to a comment", "lda #1 ; one\n; two", 30, false, "lda #1 ; one\n; two"},
		{"leader alone is kept", "; aa\n;\n; bb", 20, false, "; aa\n;\n; bb"},
		{"unicode width", "żółć gęślą jaźń", 9, false, "żółć\ngęślą\njaźń"},
		{"empty", "", 10, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(formatText(strings.Split(tc.in, "\n"), tc.tw, 8, tc.js), "\n")
			if got != tc.want {
				t.Errorf("got %q want %q", got, tc.want)
			}
		})
	}
}

func fmtMachine(t *testing.T, text string, tw int) *Machine {
	t.Helper()
	m, _ := newMachine(t, text)
	m.sh.Opt.TextWidth = tw
	return m
}

func TestGqKeys(t *testing.T) {
	cases := []struct {
		name, before, keys, after string
		tw                        int
	}{
		{"gqq", "|aaa bbb ccc\nxx", "gqq", "aaa bbb\n|ccc\nxx", 7},
		{"gqgq", "|aaa bbb ccc\nxx", "gqgq", "aaa bbb\n|ccc\nxx", 7},
		{"gqj joins", "|aa\nbb\ncc", "gqj", "|aa bb\ncc", 20},
		{"gqap", "|aa\nbb\n\ncc\ndd", "gqap", "aa bb\n|\ncc\ndd", 20},
		{"gqip last line", "aa\n|bb\n\ncc", "gqip", "|aa bb\n\ncc", 20},
		{"gqG", "|aa\nbb\n\ncc\ndd", "gqG", "aa bb\n\n|cc dd", 20},
		{"3gqq", "|a\nb\nc\nd", "3gqq", "|a b c\nd", 20},
		{"gq2j", "|a\nb\nc\nd", "gq2j", "|a b c\nd", 20},
		{"visual V", "|a\nb\nc", "Vjgq", "|a b\nc", 20},
		{"visual v", "a|a\nbb\ncc", "vjgq", "|aa bb\ncc", 20},
		{"tw zero is 79", "|" + strings.Repeat("ab ", 30) + "x", "gqq", strings.TrimRight(strings.Repeat("ab ", 26), " ") + "\n|" + strings.TrimRight(strings.Repeat("ab ", 4), " ") + " x", 0},
		{"gqk", "aa\n|bb", "gqk", "|aa bb", 20},
		{"nothing to do", "|aa bb", "gqq", "|aa bb", 20},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := fmtMachine(t, tc.before, tc.tw)
			feed(m, tc.keys)
			if got := marked(m); got != tc.after {
				t.Errorf("got %q want %q", got, tc.after)
			}
		})
	}
}

func TestGwKeepsCursor(t *testing.T) {
	cases := []struct {
		name, before, keys, after string
		tw                        int
	}{
		{"on a word that moves", "aaa bbb c|cc", "gwgw", "aaa bbb\nc|cc", 7},
		{"before the break", "a|aa bbb ccc", "gwgw", "a|aa bbb\nccc", 7},
		{"joined lines", "aa\nb|b\ncc", "gwip", "aa b|b cc", 20},
		{"cursor at the end of the range", "aa\nbb\n\n|cc", "gwgg", "aa bb\n\n|cc", 20},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := fmtMachine(t, tc.before, tc.tw)
			feed(m, tc.keys)
			if got := marked(m); got != tc.after {
				t.Errorf("got %q want %q", got, tc.after)
			}
		})
	}
}

func TestGqUndoAndDot(t *testing.T) {
	m := fmtMachine(t, "|a\nb\n\nc\nd\n\ne\nf", 20)
	feed(m, "gqap")
	if got := string(m.buf.Bytes()); got != "a b\n\nc\nd\n\ne\nf" {
		t.Fatalf("got %q", got)
	}
	feed(m, "j.")
	if got := string(m.buf.Bytes()); got != "a b\n\nc d\n\ne\nf" {
		t.Fatalf("after dot: %q", got)
	}
	feed(m, "u")
	if got := string(m.buf.Bytes()); got != "a b\n\nc\nd\n\ne\nf" {
		t.Fatalf("after u: %q", got)
	}
}

func TestTextWidthOption(t *testing.T) {
	m, _ := newMachine(t, "|a")
	feed(m, ":set tw=30<CR>")
	if m.sh.Opt.TextWidth != 30 {
		t.Fatalf("tw %d", m.sh.Opt.TextWidth)
	}
	feed(m, ":set textwidth?<CR>")
	if msg, _ := m.TakeMsg(); !strings.Contains(msg.S, "textwidth=30") {
		t.Fatalf("message %+v", msg)
	}
	feed(m, ":set tw=-1<CR>")
	if msg, _ := m.TakeMsg(); msg.ID != MsgInvalidArgument {
		t.Fatalf("message %+v", msg)
	}
}

func TestGqReadOnly(t *testing.T) {
	m := fmtMachine(t, "|a\nb", 20)
	m.buf.SetReadOnly(true)
	feed(m, "gqj")
	if got := string(m.buf.Bytes()); got != "a\nb" {
		t.Fatalf("got %q", got)
	}
	if msg, _ := m.TakeMsg(); msg.ID != MsgReadOnly {
		t.Fatalf("message %+v", msg)
	}
}
