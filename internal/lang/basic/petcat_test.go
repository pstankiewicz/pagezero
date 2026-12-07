package basic

import (
	"bytes"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

// petcatPath returns the petcat binary or skips the test: CI has no VICE.
func petcatPath(t testing.TB) string {
	t.Helper()
	p, err := exec.LookPath("petcat")
	if err != nil {
		t.Skip("petcat (VICE) is not installed")
	}
	return p
}

// runPetcat tokenizes src with `petcat -w2`. ok is false when petcat fails.
func runPetcat(t testing.TB, petcat string, src []byte) (prg []byte, ok bool) {
	t.Helper()
	dir := t.TempDir()
	in := filepath.Join(dir, "in.bas")
	out := filepath.Join(dir, "out.prg")
	if err := os.WriteFile(in, src, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(petcat, "-w2", "-o", out, "--", in)
	if err := cmd.Run(); err != nil {
		return nil, false
	}
	prg, err := os.ReadFile(out)
	if err != nil {
		return nil, false
	}
	return prg, true
}

// listPetcat lists a .prg with `petcat -nh -2`.
func listPetcat(t testing.TB, petcat string, prg []byte) ([]byte, bool) {
	t.Helper()
	dir := t.TempDir()
	in := filepath.Join(dir, "in.prg")
	if err := os.WriteFile(in, prg, 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(petcat, "-nh", "-2", "--", in).Output()
	if err != nil {
		return nil, false
	}
	return out, true
}

// fragments the generator glues together: keywords, abbreviations, odd
// characters, control codes, quotes.
var fragments = []string{
	"print", "goto", "go", "go to", "gosub", "for", "to", "step", "next", "rem", "data", "if", "then",
	"input#", "print#", "input", "on", "poke", "peek", "sys", "tab(", "spc(", "left$", "str$", "chr$",
	"pO", "pR", "goT", "forT", "reT", "inP", "iN", "sT", "nE", "cL", "gO", "tA", "enD", "dA", "rE", "Rem", "Print",
	"a", "b", "x", "k", "z", "A", "B", "K", "Z", "q1", "t$", "p%", "0", "1", "42", "63999", ".5", "1e3",
	" ", " ", "  ", "\t", ":", ":", ",", ";", "(", ")", "=", "<", ">", "+", "-", "*", "/", "^", "#", "$", "%",
	"?", "@", "[", "]", "_", "`", "~", "|", "\\", "{", "}", "'", "!", "&", ".",
	"\"", "\"", "\"", "\"hi\"", "\"{clr}\"", "\"{red}{3 down}\"", "\"{$93}\"", "\"{147}\"", "\"{CBM-A}\"",
	"{clr}", "{", "{bogus}", "{3 clr}", "{ 9}", "{0 clr}", "{3}", "{$FF}", "{$zz}", "{rvs on}", "{RVS ON}",
	"\x01", "\x1b", "\x7f", "\x80", "\xa0", "\xc1", "\xff", "\xc3\xa9", "\xcf\x80",
}

func genLine(r *rand.Rand, withNumber bool) []byte {
	var b bytes.Buffer
	if withNumber {
		b.WriteString(strconv.Itoa(r.Intn(70000)))
		if r.Intn(3) > 0 {
			b.WriteByte(' ')
		}
	}
	for n := r.Intn(12); n >= 0; n-- {
		if r.Intn(3) == 0 {
			// Any keyword, with one letter capitalized now and then
			// (an abbreviation).
			k := []byte(Keywords[r.Intn(len(Keywords))].Text)
			if r.Intn(2) == 0 {
				if i := r.Intn(len(k)); k[i] >= 'a' && k[i] <= 'z' {
					k[i] -= 'a' - 'A'
				}
			}
			b.Write(k)
			continue
		}
		b.WriteString(fragments[r.Intn(len(fragments))])
	}
	return b.Bytes()
}

// TestTokenizeMatchesPetcat compares Tokenize with `petcat -w2` on random
// programs. PAGEZERO_PETCAT_CASES sets the number of cases (default 150).
func TestTokenizeMatchesPetcat(t *testing.T) {
	petcat := petcatPath(t)
	cases := 150
	if s := os.Getenv("PAGEZERO_PETCAT_CASES"); s != "" {
		cases, _ = strconv.Atoi(s)
	}
	seed := int64(1)
	if s := os.Getenv("PAGEZERO_PETCAT_SEED"); s != "" {
		seed, _ = strconv.ParseInt(s, 10, 64)
	}
	r := rand.New(rand.NewSource(seed))
	fails := 0
	for i := 0; i < cases && fails < 15; i++ {
		var src bytes.Buffer
		for n := 1 + r.Intn(5); n > 0; n-- {
			src.Write(genLine(r, r.Intn(5) > 0))
			src.WriteString([]string{"\n", "\n", "\r\n"}[r.Intn(3)])
		}
		got, _, diags := Tokenize(src.Bytes(), Options{})
		want, ok := runPetcat(t, petcat, src.Bytes())
		switch {
		case !ok:
			if got != nil {
				fails++
				t.Errorf("petcat refused %q but Tokenize gave % x (diags %v)", src.Bytes(), got, diags)
			}
		case !bytes.Equal(got, want):
			// petcat misbehaves on bodies of 260 bytes or more.
			if hasLongLine(diags) {
				continue
			}
			// petcat takes the last keyword for an abbreviation and
			// leaves ? alone; the ROM, and so PageZero, takes the first
			// keyword and crunches ? to PRINT (TestRealVICEAbbreviations).
			if mayDifferFromROM(src.Bytes()) {
				continue
			}
			fails++
			t.Errorf("source %q\n got % x\nwant % x\ndiags %v", src.Bytes(), got, want, diags)
		}
	}
}

// mayDifferFromROM reports a source with a ? or a lower case letter followed
// by a capital: where petcat and the ROM part ways.
func mayDifferFromROM(src []byte) bool {
	for i, c := range src {
		if c == '?' || (i > 0 && c >= 'A' && c <= 'Z' && src[i-1] >= 'a' && src[i-1] <= 'z') {
			return true
		}
	}
	return false
}

func hasLongLine(ds []Diagnostic) bool {
	for _, d := range ds {
		if d.Code == CodeLongLine {
			return true
		}
	}
	return false
}
