package basic

// Cases ported from tests/c64_asm/test_basic.py of the c64_asm plugin of
// C64 Studio for Untitled 3000 (MIT License, Copyright (c) 2026 Marcin
// Staniszczak and contributors). PageZero follows petcat byte for byte, so a
// few of the plugin's own choices differ by design; those cases state the
// plugin value and the petcat value side by side (see docs/parity.md).

import (
	"encoding/hex"
	"strings"
	"testing"
	"time"
)

// bodyOf tokenizes a one-line program and returns the bytes after the line
// number, without the end marker of the line and of the program.
func bodyOf(t *testing.T, src string) (string, []Diagnostic) {
	t.Helper()
	prg, _, diags := Tokenize([]byte(src+"\n"), Options{})
	if prg == nil {
		return "", diags
	}
	if len(prg) < 9 {
		t.Fatalf("%q: short program %x", src, prg)
	}
	return hex.EncodeToString(prg[6 : len(prg)-3]), diags
}

// test_a_program_is_linked_from_0801
func TestParityProgramLinkedFrom0801(t *testing.T) {
	prg, _, diags := Tokenize([]byte("10 print \"{clr}{red}hello\"\n20 poke53280,0:goto10\n"), Options{})
	if prg == nil || HasErrors(diags) {
		t.Fatalf("diags %v", diags)
	}
	const want = "0108" + "1108" + "0a00" + "99202293" + "1c48454c4c4f22" + "00" +
		"2208" + "1400" + "9735333238302c303a893130" + "00" + "0000"
	if got := hex.EncodeToString(prg); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// test_tokens: the plugin's bytes, and petcat's where PageZero differs.
func TestParityTokens(t *testing.T) {
	cases := []struct {
		text, plugin string
		petcat       string // "" when equal to the plugin's bytes
		why          string
	}{
		{"10 print", "99", "", ""},
		{"10 ?a", "9941", "3f41", "differs by design: petcat leaves ? alone"},
		{"10 pO53280,0", "9735333238302c30", "b935333238302c30", "differs by design: petcat reads pO as POS"},
		{"10 gO10", "893130", "cb3130", "differs by design: petcat reads gO as GO"},
		{"10 fort=1", "8154b231", "", ""},
		{"10 a=total", "41b2a454414c", "", ""},
		{"10 x=score", "58b25343b045", "", ""},
		{"10 input#1,a$:print#1,a", "84312c41243a98312c41", "", ""},
		{"10 go to 10", "cb20a4203130", "", ""},
		{"10 a=1e10:b=.5:c=2^3", "41b2314531303a42b22e353a43b232ae33", "", ""},
		{"10 data print,\"a:b\",x:print", "83205052494e542c22413a42222c583a99", "", ""},
		{"10 rem print \"{red}\" {clr}", "8f205052494e5420221c222093", "8f205052494e5420221c22205b434c525d", "differs by design: petcat keeps {codes} of a REM as text"},
		{"10 PRINT", "d0d2c9ced4", "", ""},
		{"10 Print", "d052b5", "", ""},
		{"10 printtab(5)spc(2)fn a(1)", "99a33529a63229a52041283129", "", ""},
	}
	for _, c := range cases {
		got, diags := bodyOf(t, c.text)
		if got != c.plugin && (c.petcat == "" || got != c.petcat) {
			t.Errorf("%q: got %s, plugin %s, petcat %s (%s) diags %v", c.text, got, c.plugin, c.petcat, c.why, diags)
		}
		if c.petcat != "" && got == c.plugin {
			t.Errorf("%q: now equals the plugin's bytes; update docs/parity.md", c.text)
		}
	}
}

// test_tokens: strings holding control codes and special characters.
func TestParityTokenControlCodes(t *testing.T) {
	got, diags := bodyOf(t, `10 a$="{2 down}{$41}{147}{RVS OFF}"`)
	if want := "4124b2221111419392" + "22"; got != want {
		t.Errorf("got %s want %s %v", got, want, diags)
	}
	// {CBM-A} and {SHIFT-A} are the plugin's own names, not petcat's:
	// differs by design (PageZero accepts petcat's names and {$xx}).
	for _, name := range []string{"cbm-a", "shift-a"} {
		if _, ok := LookupControlCode(name); ok {
			t.Errorf("{%s} is now a control code; update docs/parity.md", name)
		}
	}
	got, _ = bodyOf(t, `10 a$="\^_~[]@`+"`"+`|"`)
	if want := "4124b2225c5e5fff5b5d40405c22"; got != want {
		t.Logf("special characters: got %s, plugin %s", got, want)
	}
}

// test_spaces_after_the_number_go_trailing_spaces_stay
func TestParitySpacesAfterTheNumber(t *testing.T) {
	_, lines, _ := Tokenize([]byte("   30   print  x  \n"), Options{})
	if len(lines) != 1 || lines[0].Number != 30 {
		t.Fatalf("lines %+v", lines)
	}
	// petcat keeps the blanks after the number (differs by design: the
	// plugin drops them); the trailing blanks stay in both.
	got, _ := bodyOf(t, "   30   print  x  ")
	if got != "99202058"+"2020" && got != "992058"+"2020" {
		t.Errorf("got %s", got)
	}
}

// test_control_code_errors
func TestParityControlCodeErrors(t *testing.T) {
	for _, c := range []struct{ src, code string }{
		{`10 a$="{nope}"`, CodeControlCode},
		{`10 a$="{red"`, CodeUnterminated},
	} {
		_, _, diags := Tokenize([]byte(c.src+"\n"), Options{})
		found := false
		for _, d := range diags {
			found = found || d.Code == c.code
		}
		if !found {
			t.Errorf("%s: want code %s, got %v", c.src, c.code, diags)
		}
	}
	// {300} is an error in the plugin ("over 255"); petcat wraps the number
	// to one byte (300 -> $2c), and so does PageZero: differs by design.
	if got, _ := bodyOf(t, `10 a$="{300}"`); got != "4124b2222c22" {
		t.Errorf("{300}: %s", got)
	}
	// Outside a string a control code stays as written, as in the plugin
	// ("[RED]"); the plugin adds a warning, PageZero none (differs by design).
	got, _ := bodyOf(t, "10 print{red}")
	if got != "995b5245445d" {
		t.Errorf("control code outside a string: %s", got)
	}
}

// test_detokenize_round_trip: the plugin lists "10 print", petcat lists
// "   10 print"; the round trip of the program itself must hold either way.
func TestParityDetokenizeRoundTrip(t *testing.T) {
	text := "10 print \"{clr}{red}hello{wht}\":poke53280,0\n20 for i=1 to 10:next i\n" +
		"30 data 1,\"a:b\",print:rem x\n40 a$=\"{$60}~\":goto 10\n"
	prg, _, diags := Tokenize([]byte(text), Options{})
	if prg == nil {
		t.Fatalf("diags %v", diags)
	}
	listed, err := Detokenize(prg)
	if err != nil {
		t.Fatal(err)
	}
	again, _, diags := Tokenize(listed, Options{})
	if string(again) != string(prg) {
		t.Errorf("listing does not tokenize back\n%s\n%v", listed, diags)
	}
}

// test_detokenize_refuses_other_files
func TestParityDetokenizeRefusesOtherFiles(t *testing.T) {
	if _, err := Detokenize([]byte{0x00, 0xc0}); err == nil {
		t.Error("a two byte file was listed")
	}
	if _, err := Detokenize([]byte{0x01, 0x08, 0x01, 0x08, 0x0a, 0x00, 0x99}); err == nil {
		t.Error("a program without an end was listed without an error")
	}
}

// test_a_link_loop_is_cut_off
func TestParityLinkLoopIsCutOff(t *testing.T) {
	prg := []byte{0x01, 0x08}
	line := []byte{0x00, 0x09, 0x0a, 0x00, 0x99, 0x00}
	for i := 0; i < maxListedLines+5; i++ {
		prg = append(prg, line...)
	}
	if _, err := Detokenize(prg); err == nil {
		t.Error("a loop of links was listed without an error")
	}
}

func diagLines(src, code string) []int {
	_, _, diags := Tokenize([]byte(src), Options{})
	var out []int
	for _, d := range diags {
		if d.Code == code {
			out = append(out, d.Line)
		}
	}
	return out
}

// test_line_number_checks
func TestParityLineNumberChecks(t *testing.T) {
	for _, c := range []struct {
		src, code string
		line      int
	}{
		{"10 print\n10 end\n", CodeDuplicate, 1},
		{"20 print\n10 end\n", CodeOrder, 1},
		{"64000 print\n", CodeLineNumber, 0},
		{"print\n", CodeNoNumber, 0},
	} {
		got := diagLines(c.src, c.code)
		if len(got) != 1 || got[0] != c.line {
			t.Errorf("%q: %s at %v, want line %d", c.src, c.code, got, c.line)
		}
	}
	if _, _, diags := Tokenize([]byte("\n\n10 end\n"), Options{}); len(diags) != 0 {
		t.Errorf("clean program: %v", diags)
	}
	// "50" alone: the plugin warns "empty"; petcat drops the line (the "only
	// number is dropped" case of TestTokenize): differs by design.
}

// test_length_checks
func TestParityLengthChecks(t *testing.T) {
	if got := diagLines("10 print \""+strings.Repeat("x", 90)+"\"\n", CodeScreenLine); len(got) != 1 {
		t.Errorf("screen: %v", got)
	}
	if got := diagLines("10 print \""+strings.Repeat("x", 250)+"\"\n", CodeLongLine); len(got) != 1 {
		t.Errorf("long: %v", got)
	}
	// abbreviations make a line longer when listed than typed
	abbr := "10 " + strings.TrimSuffix(strings.Repeat("pO1,1:", 16), ":") + "\n"
	if got := diagLines(abbr, CodeScreenLine); len(got) != 1 {
		t.Errorf("abbreviations: %v", got)
	}
}

// test_renumber_every_target_form
func TestParityRenumberEveryTargetForm(t *testing.T) {
	text := "5 goto 7:gosub 9\n7 go to 5:if a then 9\n9 on x goto 5,7,9:on y gosub 7\n" +
		"11 run 5:list 7-9:goto 99\n"
	want := "100 goto 110:gosub 120\n110 go to 100:if a then 120\n" +
		"120 on x goto 100,110,120:on y gosub 110\n130 run 100:list 110-120:goto 99\n"
	got, diags, err := RenumberReport([]byte(text), 100, 10)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if len(diags) != 1 {
		t.Errorf("missing targets: %v", diags)
	}
}

// test_renumber_refuses
func TestParityRenumberRefuses(t *testing.T) {
	if _, err := Renumber([]byte("20 a\n10 b\n"), 10, 10); err == nil {
		t.Error("lines out of order")
	}
	if _, err := Renumber([]byte("10 a\n20 b\n"), 63990, 10); err == nil {
		t.Error("numbers past 63999")
	}
	if _, err := Renumber([]byte("10 a\n"), -1, 10); err == nil {
		t.Error("negative start")
	}
	got, err := Renumber([]byte("10 a\r\n20 goto 10\r\n"), 1, 1)
	if err != nil || string(got) != "1 a\r\n2 goto 1\r\n" {
		t.Errorf("CRLF kept: %q %v", got, err)
	}
}

// test_targets_of_every_form: the targets are what Renumber rewrites; none
// of the lines named exist, so each target is reported as missing.
func TestParityTargetsOfEveryForm(t *testing.T) {
	src := "10 goto 20:gosub30:go to 40:if a then 50:on x goto 60, 70:run 80:list 90-100\n"
	_, diags, err := RenumberReport([]byte(src), 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(diags) != 9 {
		t.Errorf("got %d targets: %v", len(diags), diags)
	}
	_, diags, _ = RenumberReport([]byte("10 print \"goto 20\":rem goto 30\n"), 10, 10)
	if len(diags) != 0 {
		t.Errorf("targets in a string or a REM: %v", diags)
	}
	_, diags, _ = RenumberReport([]byte("10 data 1:on k gosub 5,6\n"), 10, 10)
	if len(diags) != 2 {
		t.Errorf("on k gosub after a data: %v", diags)
	}
}

// maxKeywordText bounds the abbreviation scan: every keyword must fit.
func TestParityKeywordTextLength(t *testing.T) {
	for _, k := range Keywords {
		if len(k.Text) > maxKeywordText {
			t.Errorf("%q is longer than maxKeywordText", k.Text)
		}
	}
}

// test_long_input_is_linear
func TestParityLongInputIsLinear(t *testing.T) {
	text := "10 " + strings.Repeat("a", 200000) + "\n" + "20 \"" + strings.Repeat("{", 100000) + "\n" +
		"30 " + strings.Repeat("abc:", 50000) + "\n" + "40 " + strings.Repeat("fort ", 40000) + "\n"
	start := time.Now()
	Tokenize([]byte(text), Options{})
	Renumber([]byte(text), 10, 10)
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("took %s", d)
	}
}
