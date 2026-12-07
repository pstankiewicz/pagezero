package vim

import "testing"

// keyCase is one case of the key → buffer state suite: the text with "|" at
// the cursor, the keys in Vim's notation and the text and cursor after them.
type keyCase struct {
	name, before, keys, after string
}

func runKeyCases(t *testing.T, cases []keyCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := newMachine(t, tc.before)
			for _, k := range ParseKeys(tc.keys, `\`) {
				m.Feed(k)
			}
			if got := marked(m); got != tc.after {
				t.Errorf("%q + %q:\n got %q\nwant %q", tc.before, tc.keys, got, tc.after)
			}
		})
	}
}

func TestMotions(t *testing.T) {
	runKeyCases(t, []keyCase{
		{"h", "ab|c", "h", "a|bc"},
		{"h at start", "|abc", "h", "|abc"},
		{"2h", "abc|d", "2h", "a|bcd"},
		{"l", "|abc", "l", "a|bc"},
		{"l stops at last", "ab|c", "l", "ab|c"},
		{"3l", "|abcde", "3l", "abc|de"},
		{"j", "a|bc\ndef", "j", "abc\nd|ef"},
		{"j keeps column", "abc|d\nx\nabcd", "jj", "abcd\nx\nabc|d"},
		{"k", "abc\nd|ef", "k", "a|bc\ndef"},
		{"j short line", "abc|d\nx", "j", "abcd\n|x"},
		{"0", "ab|c", "0", "|abc"},
		{"^", "  ab|c", "^", "  |abc"},
		{"$", "|abc\nde", "$", "ab|c\nde"},
		{"2$", "|abc\nde", "2$", "abc\nd|e"},
		{"$ then j", "|abc\nlonger", "$j", "abc\nlonge|r"},
		{"w", "|foo bar", "w", "foo |bar"},
		{"w punct", "|foo.bar", "w", "foo|.bar"},
		{"W", "|foo.bar baz", "W", "foo.bar |baz"},
		{"w next line", "fo|o\nbar", "w", "foo\n|bar"},
		{"w empty line", "fo|o\n\nbar", "w", "foo\n|\nbar"},
		{"3w", "|a b c d", "3w", "a b c |d"},
		{"e", "|foo bar", "e", "fo|o bar"},
		{"e again", "fo|o bar", "e", "foo ba|r"},
		{"E", "|a.b c", "E", "a.|b c"},
		{"b", "foo ba|r", "b", "foo |bar"},
		{"b again", "foo |bar", "b", "|foo bar"},
		{"B", "a.b c.|d", "B", "a.b |c.d"},
		{"b line", "foo\n|bar", "b", "|foo\nbar"},
		{"ge", "foo ba|r", "ge", "fo|o bar"},
		{"gE", "a.b c|d", "gE", "a.|b cd"},
		{"f", "|abcabc", "fc", "ab|cabc"},
		{"2f", "|abcabc", "2fc", "abcab|c"},
		{"t", "|abcabc", "tc", "a|bcabc"},
		{"F", "abcab|c", "Fa", "abc|abc"},
		{"T", "abcab|c", "Ta", "abca|bc"},
		{"f fail", "|abc", "fz", "|abc"},
		{"; repeats f", "|a,b,c", "f,;", "a,b|,c"},
		{", reverses", "|a,b,c", "f,;,", "a|,b,c"},
		{"; after t", "|a,b,c", "t,;", "a,|b,c"},
		{"%", "|(a(b)c)", "%", "(a(b)c|)"},
		{"% back", "(a(b)c|)", "%", "|(a(b)c)"},
		{"% finds bracket", "x|y [z]", "%", "xy [z|]"},
		{"gg", "a\nb\n|c", "gg", "|a\nb\nc"},
		{"G", "|a\nb\n  c", "G", "a\nb\n  |c"},
		{"2G", "|a\nb\nc", "2G", "a\n|b\nc"},
		{"}", "|a\nb\n\nc", "}", "a\nb\n|\nc"},
		{"{", "a\n\nb\n|c", "{", "a\n|\nb\nc"},
		{"+", "|a\n  b", "+", "a\n  |b"},
		{"-", "  a\n|b", "-", "  |a\nb"},
		{"<CR>", "|a\n b", "<CR>", "a\n |b"},
		{"|", "|abcdef", "4|", "abc|def"},
		{"g_", "|ab  ", "g_", "a|b  "},
		{"H", "a\nb\n|c", "H", "|a\nb\nc"},
		{"L", "|a\nb\nc", "L", "a\nb\n|c"},
		{"go", "|abc\ndef", "5go", "abc\n|def"},
		{"<Space>", "a|b\nc", "  ", "ab\n|c"},
		{"[(", "(a (b|c) d)", "[(", "(a |(bc) d)"},
		{"])", "(a (b|c) d)", "2])", "(a (bc) d|)"},
		{"]l", "|start\n  lda #0\nloop:\n  rts\nend", "]l", "start\n  lda #0\n|loop:\n  rts\nend"},
		{"2]l", "|start\n  lda #0\nloop\n  rts\nend", "2]l", "start\n  lda #0\nloop\n  rts\n|end"},
		{"[l", "start\n  lda #0\n  r|ts", "[l", "|start\n  lda #0\n  rts"},
	})
}

func TestMarksAndJumps(t *testing.T) {
	m, _ := newMachine(t, "|a\nb\nc\nd")
	for _, k := range ParseKeys("G<C-o>", "") {
		m.Feed(k)
	}
	if len(m.jumps) == 0 {
		t.Fatal("G did not record a jump")
	}
	if m.cur() != 0 {
		t.Fatalf("G<C-o>: cur %d", m.cur())
	}
	for _, k := range ParseKeys("<Tab>", "") {
		m.Feed(k)
	}
	if m.lineOf(m.cur()) != 3 {
		t.Fatalf("<Tab>: cur %d", m.cur())
	}
	if !m.jumpOlder(1) || m.cur() != 0 {
		t.Fatalf("jumpOlder: cur %d", m.cur())
	}
}

func TestParseKeys(t *testing.T) {
	for _, tc := range []struct{ in, out string }{
		{"abc", "abc"},
		{"<Esc>", "<Esc>"},
		{"<esc>", "<Esc>"},
		{"<C-o>", "<C-o>"},
		{"<C-O>", "<C-o>"},
		{"<C-[>", "<Esc>"},
		{"<S-a>", "A"},
		{"<lt>", "<lt>"},
		{"<x>", "<lt>x>"},
		{"<CR><BS><Tab>", "<CR><BS><Tab>"},
		{"<Leader>w", `\w`},
		{"<F5>", "<F5>"},
		{"<S-Tab>", "<S-Tab>"},
		{"<Space>", " "},
		{"<A-x>", "<A-x>"},
		{"<unterminated", "<lt>unterminated"},
	} {
		if got := KeysString(ParseKeys(tc.in, "")); got != tc.out {
			t.Errorf("%q: got %q, want %q", tc.in, got, tc.out)
		}
	}
	if got := KeysString(ParseKeys("<leader>x", ",")); got != ",x" {
		t.Errorf("leader: %q", got)
	}
}

func TestEncodeKeys(t *testing.T) {
	ks := ParseKeys("ifoo<Esc><C-a>:w<CR><Up><S-Tab>é", "")
	if got := DecodeKeys(EncodeKeys(ks)); KeysString(got) != KeysString(ks) {
		t.Fatalf("round trip: %q != %q", KeysString(got), KeysString(ks))
	}
}

func FuzzParseKeys(f *testing.F) {
	for _, s := range []string{"<C-o>dw", "<Leader><lt><", "<S-<F1>>", "<C-\xff>", "<A-M-C-x>"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		ks := ParseKeys(s, ",")
		if len(ks) > len(s)+1 {
			t.Fatalf("%d keys from %d bytes", len(ks), len(s))
		}
		// Notation of parsed keys parses back to the same keys.
		back := ParseKeys(KeysString(ks), ",")
		if KeysString(back) != KeysString(ks) {
			t.Fatalf("%q: %q then %q", s, KeysString(ks), KeysString(back))
		}
		_ = DecodeKeys(EncodeKeys(ks))
	})
}
