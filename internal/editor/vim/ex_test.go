package vim

import (
	"strings"
	"testing"
	"time"
)

func TestSubstitute(t *testing.T) {
	runKeyCases(t, []keyCase{
		{"s", "|foo foo\nfoo", ":s/foo/bar/<CR>", "|bar foo\nfoo"},
		{"s g", "|foo foo\nfoo", ":s/foo/bar/g<CR>", "|bar bar\nfoo"},
		{"%s", "|a\nb a\na", ":%s/a/x/<CR>", "x\nb x\n|x"},
		{"%s cursor first non-blank", "|a\n  a", ":%s/a/x/<CR>", "x\n  |x"},
		{"range", "|a\na\na\na", ":2,3s/a/b/<CR>", "a\nb\n|b\na"},
		{"dot range", "a\n|a\na", ":.,$s/a/b/<CR>", "a\nb\n|b"},
		{"relative", "|a\na\na", ":.+1s/a/b/<CR>", "a\n|b\na"},
		{"group", "|ab", `:s/\(a\)\(b\)/\2\1/<CR>`, "|ba"},
		{"very magic", "|ab", `:s/\v(a)(b)/\2\1/<CR>`, "|ba"},
		{"ampersand", "|ab", ":s/a/[&]/<CR>", "|[a]b"},
		{"escaped ampersand", "|ab", `:s/a/\&/<CR>`, "|&b"},
		{"newline", "|a,b", `:s/,/\r/<CR>`, "a\n|b"},
		{"join lines", "|a\nb\nc", `:%s/\n//<CR>`, "|abc"},
		{"upper", "|abc def", `:s/\w\+/\u&/g<CR>`, "|Abc Def"},
		{"upper all", "|abc def", `:s/abc/\U&/<CR>`, "|ABC def"},
		{"upper until e", "|ab", `:s/\(a\)\(b\)/\U\1\e\2/<CR>`, "|Ab"},
		{"lower", "|ABC", `:s/.*/\L&/<CR>`, "|abc"},
		{"other delimiter", "|a/b", ":s#/#-#<CR>", "|a-b"},
		{"escaped delimiter", "|a/b", `:s/\//-/<CR>`, "|a-b"},
		{"delimiter in replacement", "|a-b", `:s/-/\//<CR>`, "|a/b"},
		{"no replacement", "|abc", ":s/b<CR>", "|ac"},
		{"empty pattern is last search", "|ab ab", "/b<CR>0:s//x/<CR>", "|ax ab"},
		{"tilde", "|a b a b", ":s/a/x/<CR>:s/b/~y/<CR>", "|x xy a b"},
		{"amp repeat", "|a a\na a", ":s/a/x/<CR>j:&<CR>", "x a\n|x a"},
		{"amp amp keeps flags", "|a a\na a", ":s/a/x/g<CR>j:&&<CR>", "x x\n|x x"},
		{"normal amp", "|a a\na a", ":s/a/x/<CR>j&", "x a\n|x a"},
		{"g amp", "|a a\na a", ":s/a/x/g<CR>g&", "x x\n|x x"},
		{"count", "|a\na\na\na", ":s/a/b/ 2<CR>", "b\n|b\na\na"},
		{"ignore case flag", "|ABC", ":s/b/x/i<CR>", "|AxC"},
		{"case flag", "|aBc", ":set ic<CR>:s/b/x/I<CR>", "|aBc"},
		{"ignorecase", "|ABC", ":set ic<CR>:s/b/x/<CR>", "|AxC"},
		{"smartcase", "|bB", ":set ic scs<CR>:s/B/x/<CR>", "|bx"},
		{"e flag", "|abc", ":s/z/x/e<CR>", "|abc"},
		{"n flag counts", "|aaa", ":s/a/x/gn<CR>", "|aaa"},
		{"empty match g", "|abc", ":s/x*/-/g<CR>", "|-a-b-c-"},
		{"zs", "|foobar", `:s/foo\zsbar/X/<CR>`, "|fooX"},
		{"ze", "|foobar", `:s/foo\zebar/X/<CR>`, "|Xbar"},
		{"tab", "|a b", `:s/ /\t/<CR>`, "|a\tb"},
		{"visual range", "a\n|b\nc\nd", "Vj:s/./x/<CR>", "a\nx\n|x\nd"},
		{"bar separates", "|ab", ":s/a/x/|s/b/y/<CR>", "|xy"},
		{"alternation", "|ab", `:s/a\|b/x/g<CR>`, "|xx"},
		{"undo is one step", "|a\na\na", ":%s/a/b/<CR>u", "|a\na\na"},
		{"many", "|" + strings.Repeat("a", 300), ":s/a/b/g<CR>", "|" + strings.Repeat("b", 300)},
		{"confirm yes no", "|a a a", ":s/a/x/gc<CR>yny", "|x a x"},
		{"confirm all", "|a a a", ":s/a/x/gc<CR>a", "|x x x"},
		{"confirm last", "|a a a", ":s/a/x/gc<CR>nl", "|a x a"},
		{"confirm quit", "|a a a", ":s/a/x/gc<CR>yq", "|x a a"},
		{"confirm undo", "|a a a", ":s/a/x/gc<CR>yyqu", "|a a a"},
		{"gdefault", "|a a", ":set gd<CR>:s/a/x/<CR>", "|x x"},
		{"gdefault g", "|a a", ":set gd<CR>:s/a/x/g<CR>", "|x a"},
		{"multibyte", "|zażółć", ":s/ż/z/<CR>", "|zazółć"},
	})
}

func TestSubstituteErrors(t *testing.T) {
	for _, tc := range []struct {
		text, keys string
		id         MsgID
	}{
		{"abc", ":s/z/x/<CR>", MsgPatternNotFound},
		{"abc", `:s/\(a\)\1/x/<CR>`, MsgPatternBackref},
		{"abc", `:s/a\@=/x/<CR>`, MsgPatternLookaround},
		{"abc", ":s<CR>", MsgNoPrevSubstitute},
		{"abc", ":&&<CR>", MsgNoPrevSubstitute},
		{"abc", `:s/a/\=1/<CR>`, MsgNotSupported},
		{"abc", ":s/a/b/ x<CR>", MsgTrailing},
		{"abc", ":5s/a/b/<CR>", MsgInvalidRange},
		{"abc", ":frobnicate<CR>", MsgNotEditorCommand},
		{"abc", ":echo 1<CR>", MsgNotSupported},
		{"abc", ":!ls<CR>", MsgNotSupported},
		{"abc", ":set nosuchoption<CR>", MsgUnknownOption},
		{"abc", ":'zd<CR>", MsgMarkNotSet},
	} {
		m, _ := newMachine(t, "|"+tc.text)
		for _, k := range ParseKeys(tc.keys, "") {
			m.Feed(k)
		}
		msg, ok := m.TakeMsg()
		if !ok || msg.ID != tc.id {
			t.Errorf("%q: message %+v, want id %d", tc.keys, msg, tc.id)
		}
		if got := marked(m); got != "|"+tc.text {
			t.Errorf("%q changed the text: %q", tc.keys, got)
		}
		if m.Mode() != Normal {
			t.Errorf("%q: mode %d", tc.keys, m.Mode())
		}
	}
}

func TestExCommands(t *testing.T) {
	runKeyCases(t, []keyCase{
		{"goto line", "|a\nb\n  c", ":3<CR>", "a\nb\n  |c"},
		{"goto last", "|a\nb\nc", ":$<CR>", "a\nb\n|c"},
		{"goto relative", "|a\nb\nc", ":+2<CR>", "a\nb\n|c"},
		{"goto search", "|a\nb\nc", ":/c/<CR>", "a\nb\n|c"},
		{"goto backward search", "a\nb\n|c", ":?a?<CR>", "|a\nb\nc"},
		{"delete", "a\n|b\nc", ":d<CR>", "a\n|c"},
		{"delete range", "|a\nb\nc\nd", ":2,3d<CR>", "a\n|d"},
		{"delete count", "|a\nb\nc\nd", ":d 2<CR>", "|c\nd"},
		{"delete glued count", "|a\nb\nc\nd", ":d3<CR>", "|d"},
		{"delete register", "|a\nb", ":d x<CR>\"xp", "b\n|a"},
		{"delete mark range", "|a\nb\nc\nd", "jmajmb:'a,'bd<CR>", "a\n|d"},
		{"semicolon", "|a\nb\nc\nd\ne", ":2;+1d<CR>", "a\n|d\ne"},
		{"yank put", "|a\nb", ":y<CR>:$put<CR>", "a\nb\n|a"},
		{"put above", "a\n|b", ":y<CR>:put!<CR>", "a\n|b\nb"},
		{"put zero", "a\n|b", ":y<CR>:0put<CR>", "|b\na\nb"},
		{"put charwise as lines", "|ab", "yl:put<CR>", "ab\n|a"},
		{"move down", "|a\nb\nc", ":m$<CR>", "b\nc\n|a"},
		{"move up", "a\nb\n|c", ":m0<CR>", "|c\na\nb"},
		{"move range", "|a\nb\nc\nd", ":1,2m3<CR>", "c\na\n|b\nd"},
		{"move onto itself", "|a\nb\nc", ":1,2m1<CR>", "|a\nb\nc"},
		{"copy", "|a\nb", ":t$<CR>", "a\nb\n|a"},
		{"copy range", "|a\nb\nc", ":1,2co0<CR>", "a\n|b\na\nb\nc"},
		{"copy dot", "|a\nb", ":t.<CR>", "a\n|a\nb"},
		{"join", "|a\nb\nc", ":j<CR>", "|a b\nc"},
		{"join range", "|a\nb\nc", ":1,3j<CR>", "|a b c"},
		{"join bang", "|a\n  b", ":j!<CR>", "|a  b"},
		{"shift right", "|a\nb", ":><CR>", "\t|a\nb"},
		{"shift twice", "|a", ":>><CR>", "\t\t|a"},
		{"shift left range", "\ta\n|\tb", ":%<<CR>", "a\n|b"},
		{"shift count", "|a\nb\nc", ":> 2<CR>", "\ta\n\t|b\nc"},
		{"normal", "|a\nb", ":normal Ax<CR>", "a|x\nb"},
		{"normal range", "|a\nb\nc", ":%norm Ax<CR>", "ax\nbx\nc|x"},
		{"normal bang no maps", "|a", ":nnoremap x dd<CR>:norm! x<CR>", "|"},
		{"normal uses maps", "|a\nb", ":nnoremap x dd<CR>:norm x<CR>", "|b"},
		{"normal unfinished insert", "|a", ":norm ix<CR>", "|xa"},
		{"normal dot repeat", "|a\nb", ":norm Ax<CR>j.", "ax\nb|x"},
		{"normal undo one step", "|a\nb", ":%norm Ax<CR>u", "|a\nb"},
		{"undo redo", "|abc", "x:u<CR>:red<CR>", "|bc"},
		{"mark", "a\n|b\nc", ":k x<CR>gg'x", "a\n|b\nc"},
		{"mark glued", "a\n|b\nc", ":kx<CR>gg'x", "a\n|b\nc"},
		{"mark range", "a\n|b\nc", ":3mark y<CR>gg'y", "a\nb\n|c"},
		{"sort", "|c\na\nb", ":sort<CR>", "|a\nb\nc"},
		{"sort reverse", "|a\nc\nb", ":sort!<CR>", "|c\nb\na"},
		{"sort numbers", "|x10\nx9\nx100", ":sort n<CR>", "|x9\nx10\nx100"},
		{"sort hex", "|$ff\n$0a\n$10", ":sort x<CR>", "|$0a\n$10\n$ff"},
		{"sort unique", "|b\na\nb\na", ":sort u<CR>", "|a\nb"},
		{"sort ignore case", "|b\nA\na\nB", ":sort i<CR>", "|A\na\nb\nB"},
		{"sort range", "c\n|b\na\nz", ":2,3sort<CR>", "c\n|a\nb\nz"},
		{"sort after pattern", "|x3 b\nx1 c\nx2 a", `:sort /x\d /<CR>`, "|x2 a\nx3 b\nx1 c"},
		{"sort on match", "|b x3\na x1\nc x2", `:sort /\d/ r<CR>`, "|a x1\nc x2\nb x3"},
		{"sort numbers after pattern", "|a=10\nb=9\nc=100", ":sort n /=/<CR>", "|b=9\na=10\nc=100"},
		{"sort no match first", "|z\nb2\na1", `:sort /\d/ r<CR>`, "|z\na1\nb2"},
		{"sort reverse no match last", "|z\nb2\na1", `:sort! /\d/ r<CR>`, "|b2\na1\nz"},
		{"sort last search", "|b2\na3\nc1", `/\d<CR>:sort // r<CR>`, "|c1\nb2\na3"},
		{"sort hex labels", "|lda $20\nlda $0f\nlda $ff", ":sort x /\\$/<CR>", "|lda $0f\nlda $20\nlda $ff"},
		{"retab", "|\tab", ":set et<CR>:retab<CR>", "|        ab"},
		{"retab bang", "|        ab", ":retab!<CR>", "|\tab"},
		{"nohlsearch", "|ab", "/b<CR>:noh<CR>", "a|b"},
		{"set shiftwidth", "|a", ":set sw=4 et<CR>>>", "    |a"},
		{"set several", "|a", ":set shiftwidth=2 expandtab<CR>>>", "  |a"},
		{"bare colon", "|a\nb", ":<CR>", "|a\nb"},
		{"count colon", "|a\nb\nc", "2:d<CR>", "|c"},
		{"cmd history", "|a\na\na", ":s/a/b/<CR>j:<Up><CR>", "b\n|b\na"},
		{"at colon", "|a\na\na", ":s/a/b/<CR>j@:", "b\n|b\na"},
		{"at colon twice", "|a\na\na", ":s/a/b/<CR>j@:j@@", "b\nb\n|b"},
		{"whole line comment", "|a", `:" comment<CR>`, "|a"},
		{"leading colons", "|a\nb", "::2<CR>", "a\n|b"},
	})
}

func TestGlobal(t *testing.T) {
	runKeyCases(t, []keyCase{
		{"g d", "|a1\nb\na2\nc", ":g/a/d<CR>", "b\n|c"},
		{"v d", "|a1\nb\na2\nc", ":v/a/d<CR>", "a1\n|a2"},
		{"g bang", "|a1\nb\na2\nc", ":g!/a/d<CR>", "a1\n|a2"},
		{"g s", "|ax\nb\nax", ":g/a/s/x/y/<CR>", "ay\nb\n|ay"},
		{"g normal", "|a\nb\na", ":g/a/norm Ax<CR>", "ax\nb\na|x"},
		{"g m0 reverses", "|a\nb\nc", ":g/^/m0<CR>", "|c\nb\na"},
		{"g t$", "|a\nb\na", ":g/a/t$<CR>", "a\nb\na\na\n|a"},
		{"g range", "|a\na\na\na", ":2,3g/a/s/a/b/<CR>", "a\nb\n|b\na"},
		{"g deletes next", "|a\nx\na\nx", ":g/a/+1d<CR>", "a\n|a"},
		{"g deletes marked", "|a\na\nb\nc", ":g/a/.,+1d<CR>", "|b\nc"},
		{"g deletes all", "|a\na\na\nb", ":g/a/.,+1d<CR>", "|"},
		{"g join", "|a\nb\na\nb", ":g/a/j<CR>", "a b\n|a b"},
		{"g join cursor", "|a\nb\n x\nb", ":g/x/j<CR>", "a\nb\n |x b"},
		{"g empty pattern", "|a\nb", "/b<CR>:g//d<CR>", "|a"},
		{"g other delimiter", "|a/b\nc", ":g#/#d<CR>", "|c"},
		{"g undo", "|a\nb\na", ":g/a/d<CR>u", "|a\nb\na"},
		{"g bar", "|a\nb", ":g/a/s/a/x/|s/x/y/<CR>", "|y\nb"},
		{"g blank lines", "|a\n\nb\n\n", ":g/^$/d<CR>", "a\n|b"},
	})
}

func TestSearchCmdLine(t *testing.T) {
	runKeyCases(t, []keyCase{
		{"search", "|abc abc", "/c<CR>", "ab|c abc"},
		{"search again", "|abc abc", "/c<CR>n", "abc ab|c"},
		{"backward", "abc ab|c", "?a<CR>", "abc |abc"},
		{"count", "|a a a", "2/a<CR>", "a a |a"},
		{"offset e", "|x abc", "/abc/e<CR>", "x ab|c"},
		{"offset line", "|a\nb\nc", "/b/+1<CR>", "a\nb\n|c"},
		{"empty repeats", "|a a a", "/a<CR>/<CR>", "a a |a"},
		{"backspace cancels", "|ab", "/<BS>x", "|b"},
		{"escape cancels", "|ab", "/b<Esc>", "|ab"},
		{"history", "|a b a b", "/b<CR>/a<CR>/<Up><Up><CR>", "a b a |b"},
		{"ctrl-u", "|abc", "/xy<C-u>c<CR>", "ab|c"},
		{"ctrl-w", "|abc", "/x y<C-w><C-w>c<CR>", "ab|c"},
		{"left insert", "|abc", "/c<Left>b<CR>", "a|bc"},
		{"ctrl-r word", "|ab x ab", "/<C-r><C-w><CR>", "ab x |ab"},
		{"ctrl-r register", "|ab x ab", "yiw/<C-r>0<CR>", "ab x |ab"},
		{"d search", "|abc def", "d/d<CR>", "|def"},
		{"c search", "|abc def", "c/d<CR>x<Esc>", "|xdef"},
		{"d search dot", "|a,b,c", "d/,<CR>.", "|,c"},
		{"d search cancel", "|abc", "d/b<Esc>x", "|bc"},
		{"visual search", "|abc def", "v/d<CR>d", "|ef"},
		{"incsearch then cancel", "|abc", "/c<Esc>", "|abc"},
		{"wrap", "a|b a", "/a<CR>", "ab |a"},
		{"wrap around", "ab |a", "/b<CR>", "a|b a"},
		{"nowrapscan", "ab |a", ":set nows<CR>/b<CR>", "ab |a"},
	})
}

func TestIncSearchMovesCursor(t *testing.T) {
	m, h := newMachine(t, "|abc abc")
	for _, k := range ParseKeys("/bc", "") {
		m.Feed(k)
	}
	if h.sels[0].Head != 1 {
		t.Fatalf("incsearch cursor %d", h.sels[0].Head)
	}
	kind, text, caret, ok := m.CmdLine()
	if !ok || kind != '/' || text != "bc" || caret != 2 || m.Mode() != CmdLine || m.Shape() != ShapeBar {
		t.Fatalf("cmdline %c %q %d %v", kind, text, caret, ok)
	}
	m.Feed(Key{R: KeyEsc})
	if h.sels[0].Head != 0 || m.Mode() != Normal {
		t.Fatalf("after Esc: %d mode %d", h.sels[0].Head, m.Mode())
	}
}

func TestCmdLineCompletion(t *testing.T) {
	m, _ := newMachine(t, "|a")
	m.sh.SetCommands([]string{"file.save", "build.run"})
	for _, k := range ParseKeys(":nohl<Tab>", "") {
		m.Feed(k)
	}
	if _, text, _, _ := m.CmdLine(); text != "nohlsearch" {
		t.Fatalf("completion %q", text)
	}
	m.Feed(Key{R: KeyEsc})
	for _, k := range ParseKeys(":set shiftw<Tab>", "") {
		m.Feed(k)
	}
	if _, text, _, _ := m.CmdLine(); text != "set shiftwidth" {
		t.Fatalf("option completion %q", text)
	}
	m.Feed(Key{R: KeyEsc})
	for _, k := range ParseKeys(":set noexp<Tab>", "") {
		m.Feed(k)
	}
	if _, text, _, _ := m.CmdLine(); text != "set noexpandtab" {
		t.Fatalf("no-option completion %q", text)
	}
	m.Feed(Key{R: KeyEsc})
	for _, k := range ParseKeys(":file.s<Tab>", "") {
		m.Feed(k)
	}
	if _, text, _, _ := m.CmdLine(); text != "file.save" {
		t.Fatalf("palette completion %q", text)
	}
	m.Feed(Key{R: KeyEsc})
	for _, k := range ParseKeys(":bn<Tab><Tab>", "") {
		m.Feed(k)
	}
	if _, text, _, _ := m.CmdLine(); text != "bnext" {
		t.Fatalf("single completion cycles to itself: %q", text)
	}
}

func TestExIDECommands(t *testing.T) {
	for _, tc := range []struct {
		keys string
		want Command
	}{
		{":w<CR>", Command{Name: "write"}},
		{":w!<CR>", Command{Name: "write", Bang: true}},
		{":w other.asm<CR>", Command{Name: "write", Args: "other.asm"}},
		{":wq<CR>", Command{Name: "wq"}},
		{":x<CR>", Command{Name: "xit"}},
		{":q<CR>", Command{Name: "quit"}},
		{":q!<CR>", Command{Name: "quit", Bang: true}},
		{":qa<CR>", Command{Name: "qall"}},
		{":wa<CR>", Command{Name: "wall"}},
		{":e main.asm<CR>", Command{Name: "edit", Args: "main.asm"}},
		{":e! <CR>", Command{Name: "edit", Bang: true}},
		{":sp<CR>", Command{Name: "split"}},
		{":vs<CR>", Command{Name: "vsplit"}},
		{":bn<CR>", Command{Name: "bnext"}},
		{":bp<CR>", Command{Name: "bprevious"}},
		{":bN<CR>", Command{Name: "bprevious"}},
		{":b 2<CR>", Command{Name: "buffer", Args: "2"}},
		{":ls<CR>", Command{Name: "buffers"}},
		{":bd<CR>", Command{Name: "bdelete"}},
		{":build<CR>", Command{Name: "build"}},
		{":make<CR>", Command{Name: "build"}},
		{":run<CR>", Command{Name: "run"}},
		{":debug<CR>", Command{Name: "debug"}},
		{":renumber 10 10<CR>", Command{Name: "renumber", Args: "10 10"}},
		{":dis $c000<CR>", Command{Name: "disassemble", Args: "$c000"}},
		{":h<CR>", Command{Name: "help"}},
		{":help :s<CR>", Command{Name: "help", Args: ":s"}},
		{":wincmd v<CR>", Command{Name: "wincmd", Args: "v"}},
		{":1,2w part.asm<CR>", Command{Name: "write", Args: "part.asm", Line1: 1, Line2: 2, Range: true}},
		{":file.save<CR>", Command{Name: "file.save", Palette: true}},
		{":FILE.SAVE<CR>", Command{Name: "file.save", Palette: true}},
		{":set novim<CR>", Command{Name: "vim", Args: "novim"}},
		{":set vim<CR>", Command{Name: "vim", Args: "vim"}},
		{":w|q<CR>", Command{Name: "write"}},
	} {
		m, h := newMachine(t, "|a\nb\nc")
		m.sh.SetCommands([]string{"file.save"})
		for _, k := range ParseKeys(tc.keys, "") {
			m.Feed(k)
		}
		if len(h.cmds) == 0 || h.cmds[0] != tc.want {
			t.Errorf("%q: %+v, want %+v", tc.keys, h.cmds, tc.want)
		}
	}
}

func TestExListings(t *testing.T) {
	for _, tc := range []struct {
		keys, want string
		id         MsgID
	}{
		{"yiw:reg<CR>", `"0   abc`, MsgList},
		{"yiw:reg a<CR>", "Type Name Content", MsgList},
		{"ma:marks<CR>", " a   1   0 abc", MsgList},
		{"G:jumps<CR>", "jump line", MsgList},
		{"x:changes<CR>", "change line", MsgList},
		{":g/b/p<CR>", "abc", MsgList},
		{":g/b/nu<CR>", "  1 abc", MsgList},
		{":p<CR>", "abc", MsgPrint},
		{":set ts?<CR>", "tabstop=8", MsgOption},
		{":set sw=3<CR>:set<CR>", "shiftwidth=3", MsgList},
		{":nnoremap x y<CR>:nmap<CR>", "n  x", MsgList},
		{":map<CR>", "", MsgNoMapping},
	} {
		m, _ := newMachine(t, "|abc\ndef")
		for _, k := range ParseKeys(tc.keys, "") {
			m.Feed(k)
		}
		msg, ok := m.TakeMsg()
		if !ok || msg.ID != tc.id || !strings.Contains(msg.S, tc.want) {
			t.Errorf("%q: %+v, want %d containing %q", tc.keys, msg, tc.id, tc.want)
		}
	}
	m, _ := newMachine(t, "|abc\ndef")
	for _, k := range ParseKeys(":=<CR>", "") {
		m.Feed(k)
	}
	if msg, _ := m.TakeMsg(); msg.ID != MsgLineNumber || msg.N != 2 {
		t.Errorf(":= %+v", msg)
	}
}

func TestMappings(t *testing.T) {
	runKeyCases(t, []keyCase{
		{"nmap", "|abc", ":nmap X dl<CR>X", "|bc"},
		{"nnoremap", "|abc", ":nnoremap X x<CR>X", "|bc"},
		{"noremap no recursion", "|abc", ":nnoremap x dl<CR>:nnoremap X x<CR>X", "|bc"},
		{"map recursive", "|abc", ":nnoremap Y x<CR>:nmap X Y<CR>X", "|bc"},
		{"map lhs in rhs", "|abc", ":nmap x lx<CR>x", "ab|c"},
		{"map lhs prefix of rhs", "|abc", ":nmap x xl<CR>x", "b|c"},
		{"leader", "|abc", `:nnoremap <lt>Leader>d x<CR>\d`, "|bc"},
		{"let mapleader", "|abc", `:let mapleader = ","<CR>:nnoremap <lt>Leader>d x<CR>,d`, "|bc"},
		{"space leader", "|abc", `:let mapleader = "\<Space>"<CR>:nnoremap <lt>Leader>d x<CR> d`, "|bc"},
		{"imap", "|", ":inoremap jk <lt>Esc><CR>iabjk", "a|b"},
		{"imap partial", "|", ":inoremap jk <lt>Esc><CR>iajx<Esc>", "aj|x"},
		{"vmap", "|abc", ":vnoremap X d<CR>vlX", "|c"},
		{"omap", "|abc def", ":onoremap X w<CR>dX", "|def"},
		{"nmap not in visual", "|abc", ":nnoremap Q x<CR>vQ<Esc>", "|abc"},
		{"count before map", "|abcd", ":nnoremap X x<CR>2X", "|cd"},
		{"map special keys", "|abc", ":nnoremap <lt>C-k> x<CR><C-k>", "|bc"},
		{"map multiple", "|a\nb\nc", ":nnoremap X ddj<CR>X", "b\n|c"},
		{"unmap", "|abc", ":nnoremap X x<CR>:nunmap X<CR>X", "|abc"},
		{"mapclear", "|abc", ":nnoremap X x<CR>:mapclear<CR>X", "|abc"},
		{"nop", "|abc", ":nnoremap x <lt>Nop><CR>x", "|abc"},
		{"map bar", "|abc", `:nnoremap X :s/a\<lt>Bar>b/x/g<lt>CR><CR>X`, "|xxc"},
		{"map bar ends map", "|abc", `:nnoremap X x|nmap Y X<CR>Y`, "|bc"},
		{"map ex command", "|a\nb", ":nnoremap X :d<lt>CR><CR>X", "|b"},
		{"map silent", "|abc", ":nnoremap <silent> X x<CR>X", "|bc"},
		{"map overrides", "|abc", ":nnoremap X x<CR>:nnoremap X $<CR>X", "ab|c"},
		{"map bang", "|", ":map! jj x<CR>ijj<Esc>", "|x"},
		{"arg not mapped", "|abc", ":nnoremap b x<CR>fb", "a|bc"},
		{"register not mapped", "|abc", `:nnoremap a x<CR>"ayl"ap`, "a|abc"},
		{"macro with map", "|abcd", ":nnoremap X x<CR>qqXq@q", "|cd"},
		{"dot after map", "|abcd", ":nnoremap X x<CR>X.", "|cd"},
		{"cmap", "|a\nb", ":cnoremap XX d<CR>:XX<CR>", "|b"},
	})
}

func TestMappingTimeout(t *testing.T) {
	m, _ := newMachine(t, "|abc")
	now := time.Unix(1000, 0)
	m.sh.Now = func() time.Time { return now }
	for _, k := range ParseKeys(":nnoremap xy dd<CR>x", "") {
		m.Feed(k)
	}
	due, ok := m.Deadline()
	if !ok || due.Sub(now) != time.Second {
		t.Fatalf("deadline %v %v", due, ok)
	}
	if marked(m) != "|abc" {
		t.Fatalf("x ran before the timeout: %q", marked(m))
	}
	m.Timeout()
	if marked(m) != "|bc" {
		t.Fatalf("after timeout: %q", marked(m))
	}
	if _, ok := m.Deadline(); ok {
		t.Fatal("still waiting")
	}
	// With notimeout the machine waits for the next key.
	for _, k := range ParseKeys(":set notimeout<CR>x", "") {
		m.Feed(k)
	}
	if _, ok := m.Deadline(); ok {
		t.Fatal("notimeout has a deadline")
	}
	m.Feed(charKey('y'))
	if marked(m) != "|" {
		t.Fatalf("xy: %q", marked(m))
	}
}

func TestRecursiveMapping(t *testing.T) {
	m, _ := newMachine(t, "|abc")
	for _, k := range ParseKeys(":nmap X Y<CR>:nmap Y X<CR>X", "") {
		m.Feed(k)
	}
	if msg, _ := m.TakeMsg(); msg.ID != MsgRecursiveMapping {
		t.Fatalf("message %+v", msg)
	}
	if marked(m) != "|abc" || m.Mode() != Normal {
		t.Fatalf("%q mode %d", marked(m), m.Mode())
	}
}

func TestMapErrors(t *testing.T) {
	sh := NewShared()
	for _, tc := range []struct {
		name, arg string
		bang      bool
		id        MsgID
	}{
		{"nunmap", "X", false, MsgNoMapping},
		{"nmap", "<expr> X Y", false, MsgNotSupported},
		{"nmapclear", "x", false, MsgTrailing},
		{"nunmap", "", false, MsgArgRequired},
		{"nmap", "x y", true, MsgTrailing},
	} {
		_, _, err := sh.mapCmd(tc.name, tc.bang, tc.arg)
		if err == nil || err.id != tc.id {
			t.Errorf("%s %q: %+v", tc.name, tc.arg, err)
		}
	}
}

func TestParseRangeAddrs(t *testing.T) {
	m, _ := newMachine(t, "a\nb\n|c\nd\ne")
	for _, tc := range []struct {
		in     string
		l1, l2 int
		n      int
	}{
		{"", 3, 3, 0},
		{"%", 1, 5, 2},
		{"1", 1, 1, 1},
		{"$", 5, 5, 1},
		{".", 3, 3, 1},
		{".+1", 4, 4, 1},
		{".-1", 2, 2, 1},
		{"+", 4, 4, 1},
		{"++", 5, 5, 1},
		{"-2", 1, 1, 1},
		{"1,3", 1, 3, 2},
		{"3,1", 1, 3, 2},
		{",$", 3, 5, 2},
		{"2,", 2, 3, 2},
		{"2;+1", 2, 3, 2},
		{"/e/", 5, 5, 1},
		{"?a?", 1, 1, 1},
		{"/d/,$", 4, 5, 2},
		{".5", 8, 8, 1},
	} {
		var c exCmd
		k, ok := m.parseRange(tc.in, &c)
		if tc.l2 > 5 {
			if ok {
				t.Errorf("%q: accepted %d,%d", tc.in, c.l1, c.l2)
			}
			continue
		}
		if !ok || k != len(tc.in) || c.l1 != tc.l1 || c.l2 != tc.l2 || c.addrs != tc.n {
			t.Errorf("%q: %v %d: %d,%d (%d), want %d,%d (%d)", tc.in, ok, k, c.l1, c.l2, c.addrs, tc.l1, tc.l2, tc.n)
		}
	}
}

func TestLookupEx(t *testing.T) {
	for in, want := range map[string]string{
		"s": "substitute", "su": "substitute", "se": "set", "g": "global", "v": "vglobal",
		"d": "delete", "de": "delete", "delm": "delmarks", "y": "yank", "pu": "put",
		"m": "move", "ma": "mark", "marks": "marks", "co": "copy", "t": "t", "j": "join",
		"ju": "jumps", "norm": "normal", "noh": "nohlsearch", "u": "undo", "red": "redo",
		"reg": "registers", "di": "display", "dis": "disassemble", "disp": "display",
		"w": "write", "wq": "wq", "x": "xit", "q": "quit", "qa": "qall", "e": "edit",
		"sp": "split", "vs": "vsplit", "bn": "bnext", "bp": "bprevious", "b": "buffer",
		"bu": "buffer", "bui": "build", "ls": "ls", "h": "help", "no": "noremap",
		"nn": "nnoremap", "ino": "inoremap", "ren": "renumber", "deb": "debug",
	} {
		if got, ok := lookupEx(in); !ok || got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	for _, in := range []string{"", "zz", "nor", "dele2"} {
		if got, ok := lookupEx(in); ok && in != "nor" {
			t.Errorf("%q found %q", in, got)
		}
	}
}

func TestExpandSub(t *testing.T) {
	for _, tc := range []struct{ pat, rep, text, want string }{
		{"b", "x", "abc", "axc"},
		{"b", `\\`, "abc", `a\c`},
		{"b", `[&]`, "abc", "a[b]c"},
		{`\(b\)`, `\0\1\2`, "abc", "abbc"},
		{"b", `\n`, "abc", "a\nc"},
		{`\w\+`, `\u\0`, "abc", "Abc"},
		{`\w\+`, `\U\0\E!`, "abc", "ABC!"},
		{`\w\+`, `\L\uABC`, "x", "Abc"},
	} {
		m, _ := newMachine(t, "|"+tc.text)
		for _, k := range ParseKeys(":s/"+tc.pat+"/"+tc.rep+"/<CR>", "") {
			m.Feed(k)
		}
		if got := string(m.buf.Bytes()); got != tc.want {
			t.Errorf("s/%s/%s/ on %q: %q, want %q", tc.pat, tc.rep, tc.text, got, tc.want)
		}
	}
}

func FuzzParseEx(f *testing.F) {
	for _, s := range []string{
		"s/a/b/g", "%s/\\(x\\)/\\1/gc", "1,$d", "'<,'>normal Ax", "g/x/s//y/|p", "v/^$/d",
		"/a/,/b/m0", "?x?+1t.", "set sw=4 et", "nnoremap <leader>x :d<CR>", "let mapleader=','",
		"3", "$-1,.+2>", "k a", "delm a-c", "sort! n", "&&", "~", "build", "dis $c000",
		"w|q", "norm! ihello", ".;+3j!", "\\/d", "*s/x/y/", "0put", "s#a#b#3", "reg abc",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 512 {
			return
		}
		m, h := newMachine(t, "|abc\ndef\n  ghi\n\njkl")
		m.sh.SetCommands([]string{"file.save"})
		m.setMark('<', 0)
		m.setMark('>', 5)
		m.exLine(s)
		if m.cf != nil {
			m.confirmKey(charKey('a'))
		}
		_ = h
		if n := m.buf.Len(); n > 1<<20 {
			t.Fatalf("text grew to %d", n)
		}
		sels, _ := h.Sels()
		for _, sel := range sels {
			if sel.Head < 0 || sel.Head > m.buf.Len() {
				t.Fatalf("cursor %d outside %d", sel.Head, m.buf.Len())
			}
		}
		if len(m.lms) != 0 || m.glob != nil || m.exDepth != 0 {
			t.Fatal("state left behind")
		}
	})
}
