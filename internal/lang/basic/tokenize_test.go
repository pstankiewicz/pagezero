package basic

import (
	"bytes"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The expected bytes were produced by `petcat -w2` (VICE 3.10); the tests
// here run without it, TestTokenizeMatchesPetcat checks them against it.
func TestTokenize(t *testing.T) {
	cases := []struct {
		name, src, want string
	}{
		{"empty", "", "01080000"},
		{"blank lines", "\n\n  \n", "01080000"},
		{"string", "10 print \"hi\"\n", "01080c080a00992022484922000000"},
		{"no final newline", "10 print", "010807080a0099000000"},
		{"capitals are shifted", "10 PRINT \"hi\"\n", "010810080a00d0d2c9ced42022484922000000"},
		{"question mark is print", "10 ?\"hi\"\n", "01080b080a009922484922000000"},
		{"abbreviation takes the first keyword", "10 pO53280,1\n", "01080e080a009735333238302c31000000"},
		{"abbreviation then text", "10 pRint\n", "010808080a0098b5000000"},
		{"abbreviation beats plain", "10 goTo@\n", "010809080a00894f40000000"},
		{"capital that abbreviates nothing", "10 forT@\n", "010809080a0081d440000000"},
		{"no keywords in data", "10 data print,go\n", "010810080a0083205052494e542c474f000000"},
		{"data ends at colon", "10 data 1,2:print\n", "01080d080a008320312c323a99000000"},
		{"colon in data string", "10 data \"a:b\",c:print\n", "010811080a00832022413a42222c433a99000000"},
		{"rem keeps everything", "10 rem print {clr}\n", "010813080a008f205052494e54205b434c525d000000"},
		{"control code in rem string", "10 rem \"a{clr}\"\n", "01080c080a008f2022419322000000"},
		{"go to", "10 go to 20\n", "01080c080a00cb20a4203230000000"},
		{"keyword inside a name", "10 fortune\n", "01080b080a008154554e45000000"},
		{"operators", "10 a=b+c*d^2/e-f<g>h\n", "010817080a0041b242aa43ac44ae32ad45ab46b347b148000000"},
		{"special characters", "10 `~|\\^_@[]{}\n", "010811080a0040ff5c5cae5f405b5d5b5d000000"},
		{"string special characters", "10 \"`~|\\^_@[]\"\n", "010811080a002240ff5c5c5e5f405b5d22000000"},
		{"high bytes pass", "10 a\xc3\xa9\xcf\x80\n", "01080b080a0041c3a9cf80000000"},
		{"control code", "10 print \"{clr}\"\n", "01080b080a009920229322000000"},
		{"control code outside string", "10 print{clr}\n", "01080a080a00995b9c5d000000"},
		{"repeat", "10 print \"{3 clr}\"\n", "01080d080a0099202293939322000000"},
		{"repeat zero", "10 print \"{0 clr}\"\n", "01080a080a0099202222000000"},
		{"numeric code", "10 print \"{147}{$93}{ 9}\"\n", "01080d080a0099202293930922000000"},
		{"number of line wraps", "65536 end\n", "01080708000080000000"},
		{"negative number", "-5 end\n", "01080708fbff80000000"},
		{"plus sign", "+5 end\n", "01080708050080000000"},
		{"blanks after number", "10   print  x\n", "01080a080a0099202058000000"},
		{"only number is dropped", "10\n20 end\n", "01080708140080000000"},
		{"auto number", "print\nprint\n", "010807080a0099000d080c0099000000"},
		{"auto number after dropped", "20\nprint\n", "01080708140099000000"},
		{"auto number wraps", "65535 end\nprint\n", "01080708ffff80000d08010099000000"},
		{"comment line", ";x\n20 end\n", "01080708140080000000"},
		{"semicolon inside a line", "10 ;x\n", "010808080a003b58000000"},
		{"numbers out of order are kept", "20 end\n10 end\n", "01080708140080000d080a0080000000"},
		{"CRLF", "10 print\r\n20 end\r\n", "010807080a0099000d08140080000000"},
		{"CR", "10 print\r20 end\r", "010807080a0099000d08140080000000"},
		{"mixed ends", "10 print\n20 end\r\n30 end\r", "010807080a0099000d081400800013081e0080000000"},
		{"NUL ends the line", "10 a\x00b\n", "010807080a0041000000"},
		{"quote runs to the end of line", "10 print \"abc:print\n20 end\n", "010812080a009920224142433a5052494e54001808140080000000"},
	}
	for _, c := range cases {
		want, err := hex.DecodeString(strings.ReplaceAll(c.want, " ", ""))
		if err != nil {
			t.Fatalf("%s: bad hex: %v", c.name, err)
		}
		got, _, diags := Tokenize([]byte(c.src), Options{})
		if !bytes.Equal(got, want) {
			t.Errorf("%s: Tokenize(%q)\n got %x\nwant %x\ndiags %v", c.name, c.src, got, want, diags)
		}
	}
}

func TestTokenizeLoadAddress(t *testing.T) {
	prg, lines, _ := Tokenize([]byte("10 end\n20 end\n"), Options{LoadAddress: 0x1c01})
	want := "011c071c0a0080000d1c140080000000"
	if hex.EncodeToString(prg) != want {
		t.Errorf("got %x want %s", prg, want)
	}
	if lines[1].Address != 0x1c07 {
		t.Errorf("second line at $%04x, want $1c07", lines[1].Address)
	}
}

func TestLineInfo(t *testing.T) {
	src := "; comment\n10 print \"a\"\n\n20 goto 10\nprint\n"
	prg, lines, diags := Tokenize([]byte(src), Options{})
	if prg == nil {
		t.Fatalf("no prg: %v", diags)
	}
	want := []LineInfo{
		{Number: 10, SourceLine: 1, Address: 0x0801, Size: 10, ListLen: 12, Tokens: 1},
		{Number: 20, SourceLine: 3, Address: 0x080b, Size: 9, ListLen: 10, Tokens: 1},
		{Number: 22, SourceLine: 4, Address: 0x0814, Size: 6, ListLen: 8, Tokens: 1},
	}
	if len(lines) != len(want) {
		t.Fatalf("got %v", lines)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("line %d: got %+v want %+v", i, lines[i], want[i])
		}
	}
	// The link pointer at each address leads to the next line.
	for i := 0; i+1 < len(lines); i++ {
		off := int(lines[i].Address) - 0x0801 + 2
		link := int(prg[off]) | int(prg[off+1])<<8
		if link != int(lines[i+1].Address) {
			t.Errorf("line %d links to $%04x, want $%04x", i, link, lines[i+1].Address)
		}
	}
}

func TestTokenizeDiagnostics(t *testing.T) {
	cases := []struct {
		name, src string
		wantNil   bool
		want      []Diagnostic // Line, Col, End, Severity, Code
	}{
		{name: "clean", src: "10 print\n20 goto 10\n"},
		{name: "above 63999", src: "64000 end\n",
			want: []Diagnostic{{Line: 0, Col: 0, End: 5, Severity: Error, Code: CodeLineNumber}}},
		{name: "order", src: "20 end\n10 end\n",
			want: []Diagnostic{{Line: 1, Col: 0, End: 2, Severity: Error, Code: CodeOrder}}},
		{name: "duplicate", src: "10 end\n10 end\n",
			want: []Diagnostic{{Line: 1, Col: 0, End: 2, Severity: Error, Code: CodeDuplicate}}},
		{name: "no number", src: "end\n",
			want: []Diagnostic{{Line: 0, Col: 0, End: 3, Severity: Warning, Code: CodeNoNumber}}},
		{name: "unknown code", src: "10 print \"{bogus}\"\n", wantNil: true,
			want: []Diagnostic{{Line: 0, Col: 10, End: 17, Severity: Error, Code: CodeControlCode}}},
		{name: "unknown code later line", src: "10 end\n20 print \"ab{RVS ON}{rvs on}\"\n", wantNil: true,
			want: []Diagnostic{{Line: 1, Col: 20, End: 28, Severity: Error, Code: CodeControlCode}}},
		{name: "unterminated", src: "10 print \"{clr\"\n", wantNil: true,
			want: []Diagnostic{{Line: 0, Col: 10, End: 15, Severity: Error, Code: CodeUnterminated}}},
		{name: "zero byte", src: "10 print \"{0}\"\n", wantNil: true,
			want: []Diagnostic{{Line: 0, Col: 10, End: 13, Severity: Error, Code: CodeControlCode}}},
		{name: "bad count", src: "10 print \"{3 3}\"\n", wantNil: true,
			want: []Diagnostic{{Line: 0, Col: 10, End: 15, Severity: Error, Code: CodeControlCode}}},
		{name: "nul", src: "10 a\x00b\n",
			want: []Diagnostic{{Line: 0, Col: 4, End: 6, Severity: Warning, Code: CodeNul}}},
		{name: "long line", src: "10 rem " + strings.Repeat("x", 250) + "\n",
			want: []Diagnostic{{Line: 0, Col: 0, End: 257, Severity: Warning, Code: CodeLongLine}}},
		{name: "screen line", src: "10 rem " + strings.Repeat("x", 80) + "\n",
			want: []Diagnostic{{Line: 0, Col: 0, End: 87, Severity: Warning, Code: CodeScreenLine}}},
		{name: "fits the screen", src: "10 rem " + strings.Repeat("x", 72) + "\n"},
	}
	for _, c := range cases {
		prg, _, diags := Tokenize([]byte(c.src), Options{})
		if (prg == nil) != c.wantNil {
			t.Errorf("%s: prg nil = %v, want %v", c.name, prg == nil, c.wantNil)
		}
		if len(diags) != len(c.want) {
			t.Errorf("%s: got %v want %d diagnostics", c.name, diags, len(c.want))
			continue
		}
		for i, w := range c.want {
			g := diags[i]
			if g.Line != w.Line || g.Col != w.Col || g.End != w.End || g.Severity != w.Severity || g.Code != w.Code || g.Message == "" {
				t.Errorf("%s: diagnostic %d: got %+v want %+v", c.name, i, g, w)
			}
		}
	}
}

func TestProgramTooBig(t *testing.T) {
	var src strings.Builder
	for i := 0; i < 700; i++ {
		src.WriteString(strconv.Itoa(10+i) + " rem " + strings.Repeat("x", 60) + "\n")
	}
	_, _, diags := Tokenize([]byte(src.String()), Options{})
	found := false
	for _, d := range diags {
		found = found || d.Code == CodeProgramSize
	}
	if !found {
		t.Error("no program-size diagnostic for a program of about 45 KB")
	}
}

// TestGolden checks the files in testdata, made by petcat: tokenizing the
// .bas gives the .prg and listing the .prg gives the .lst.
func TestGolden(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "*.bas"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no golden files: %v", err)
	}
	for _, f := range files {
		name := strings.TrimSuffix(f, ".bas")
		t.Run(filepath.Base(name), func(t *testing.T) {
			bas := mustRead(t, f)
			wantPRG := mustRead(t, name+".prg")
			wantLst := mustRead(t, name+".lst")
			prg, _, diags := Tokenize(bas, Options{})
			if !bytes.Equal(prg, wantPRG) {
				t.Errorf("Tokenize differs from petcat\n got %x\nwant %x\ndiags %v", prg, wantPRG, diags)
			}
			// The same text with CRLF ends must give the same program.
			crlf := bytes.ReplaceAll(bas, []byte("\n"), []byte("\r\n"))
			if prg2, _, _ := Tokenize(crlf, Options{}); !bytes.Equal(prg2, wantPRG) {
				t.Errorf("CRLF text tokenizes differently")
			}
			lst, err := Detokenize(wantPRG)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(lst, wantLst) {
				t.Errorf("Detokenize differs from petcat\n got %q\nwant %q", lst, wantLst)
			}
		})
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestAbbreviationsFollowTheROM checks every abbreviation of every keyword:
// the ROM takes the first keyword in table order that starts with the
// lower case letters and the shifted one (pO is POKE, pR is PRINT#, inP is
// INPUT#). TestRealVICEAbbreviations in the same package checks the rule
// against a real VICE. The values in known are what that VICE stored.
func TestAbbreviationsFollowTheROM(t *testing.T) {
	known := map[string]byte{"pO": 0x97, "pR": 0x98, "inP": 0x84, "gO": 0x89,
		"rE": 0x87, "lE": 0x88, "sT": 0x90, "lO": 0x93, "cO": 0x9a, "cL": 0x9c, "nE": 0x82, "tA": 0xa3,
		"eN": 0x80, "fO": 0x81, "dA": 0x83, "wA": 0x92, "sA": 0x94, "sY": 0x9e}
	n := 0
	for _, k := range Keywords {
		if k.Text[0] < 'a' || k.Text[0] > 'z' {
			continue
		}
		for i := 1; i < len(k.Text)-1; i++ {
			c := k.Text[i]
			if c < 'a' || c > 'z' {
				continue
			}
			typed := k.Text[:i] + strings.ToUpper(string(c))
			want := byte(0)
			for _, o := range Keywords {
				if len(o.Text) > i && o.Text[:i+1] == k.Text[:i+1] {
					want = o.Token
					break
				}
			}
			tok, used := matchAbbreviation(nil, []byte(typed))
			if used != len(typed) || byte(tok) != want {
				t.Errorf("%s: token %#x (%d bytes), want %#x", typed, tok, used, want)
			}
			n++
		}
	}
	if n < 100 {
		t.Errorf("only %d abbreviations were checked", n)
	}
	for abbr, want := range known {
		tok, used := matchAbbreviation(nil, []byte(abbr))
		if used != len(abbr) || byte(tok) != want {
			t.Errorf("%s: token %#x, want %#x (from a real VICE)", abbr, tok, want)
		}
	}
}
