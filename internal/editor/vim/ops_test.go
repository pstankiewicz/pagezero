package vim

import "testing"

func TestOperators(t *testing.T) {
	runKeyCases(t, []keyCase{
		{"dw", "|foo bar", "dw", "|bar"},
		{"dw mid", "f|oo bar", "dw", "f|bar"},
		{"dw last word", "foo |bar", "dw", "foo| "},
		{"dw end of line", "|foo\nbar", "dw", "|\nbar"},
		{"dw before indented line", "|foo\n  bar", "dw", "|\n  bar"},
		{"2dw", "|a b c", "2dw", "|c"},
		{"d2w", "|a b c", "d2w", "|c"},
		{"2d2w", "|a b c d e", "2d2w", "|e"},
		{"de", "|foo bar", "de", "| bar"},
		{"db", "foo |bar", "db", "|bar"},
		{"d$", "a|bc", "d$", "|a"},
		{"D", "a|bc", "D", "|a"},
		{"d0", "ab|c", "d0", "|c"},
		{"d^", "  ab|c", "d^", "  |c"},
		{"dd", "a\n|b\nc", "dd", "a\n|c"},
		{"dd last", "a\n|b", "dd", "|a"},
		{"dd only", "|a", "dd", "|"},
		{"2dd", "|a\nb\nc", "2dd", "|c"},
		{"dd count too big", "a\n|b\nc", "5dd", "|a"},
		{"dj", "|a\nb\nc", "dj", "|c"},
		{"dk", "a\nb\n|c", "dk", "|a"},
		{"dG", "a\n|b\nc", "dG", "|a"},
		{"dgg", "a\nb\n|c", "dgg", "|"},
		{"dfx", "|abxcd", "dfx", "|cd"},
		{"dtx", "|abxcd", "dtx", "|xcd"},
		{"dtx adjacent", "|axb", "dtx", "|axb"},
		{"dFx", "axbc|d", "dFx", "a|d"},
		{"d%", "x|(a)y", "d%", "x|y"},
		{"d}", "|a\nb\n\nc", "d}", "|\nc"},
		{"d} mid line", "a|b\nc\n\nd", "d}", "|a\n\nd"},
		{"diw", "foo b|ar baz", "diw", "foo | baz"},
		{"daw", "foo b|ar baz", "daw", "foo |baz"},
		{"daw end", "foo b|ar", "daw", "fo|o"},
		{"diW", "a x.|y b", "diW", "a | b"},
		{`di"`, `say "he|llo" now`, `di"`, `say "|" now`},
		{`da"`, `say "he|llo" now`, `da"`, `say |now`},
		{`di" before`, `|x = "abc"`, `di"`, `x = "|"`},
		{"di(", "f(a, |b)", "di(", "f(|)"},
		{"da(", "f(a, |b)", "da(", "|f"},
		{"dib data block is per spec", "x(|a)", "di)", "x(|)"},
		{"di{ block", "{\n  a|\n  b\n}", "di{", "{\n|}"},
		{"ci[", "a[1|2]", "ci[x<Esc>", "a[|x]"},
		{"dit", "<b>he|llo</b>", "dit", "<b>|</b>"},
		{"dat", "x<b>he|llo</b>y", "dat", "x|y"},
		{"dip", "a\n|b\n\nc", "dip", "|\nc"},
		{"dap", "|a\nb\n\nc", "dap", "|c"},
		{"cw", "|foo bar", "cwx<Esc>", "|x bar"},
		{"cw at word end", "fo|o bar", "cwx<Esc>", "fo|x bar"},
		{"c2w", "|a b c", "c2wx<Esc>", "|x c"},
		{"cc", "  a|b\nc", "ccx<Esc>", "  |x\nc"},
		{"S", "a|b", "Sx<Esc>", "|x"},
		{"C", "a|bc", "Cx<Esc>", "a|x"},
		{"s", "a|bc", "sx<Esc>", "a|xc"},
		{"x", "a|bc", "x", "a|c"},
		{"x last", "ab|c", "x", "a|b"},
		{"3x", "|abcd", "3x", "|d"},
		{"x too many", "a|bc", "5x", "|a"},
		{"X", "ab|c", "X", "a|c"},
		{"yy p", "|a\nb", "yyp", "a\n|a\nb"},
		{"yy P", "a\n|b", "yyP", "a\n|b\nb"},
		{"yw P", "|foo bar", "ywP", "foo| foo bar"},
		{"yw p", "|ab cd", "ywp", "aab| b cd"},
		{"y$ p", "|abc", "y$$p", "abcab|c"},
		{"3p", "|a", "yl3p", "aaa|a"},
		{"dd p", "|a\nb", "ddp", "b\n|a"},
		{"xp swaps", "|ab", "xp", "b|a"},
		{"ddP last line", "a\n|b", "ddP", "|b\na"},
		{"p last line", "a\n|b", "kyyjp", "a\nb\n|a"},
		{"gp", "|a\nb", "yygp", "a\na\n|b"},
		{">>", "|a", ">>", "\t|a"},
		{"3>>", "|a\nb\nc", "2>>", "\t|a\n\tb\nc"},
		{"<<", "\t\t|a", "<<", "\t|a"},
		{">j", "|a\nb", ">j", "\t|a\n\tb"},
		{">ip", "|a\nb\n\nc", ">ip", "\t|a\n\tb\n\nc"},
		{"g~w", "|abC d", "g~w", "|ABc d"},
		{"gUiw", "a b|cd e", "gUiw", "a |BCD e"},
		{"guu", "A|BC", "guu", "a|bc"},
		{"gUU", "a|bc", "gUU", "A|BC"},
		{"g~~", "a|Bc", "g~~", "A|bC"},
		{"g?w", "|abc", "g?w", "|nop"},
		{"~", "|abc", "~", "A|bc"},
		{"3~", "|abcd", "3~", "ABC|d"},
		{"J", "|a\n  b", "J", "a| b"},
		{"J empty", "|a\n", "J", "|a"},
		{"3J", "|a\nb\nc\nd", "3J", "a b| c\nd"},
		{"gJ", "|a\n  b", "gJ", "a|  b"},
		{"J paren", "|f(\n)", "J", "f(|)"},
		{"r", "|abc", "rx", "|xbc"},
		{"3r", "|abcd", "3rx", "xx|xd"},
		{"r too many", "|ab", "3rx", "|ab"},
		{"r<CR>", "a|bc", "r<CR>", "a\n|c"},
		{"dv", "|abc", "dvl", "|c"},
		{"dve", "|abc d", "dve", "|c d"},
		{"dVw", "|a b\nc", "dVw", "|c"},
		{"d<C-v>j", "|ab\ncd", "d<C-v>j", "|b\nd"},
		{"=", "{\n|x\n}", "=j", "{\n\t|x\n}"},
		{"<C-a>", "lda #|$0f", "<C-a>", "lda #$1|0"},
		{"<C-a> hex upper", "|$FF", "<C-a>", "$10|0"},
		{"<C-x> hex wraps", "|$00", "<C-x>", "$f|f"},
		{"<C-a> bin", "|%0011", "<C-a>", "%010|0"},
		{"<C-x> bin wraps", "|%00", "<C-x>", "%1|1"},
		{"<C-a> dec", "x |9", "<C-a>", "x 1|0"},
		{"5<C-a>", "|x 10 y", "5<C-a>", "x 1|5 y"},
		{"<C-x> negative", "|0", "<C-x>", "-|1"},
		{"<C-a> neg", "|-5", "10<C-a>", "|5"},
		{"<C-a> 0x", "|0x0f", "<C-a>", "0x1|0"},
		{"<C-a> after cursor", "|poke 53280,0", "<C-a>", "poke 5328|1,0"},
		{"<C-a> none", "|abc", "<C-a>", "|abc"},
		{"<C-a> leading zero", "|007", "<C-a>", "00|8"},
	})
}

func TestCommandsInsert(t *testing.T) {
	runKeyCases(t, []keyCase{
		{"i", "a|b", "ix<Esc>", "a|xb"},
		{"a", "a|b", "ax<Esc>", "ab|x"},
		{"I", "  a|b", "Ix<Esc>", "  |xab"},
		{"A", "a|b", "Ax<Esc>", "ab|x"},
		{"gI", "  a|b", "gIx<Esc>", "|x  ab"},
		{"o", "a|b\nc", "ox<Esc>", "ab\n|x\nc"},
		{"o indent", "  a|b", "ox<Esc>", "  ab\n  |x"},
		{"O", "a\n|b", "Ox<Esc>", "a\n|x\nb"},
		{"3i", "|a", "3ix<Esc>", "xx|xa"},
		{"2o", "|a", "2ox<Esc>", "a\nx\n|x"},
		{"R", "|abc", "Rxy<Esc>", "x|yc"},
		{"R past end", "a|b", "Rxyz<Esc>", "axy|z"},
		{"R backspace", "|abc", "Rxy<BS><BS>z<Esc>", "|zbc"},
		{"<BS>", "ab|", "a<BS><BS><Esc>", "|"},
		{"<C-w>", "foo bar|", "a<C-w><Esc>", "foo| "},
		{"<C-u>", "foo bar|", "a<C-u><Esc>", "|"},
		{"<C-u> to start", "foo |", "Abar<C-u><Esc>", "foo| "},
		{"<C-t>", "|a", "i<C-t><Esc>", "|\ta"},
		{"<C-d>", "\t|a", "i<C-d><Esc>", "|a"},
		{"<CR>", "a|b", "i<CR><Esc>", "a\n|b"},
		{"<C-r>", "|a", "ylA<C-r>\"<Esc>", "a|a"},
		{"<C-a> last insert", "|", "ifoo<Esc>o<C-a><Esc>", "foo\nfo|o"},
		{"<C-y>", "abc\n|", "a<C-y><C-y><Esc>", "abc\na|b"},
		{"<C-o>", "|abc", "ix<C-o>$y<Esc>", "xab|yc"},
		{"<C-v><Tab>", "|a", "i<C-v><Tab><Esc>", "|\ta"},
		{"<Left> in insert", "ab|", "a<Left>x<Esc>", "a|xb"},
		{"expandtab", "|a", "i<Tab><Esc>", "|\ta"},
	})
}

func TestDotRepeat(t *testing.T) {
	runKeyCases(t, []keyCase{
		{"dw .", "|a b c d", "dw.", "|c d"},
		{"dw 2.", "|a b c d e", "dw2.", "|d e"},
		{"3dw then .", "|a b c d e f g", "2dw.", "|e f g"},
		{"x .", "|abcd", "x..", "|d"},
		{"ciw .", "|a b", "ciwx<Esc>w.", "x |x"},
		{"A .", "|a\nb", "A;<Esc>j.", "a;\nb|;"},
		{"o .", "|a", "ox<Esc>.", "a\nx\n|x"},
		{"3i .", "|", "2ix<Esc>.", "xx|xx"},
		{". with count", "|", "ix<Esc>3.", "xx|xx"},
		{">> .", "|a", ">>.", "\t\t|a"},
		{"J .", "|a\nb\nc", "J.", "a b| c"},
		{"r .", "|abc", "rxl.", "x|xc"},
		{"~ .", "|abc", "~.", "AB|c"},
		{"p .", "|a", "yl..", "|a"},
		{"p repeat", "|a", "ylp.", "aa|a"},
		{"visual d .", "|abcdef", "vld.", "|ef"},
		{"V> .", "|a\nb", "V>j.", "\ta\n\t|b"},
		{"<C-a> .", "|1", "<C-a>.", "|3"},
		{"cw dot count", "|a b c", "cwx<Esc>w2.", "x |x"},
		{"motion not repeated", "|abc", "x$.", "|b"},
	})
}

func TestUndoRedo(t *testing.T) {
	runKeyCases(t, []keyCase{
		{"u dw", "|foo bar", "dwu", "|foo bar"},
		{"u insert", "a|b", "ixyz<Esc>u", "a|b"},
		{"u ciw", "a |bc d", "ciwxy<Esc>u", "a |bc d"},
		{"u 2", "|abc", "xxu", "|bc"},
		{"2u", "|abc", "xx2u", "|abc"},
		{"<C-r>", "|abc", "xxuu<C-r>", "|bc"},
		{"u nothing", "|a", "u", "|a"},
		{"u o", "|a", "ox<Esc>u", "|a"},
		{"u 3J", "|a\nb\nc", "3Ju", "|a\nb\nc"},
		{"u >>", "|a\nb", "2>>u", "|a\nb"},
		{"u count insert", "|", "3ix<Esc>u", "|"},
		{"u p", "|a", "yyPu", "|a"},
		{"u dot", "|a b c", "dw.u", "|b c"},
	})
}

func TestVisual(t *testing.T) {
	runKeyCases(t, []keyCase{
		{"vd", "|abc", "vld", "|c"},
		{"v$d", "a|bc\nd", "v$d", "a|d"},
		{"vy", "|abc", "vlyP", "a|babc"},
		{"vjd", "a|b\ncd", "vjd", "|a"},
		{"Vd", "a\n|b\nc", "Vd", "a\n|c"},
		{"Vjd", "|a\nb\nc", "Vjd", "|c"},
		{"Vy p", "|a\nb", "Vyp", "a\n|a\nb"},
		{"vc", "|abc", "vlcx<Esc>", "|xc"},
		{"Vc", "  |a\nb", "Vcx<Esc>", "  |x\nb"},
		{"v~", "|abc", "vl~", "|ABc"},
		{"vU", "|abc", "vlU", "|ABc"},
		{"vu", "|ABC", "vlu", "|abC"},
		{"v>", "|a\nb", "vj>", "\t|a\n\tb"},
		{"v3>", "|a", "v3>", "\t\t\t|a"},
		{"vJ", "|a\nb\nc", "VjjJ", "a b| c"},
		{"vr", "|abc", "vlrx", "|xxc"},
		{"vp", "|ab cd", "yiwwviwp", "ab a|b"},
		{"vp register swap", "|ab cd", "yiwwviwp0P", "c|dab ab"},
		{"viw", "a b|cd e", "viwd", "a | e"},
		{"vaw", "a b|cd e", "vawd", "a |e"},
		{"viw extend", "|ab cd ef", "viwiwiwd", "| ef"},
		{"vi(", "f(a|b)", "vi(d", "f(|)"},
		{"vip", "|a\nb\n\nc", "vipd", "|\nc"},
		{"o", "a|bcd", "vllohd", "|"},
		{"gv", "|abc", "vl<Esc>gvd", "|c"},
		{"v esc", "|abc", "vl<Esc>", "a|bc"},
		{"v V switch", "|ab\nc", "vVd", "|c"},
		{"block d", "|abc\ndef", "<C-v>jld", "|c\nf"},
		{"block I", "|abc\ndef", "<C-v>jIx<Esc>", "|xabc\nxdef"},
		{"block A", "|abc\ndef", "<C-v>jAx<Esc>", "a|xbc\ndxef"},
		{"block $A", "|ab\ndef", "<C-v>j$Ax<Esc>", "ab|x\ndefx"},
		{"block c", "|abc\ndef", "<C-v>jlcx<Esc>", "|xc\nxf"},
		{"block y p", "|ab\ncd", "<C-v>jy$p", "ab|a\ncdc"},
		{"block r", "|abc\ndef", "<C-v>jlrx", "|xxc\nxxf"},
		{"block D", "a|bc\ndef", "<C-v>jD", "|a\nd"},
		{"block short line I", "|abc\n\ndef", "<C-v>jjlIx<Esc>", "|xabc\nx\nxdef"},
		{"block A short line pads", "|abc\n\ndef", "<C-v>jjllAx<Esc>", "abc|x\n   x\ndefx"},
		{"v<C-a>", "|1\n1\n1", "VG<C-a>", "|2\n2\n2"},
		{"vg<C-a>", "|0\n0\n0", "VGg<C-a>", "|1\n2\n3"},
		{"v :", "|a", "v:", "|a"},
		{"v *", "|ab x ab", "vl*", "ab x |ab"},
	})
}

func TestRegistersAndMacros(t *testing.T) {
	runKeyCases(t, []keyCase{
		{"named", "|a b", `"ayiww"ap`, "a b|a"},
		{"append", "|a b", `"ayiww"Ayiw$"ap`, "a ba|b"},
		{"black hole", "|a b", `yiww"_dw0P`, "|aa "},
		{"numbered", "|a\nb\nc", `dddd"2p`, "c\n|a"},
		{"numbered dot", "|a\nb\nc\nd", `dddddd"1p..`, "d\nc\nb\n|a"},
		{"small delete", "|ab", `x"-p`, "b|a"},
		{"yank 0", "|a b", `yiwwdiw"0P`, "a|a "},
		{"clipboard", "|ab", `"+yl$"+p`, "ab|a"},
		{"macro", "|a\nb\nc", "qqA;<Esc>jq2@q", "a;\nb;\nc|;"},
		{"macro @@", "|1\n1\n1", "qq<C-a>jq@q@@", "2\n2\n|2"},
		{"macro stops on error", "|ab\ncd", "qqxlq5@q", "|\ncd"},
		{"marks", "a\n|b\nc", "majd'a", "|a"},
		{"mark backtick", "a\nb|c\nd", "majd`a", "a\n|b\nd"},
		{"mark d'", "|a\nb\nc\nd", "majjd'a", "|d"},
		{"jump back", "|a\nb\nc", "G''", "|a\nb\nc"},
		{"jump <C-o>", "|a\nb\nc", "G<C-o>", "|a\nb\nc"},
		{"jump <C-o><Tab>", "|a\nb\nc", "G<C-o><Tab>", "a\nb\n|c"},
	})
}

func TestScrollCommands(t *testing.T) {
	m, h := newMachine(t, "|"+lines(100))
	h.rows = 10
	for _, k := range ParseKeys("<C-d>", "") {
		m.Feed(k)
	}
	if line := m.lineOf(m.cur()); line != 5 || h.top != 5 {
		t.Fatalf("<C-d>: line %d top %d", line, h.top)
	}
	for _, k := range ParseKeys("<C-f>", "") {
		m.Feed(k)
	}
	if h.top != 13 {
		t.Fatalf("<C-f>: top %d", h.top)
	}
	for _, k := range ParseKeys("50Gzt", "") {
		m.Feed(k)
	}
	if h.top != 49 {
		t.Fatalf("zt: top %d", h.top)
	}
	for _, k := range ParseKeys("zz", "") {
		m.Feed(k)
	}
	if h.top != 44 {
		t.Fatalf("zz: top %d", h.top)
	}
}

func lines(n int) string {
	s := ""
	for i := 0; i < n; i++ {
		s += "line\n"
	}
	return s
}

func TestIDECommands(t *testing.T) {
	for _, tc := range []struct{ keys, name, args string }{
		{"K", "help", ""},
		{"gd", "definition", ""},
		{"ZZ", "xit", ""},
		{"<C-w>v", "wincmd", "v"},
		{"<C-w><C-w>", "wincmd", "w"},
	} {
		m, h := newMachine(t, "|abc")
		for _, k := range ParseKeys(tc.keys, "") {
			m.Feed(k)
		}
		if len(h.cmds) != 1 || h.cmds[0].Name != tc.name || h.cmds[0].Args != tc.args {
			t.Errorf("%s: %+v", tc.keys, h.cmds)
		}
	}
}

func TestModes(t *testing.T) {
	m, _ := newMachine(t, "|abc")
	check := func(keys string, mode Mode, shape Shape) {
		t.Helper()
		for _, k := range ParseKeys(keys, "") {
			m.Feed(k)
		}
		if m.Mode() != mode || m.Shape() != shape {
			t.Errorf("after %q: mode %v shape %v", keys, m.Mode(), m.Shape())
		}
	}
	check("", Normal, ShapeBlock)
	check("d", OpPending, ShapeUnderline)
	check("<Esc>", Normal, ShapeBlock)
	check("i", Insert, ShapeBar)
	check("<Esc>R", Replace, ShapeUnderline)
	check("<Esc>v", Visual, ShapeBlock)
	check("V", VisualLine, ShapeBlock)
	check("<C-v>", VisualBlock, ShapeBlock)
	check("<Esc>", Normal, ShapeBlock)
	check("2", Normal, ShapeBlock)
	if m.ShowCmd() != "2" {
		t.Errorf("showcmd %q", m.ShowCmd())
	}
}

func TestMultipleCarets(t *testing.T) {
	m, h := newMachine(t, "|ab\ncd")
	h.sels = append(h.sels, h.sels[0])
	h.sels[1].Anchor, h.sels[1].Head = 3, 3
	for _, k := range ParseKeys("lix<Esc>", "") {
		m.Feed(k)
	}
	if got := string(h.buf.Bytes()); got != "axb\ncxd" {
		t.Fatalf("text %q", got)
	}
	if len(h.sels) != 2 {
		t.Fatalf("carets %d", len(h.sels))
	}
	m.Feed(Key{R: KeyEsc})
	if len(h.sels) != 1 {
		t.Fatalf("Esc kept %d carets", len(h.sels))
	}
}
