package basic

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/syntax"
)

// body returns the tokenized text of the first line of a one line program.
func body(t *testing.T, d *Dialect, src string) []byte {
	t.Helper()
	prg, _, diags := Tokenize([]byte(src), Options{Dialect: d})
	if prg == nil || HasErrors(diags) {
		t.Fatalf("%q: %v", src, diags)
	}
	// load address, link, number, ... 0, 0, 0
	return prg[6 : len(prg)-3]
}

// The expected bytes below are what `petcat -wsimon` of VICE 3.10 writes
// (checked by hand with xxd), or for TSB the position of the word in the
// table "tabbef" of TSB/tsb_pt1.a (godot64/TSB) plus the $64 prefix.
func TestDialectTokens(t *testing.T) {
	cases := []struct {
		d    *Dialect
		src  string
		want []byte
	}{
		{Simons, "10 hires 0,1", []byte{0x64, 0x01, ' ', '0', ',', '1'}},
		{Simons, "10 colour 1", []byte{0x64, 0x1a, ' ', '1'}},
		{Simons, "10 print \"hi\":on error goto 100", []byte{0x99, ' ', '"', 'H', 'I', '"', ':', 0x64, 0x43, ' ', 0x89, ' ', '1', '0', '0'}},
		{Simons, "10 end proc", []byte{0x64, 0x34}},
		{Simons, "10 end loop", []byte{0x64, 0x36}},
		{Simons, "10 end", []byte{0x80}},
		{Simons, "10 global x", []byte{0x64, 0x2e, ' ', 'X'}},
		{Simons, "10 low col 3", []byte{0x64, 0x76, ' ', '3'}},
		{Simons, "10 loop", []byte{0x64, 0x3a}},
		{Simons, "10 local", []byte{0x64, 0x45}},
		{Simons, "10 at(1,2)", []byte{0x64, 0x28, '1', ',', '2', ')'}},
		{Simons, "10 line", []byte{0x64, 0x03}},
		{Simons, "10 lin", []byte{0x64, 0x59}},
		{Simons, "10 out", []byte{0x64, 0x7f}},
		{Simons, "10 mob off", []byte{0x64, 0x68}},
		{Simons, "10 inkey", []byte{0x64, 0x56}},
		{Simons, "10 on x goto 10", []byte{0x91, ' ', 'X', ' ', 0x89, ' ', '1', '0'}},
		// the words are only found in lower case, and not in quotes, REM or DATA
		{Simons, "10 rem hires", []byte{0x8f, ' ', 'H', 'I', 'R', 'E', 'S'}},
		{Simons, "10 data hires", []byte{0x83, ' ', 'H', 'I', 'R', 'E', 'S'}},
		{Simons, "10 print \"hires\"", []byte{0x99, ' ', '"', 'H', 'I', 'R', 'E', 'S', '"'}},
		// abbreviations: the last word in table order wins, and the dialect's follow BASIC V2
		{Simons, "10 pO", []byte{0x64, 0x5c}}, // POT, not POKE
		{V2, "10 pO", []byte{0x97}},           // POKE: the first word of the ROM table with these letters
		{Simons, "10 dO", []byte{0x64, 0x16}}, // DOWNW
		{Simons, "10 enD", []byte{0x64, 0x36}},
		{Simons, "10 hiR", []byte{0x64, 0x01}},
		// TSB: its own words in the slots Simons' BASIC does not use
		{TSB, "10 do", []byte{0x64, 0x22}},
		{TSB, "10 cls", []byte{0x64, 0x3c}},
		{TSB, "10 x!", []byte{0x64, 0x3d}},
		{TSB, "10 map", []byte{0x64, 0x3e}},
		{TSB, "10 d!", []byte{0x64, 0x54}},
		{TSB, "10 mob", []byte{0x64, 0x68}},
		{TSB, "10 hires", []byte{0x64, 0x01}},
		{Simons, "10 cls", []byte{'C', 'L', 'S'}}, // not a Simons' BASIC word
		// TSBneo puts MONITOR at 64 and moves the words behind it
		{TSBneo, "10 monitor", []byte{0x64, 0x40}},
		{TSBneo, "10 secure", []byte{0x64, 0x41}},
		{TSBneo, "10 mobcol", []byte{0x64, 0x42}},
		{TSBneo, "10 circle", []byte{0x64, 0x43}},
		{TSBneo, "10 color", []byte{0x64, 0x1a}},
		{TSB, "10 secure", []byte{0x64, 0x40}},
		// the unused slots are no words: ">>" is two V2 tokens
		{Simons, "10 x>>y", []byte{'X', 0xb1, 0xb1, 'Y'}},
	}
	for _, c := range cases {
		got := body(t, c.d, c.src)
		if !bytes.Equal(got, c.want) {
			t.Errorf("%s %q: got % x, want % x", c.d.ID, c.src, got, c.want)
		}
	}
}

func TestDialectTableShape(t *testing.T) {
	for _, d := range []*Dialect{Simons, TSB, TSBneo} {
		if len(d.words) < 120 || len(d.words) > 127+1 {
			t.Errorf("%s: %d slots", d.ID, len(d.words))
		}
		seen := map[string]int{}
		for i, w := range d.words {
			if w == "" {
				continue
			}
			if len(w) > maxKeywordText {
				t.Errorf("%s: %q is longer than maxKeywordText", d.ID, w)
			}
			if w != strings.ToLower(w) {
				t.Errorf("%s: %q is not lower case", d.ID, w)
			}
			if j, dup := seen[w]; dup {
				t.Errorf("%s: %q twice (%d and %d)", d.ID, w, j+1, i+1)
			}
			seen[w] = i
		}
	}
	// Spot checks of positions that the sources give.
	for _, c := range []struct {
		d   *Dialect
		sub byte
		w   string
	}{{Simons, 1, "hires"}, {Simons, 52, "end proc"}, {Simons, 67, "on error"}, {Simons, 121, "renumber"}, {Simons, 127, "out"},
		{TSB, 34, "do"}, {TSB, 127, "out"}, {TSBneo, 64, "monitor"}, {TSBneo, 128, "out"}} {
		if w, ok := c.d.WordFor(c.sub); !ok || w != c.w {
			t.Errorf("%s $64 %02x: %q, want %q", c.d.ID, c.sub, w, c.w)
		}
	}
	if _, ok := Simons.WordFor(34); ok {
		t.Error("Simons' slot 34 is unused")
	}
}

// Every word tokenizes to its own token and lists back as itself, unless an
// earlier word of the table is a prefix of it (the first match wins, as in
// the dialect's tokenizer).
func TestDialectRoundTrip(t *testing.T) {
	for _, d := range []*Dialect{Simons, TSB, TSBneo} {
		for _, w := range d.Words() {
			src := "10 " + w.Text + " 1\n"
			got := body(t, d, src)
			want := []byte{0x64, w.Sub, ' ', '1'}
			if !bytes.Equal(got, want) {
				shadow, ok := d.matchWord([]byte(w.Text), false)
				if ok && shadow.Sub < w.Sub && strings.HasPrefix(w.Text, shadow.Text) {
					continue
				}
				// BASIC V2 words that are parts of the word (go, on, to ...) are fine only
				// when the dialect word is still found first.
				t.Errorf("%s %q: got % x, want % x", d.ID, w.Text, got, want)
				continue
			}
			prg, _, _ := Tokenize([]byte(src), Options{Dialect: d})
			text, err := DetokenizeDialect(prg, d)
			if err != nil {
				t.Fatal(err)
			}
			if want := fmt.Sprintf("%5d %s 1\n", 10, w.Text); string(text) != want {
				t.Errorf("%s: listed %q, want %q", d.ID, text, want)
			}
		}
	}
}

func TestDialectProgramRoundTrip(t *testing.T) {
	src := "   10 hires 0,1\n   20 print \"hires\":on error goto 100\n   30 rem loop\n   40 end proc\n  100 low col 3:loop\n"
	prg, _, diags := Tokenize([]byte(src), Options{Dialect: Simons})
	if HasErrors(diags) {
		t.Fatal(diags)
	}
	text, err := DetokenizeDialect(prg, Simons)
	if err != nil {
		t.Fatal(err)
	}
	if string(text) != src {
		t.Errorf("listing:\n%s\nwant:\n%s", text, src)
	}
	again, _, _ := Tokenize(text, Options{Dialect: Simons})
	if !bytes.Equal(again, prg) {
		t.Error("tokenizing the listing again gives other bytes")
	}
	// BASIC V2 lists the prefix as petcat does.
	v2, _ := Detokenize(prg)
	if !strings.Contains(string(v2), "($64)") {
		t.Errorf("BASIC V2 listing: %q", v2)
	}
}

func TestDialectLineInfo(t *testing.T) {
	prg, lines, _ := Tokenize([]byte("10 hires 0,1\n20 end proc\n"), Options{Dialect: Simons})
	if len(lines) != 2 || lines[0].Address != 0x0801 || lines[0].Size != len("hires 0,1")-len("hires")+2+5 {
		t.Fatalf("lines %+v", lines)
	}
	if lines[1].Address != 0x0801+uint16(lines[0].Size) {
		t.Errorf("second line at $%04x", lines[1].Address)
	}
	// The link pointer of line 1 is the address of line 2: the same format as BASIC V2.
	if got := uint16(prg[2]) | uint16(prg[3])<<8; got != lines[1].Address {
		t.Errorf("link $%04x, want $%04x", got, lines[1].Address)
	}
}

func TestDirective(t *testing.T) {
	src := "; header\n#dialect simons\n10 hires 0,1\n"
	if d := ResolveDialect([]byte(src), nil); d != Simons {
		t.Fatalf("dialect %v", d)
	}
	prg, _, diags := Tokenize([]byte(src), Options{})
	if HasErrors(diags) || !bytes.Equal(prg[6:8], []byte{0x64, 0x01}) {
		t.Errorf("% x %v", prg, diags)
	}
	// It wins over the dialect of the caller.
	if d := ResolveDialect([]byte("#dialect TSB\n10 do\n"), Simons); d != TSB {
		t.Errorf("directive does not win: %v", d)
	}
	// CRLF and indentation.
	if d := ResolveDialect([]byte("  #Dialect   tsbneo\r\n10 do\r\n"), nil); d != TSBneo {
		t.Errorf("CRLF: %v", d)
	}
	// Wrong places and names.
	_, _, diags = Tokenize([]byte("10 print\n#dialect simons\n"), Options{})
	if len(diags) != 1 || diags[0].Code != CodeDialect || diags[0].Severity != Warning {
		t.Errorf("late directive: %v", diags)
	}
	_, _, diags = Tokenize([]byte("#dialect pascal\n10 print\n"), Options{})
	if len(diags) != 1 || diags[0].Code != CodeDialect || diags[0].Severity != Error {
		t.Errorf("unknown name: %v", diags)
	}
	// Renumber leaves the directive alone.
	out, _, err := RenumberDialect([]byte("#dialect simons\n10 hires 0,1\n20 goto 10\n"), 100, 10, nil)
	if err != nil || string(out) != "#dialect simons\n100 hires 0,1\n110 goto 100\n" {
		t.Errorf("renumber: %q %v", out, err)
	}
	if d := DialectForPath("A.SBS"); d != Simons {
		t.Error("ext .sbs")
	}
	if d := DialectForPath("a/b.tsb"); d != TSB {
		t.Error("ext .tsb")
	}
	if d := DialectForPath("a.bas"); d != V2 {
		t.Error("ext .bas")
	}
}

func lexKinds(d *Dialect, line string) []string {
	toks, _ := Lexer{Dialect: d}.Lex([]byte(line), 0, nil)
	var out []string
	for _, tk := range toks {
		out = append(out, fmt.Sprintf("%d:%s", tk.Kind, line[tk.Start:tk.End]))
	}
	return out
}

func TestDialectLexer(t *testing.T) {
	got := strings.Join(lexKinds(Simons, "10 hires 0,1:on error goto 100"), " ")
	for _, want := range []string{"hires", "on error", "goto"} {
		if !strings.Contains(got, fmt.Sprintf("%d:%s", syntax.Keyword, want)) {
			t.Errorf("%q is not a keyword in %s", want, got)
		}
	}
	// The same text in BASIC V2 has no HIRES keyword.
	if strings.Contains(strings.Join(lexKinds(V2, "10 hires 0,1"), " "), "hires") &&
		strings.Contains(strings.Join(lexKinds(V2, "10 hires 0,1"), " "), fmt.Sprintf("%d:hires", syntax.Keyword)) {
		t.Error("hires is a keyword in BASIC V2")
	}
	// A #dialect line sets the dialect of the lines after it.
	lx := Lexer{}
	_, st := lx.Lex([]byte("#dialect simons"), 0, nil)
	toks, _ := lx.Lex([]byte("10 hires 0,1"), st, nil)
	found := false
	for _, tk := range toks {
		if tk.Kind == syntax.Keyword && tk.End-tk.Start == 5 {
			found = true
		}
	}
	if !found {
		t.Errorf("no keyword after the directive: %v", toks)
	}
	_, st2 := lx.Lex([]byte("10 print"), st, nil)
	if st2 != st {
		t.Error("the state must carry on")
	}
}

func TestDialectLint(t *testing.T) {
	codes := func(ds []Diagnostic) string {
		var s []string
		for _, d := range ds {
			s = append(s, d.Code)
		}
		return strings.Join(s, ",")
	}
	// In BASIC V2 a Simons' word at the start of a statement is flagged.
	if got := codes(Lint([]byte("10 hires 0,1\n"))); got != CodeDialectWord {
		t.Errorf("V2: %q", got)
	}
	// Not when it is a variable, nor inside a string, nor in a dialect.
	for _, src := range []string{"10 line=3\n", "10 print \"hires\"\n", "10 rem hires\n", "10 lines=3\n"} {
		if got := codes(Lint([]byte(src))); got != "" {
			t.Errorf("%q: %q", src, got)
		}
	}
	if got := codes(LintDialect([]byte("10 hires 0,1\n"), Simons)); got != "" {
		t.Errorf("Simons': %q", got)
	}
	if got := codes(Lint([]byte("#dialect simons\n10 hires 0,1\n"))); got != "" {
		t.Errorf("directive: %q", got)
	}
	// A TSB word is not a Simons' word, but V2 knows both.
	if got := codes(Lint([]byte("10 cls\n"))); got != CodeDialectWord {
		t.Errorf("cls in V2: %q", got)
	}
	// A dialect word inside a name is the same trap as a BASIC V2 keyword.
	ds := LintDialect([]byte("10 tester=1\n"), Simons)
	if !strings.Contains(codes(ds), CodeKeywordName) {
		t.Errorf("tester: %v", ds)
	}
	// Targets behind the dialect words still count.
	ds = LintDialect([]byte("10 on error goto 99\n"), Simons)
	if len(ds) != 1 || ds[0].Code != CodeTarget {
		t.Errorf("target: %v", ds)
	}
	if got := codes(LintDialect([]byte("10 HIRES 0,1\n"), Simons)); got != CodeCapitals {
		t.Errorf("capitals: %q", got)
	}
}

func TestCrunchDialect(t *testing.T) {
	l := CrunchDialect([]byte("10 hires 0,1"), Simons)
	pc, ok := l.PieceAt(4)
	if !ok || pc.Kind != PieceKeyword || pc.Value != 0x6401 {
		t.Errorf("piece %+v %v", pc, ok)
	}
	p := AnalyseDialect([]byte("10 on error goto 20\n20 end\n"), Simons)
	if len(p.Uses[20]) != 1 {
		t.Errorf("uses %v", p.Uses)
	}
}

// With petcat (VICE) installed the bytes of -wsimon are the reference.
func TestDialectAgainstPetcat(t *testing.T) {
	petcat := petcatPath(t)
	for _, w := range Simons.Words() {
		src := []byte("10 " + w.Text + " 1\n")
		dir := t.TempDir()
		in, out := filepath.Join(dir, "in.bas"), filepath.Join(dir, "out.prg")
		if err := os.WriteFile(in, src, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := exec.Command(petcat, "-wsimon", "-o", out, "--", in).Run(); err != nil {
			t.Fatalf("petcat: %v", err)
		}
		want, _ := os.ReadFile(out)
		got, _, _ := Tokenize(src, Options{Dialect: Simons})
		if !bytes.Equal(got, want) {
			t.Errorf("%q: got % x, petcat % x", w.Text, got, want)
		}
	}
}
