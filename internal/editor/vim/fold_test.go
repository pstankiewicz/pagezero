package vim

import (
	"slices"
	"testing"
)

func TestZfCreatesFold(t *testing.T) {
	cases := []struct {
		name, before, keys string
		want               [][2]int
	}{
		{"zfj", "|a\nb\nc", "zfj", [][2]int{{0, 1}}},
		{"zf2j", "|a\nb\nc\nd", "zf2j", [][2]int{{0, 2}}},
		{"2zfj", "|a\nb\nc\nd", "2zfj", [][2]int{{0, 2}}},
		{"zfk", "a\nb\n|c", "zfk", [][2]int{{1, 2}}},
		{"zfG", "a\n|b\nc\nd", "zfG", [][2]int{{1, 3}}},
		{"zfgg", "a\nb\n|c", "zfgg", [][2]int{{0, 2}}},
		{"zfap", "a\n|b\nc\n\nd", "zfap", [][2]int{{0, 3}}},
		{"zfip", "a\n|b\nc\n\nd", "zfip", [][2]int{{0, 2}}},
		{"zfi{", "{\n|a\nb\n}", "zfi{", [][2]int{{1, 2}}},
		{"zf} charwise", "|a\nb\n\nc", "zf}", [][2]int{{0, 1}}},
		{"visual V", "|a\nb\nc", "Vjzf", [][2]int{{0, 1}}},
		{"visual v", "a|a\nbb\ncc", "vjjzf", [][2]int{{0, 2}}},
		{"zF", "|a\nb\nc", "zF", nil},
		{"2zF", "|a\nb\nc", "2zF", [][2]int{{0, 1}}},
		{"3zF", "a\n|b\nc\nd\ne", "3zF", [][2]int{{1, 3}}},
		{"9zF stops at the last line", "a\n|b\nc", "9zF", [][2]int{{1, 2}}},
		{"ex fold", "a\nb\nc\nd", ":2,4fold<CR>", [][2]int{{1, 3}}},
		{"ex fo", "a\nb\nc", ":%fo<CR>", [][2]int{{0, 2}}},
		{"ex fold one line", "a\nb", ":1fold<CR>", nil},
		{"zfzf is no command", "|a\nb", "zfzf", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, h := newMachine(t, tc.before)
			feed(m, tc.keys)
			if !slices.Equal(h.ranges, tc.want) {
				t.Errorf("folds %v want %v", h.ranges, tc.want)
			}
			if got := string(m.buf.Bytes()); got != stripMark(tc.before) {
				t.Errorf("zf changed the text: %q", got)
			}
		})
	}
}

func stripMark(s string) string {
	t, _ := parseMarked(s)
	return t
}

func TestZfIsNotARepeatedChange(t *testing.T) {
	m, h := newMachine(t, "|a\nb\nc\nd")
	feed(m, "x")
	feed(m, "zfj")
	feed(m, "jj.") // repeats x, not zfj
	if len(h.ranges) != 1 {
		t.Fatalf("folds %v", h.ranges)
	}
}

func TestZfOnReadOnlyBuffer(t *testing.T) {
	m, h := newMachine(t, "|a\nb")
	m.buf.SetReadOnly(true)
	feed(m, "zfj")
	if len(h.ranges) != 1 {
		t.Fatalf("folds %v", h.ranges)
	}
}

func TestZdAndZE(t *testing.T) {
	m, h := newMachine(t, "a\n|b\nc")
	feed(m, "zdzE")
	want := []foldCall{{FoldDelete, 1}, {FoldDeleteAll, 0}}
	if !slices.Equal(h.folds, want) {
		t.Fatalf("calls %v want %v", h.folds, want)
	}
}
