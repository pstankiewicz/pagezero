package mcp

import (
	"strings"
	"testing"

	"pagezero/internal/lang/basic"
	"pagezero/internal/lang/sbasic"
)

const sbasSrc = `score = 0
player_x = 5
#pack off
data 1,2,3,6
data 4,5,9
#pack on
again:
  print "{clr}score"; score
  score = score + player_x
  if score < 20 then again
`

func TestListedLength(t *testing.T) {
	for in, want := range map[string]int{`10 print "{clr}a"`: 13, "10 a=1": 6, "20 {": 4} {
		if got := listedLength(in); got != want {
			t.Errorf("%q: %d, want %d", in, got, want)
		}
	}
	got := parseListing("   10 print 1\n   20 "+strings.Repeat("a", 80)+"\n", 80)
	if len(got) != 2 || got[0].Number != 10 || got[0].Text != "print 1" || got[0].ListLength != 10 || got[0].Over || !got[1].Over {
		t.Errorf("%+v", got)
	}
}

// The compiler's listing, tokenized as the build does and read back, is the
// same text.
func TestListingRoundTrip(t *testing.T) {
	res, ds := sbasic.Compile([]byte(sbasSrc), sbasic.Options{Path: "main.sbas"})
	if sbasic.HasErrors(ds) {
		t.Fatal(ds)
	}
	prg, _, tds := basic.Tokenize([]byte(res.Text), basic.Options{LoadAddress: 0x0801, Dialect: res.Dialect})
	if basic.HasErrors(tds) {
		t.Fatal(tds)
	}
	back, _, err := basic.DetokenizeAuto(prg, nil)
	if err != nil || unpad(string(back)) != res.Text {
		t.Fatalf("round trip %v:\n%s\nwant\n%s", err, back, res.Text)
	}
}

func TestListingTool(t *testing.T) {
	r := newRig(t, opts{files: map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/main.sbas\"]\n" +
			"[[targets]]\nname = \"asm\"\nsources = [\"src/main.asm\"]\n",
		"src/main.sbas": sbasSrc, "src/main.asm": goodSrc,
	}})
	r.init()
	got := r.ok("listing", nil)
	lines, _ := got["lines"].([]any)
	if len(lines) < 4 {
		t.Fatalf("listing %v", got)
	}
	first := lines[0].(map[string]any)
	if first["number"].(float64) != 10 || first["text"] != "sc=0:pl=5" || first["list_length"].(float64) != 12 {
		t.Fatalf("first %v", lines)
	}
	if l := lines[1].(map[string]any); l["text"] != "data 1,2,3,6" {
		t.Errorf("#pack off: %v", lines)
	}
	if !strings.Contains(lines[3].(map[string]any)["text"].(string), `print"{clr}score";sc`) {
		t.Errorf("print line %v", lines[3])
	}
	vars := map[string]string{}
	for _, v := range got["variables"].([]any) {
		m := v.(map[string]any)
		vars[m["name"].(string)] = m["basic"].(string)
	}
	if vars["score"] != "sc" || vars["player_x"] != "pl" {
		t.Errorf("variables %v", vars)
	}
	src := map[float64]float64{}
	for _, v := range got["source_lines"].([]any) {
		m := v.(map[string]any)
		if m["file"] != "src/main.sbas" {
			t.Errorf("file %v", m)
		}
		src[m["line"].(float64)] = m["basic_line"].(float64)
	}
	if src[1] != 10 || src[2] != 10 || src[4] != 20 || src[5] != 30 || src[10] != 40 {
		t.Errorf("source lines %v", src)
	}
	if got["stale"] != nil {
		t.Errorf("stale %v", got["stale"])
	}
	if _, isErr, text := r.tool("listing", map[string]any{"target": "asm"}); !isErr || !strings.Contains(text, "BASIC") {
		t.Errorf("asm target: %q", text)
	}
}

// unpad drops the blanks petcat puts in front of the line numbers.
func unpad(text string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimLeft(l, " ")
	}
	return strings.Join(lines, "\n")
}

// A $0D byte inside a program line never splits it.
func TestListingReturnInLine(t *testing.T) {
	prg, _, ds := basic.Tokenize([]byte("10 print \"ab{return}20 cd\"\n"), basic.Options{LoadAddress: 0x0801})
	if basic.HasErrors(ds) {
		t.Fatal(ds)
	}
	// Line 20 holds a $0D outside quotes: "1", $0D, "x".
	prg = append(prg[:len(prg)-2], 0x20, 0x08, 20, 0, '1', 0x0d, 'X', 0, 0, 0)
	text, _, err := basic.DetokenizeListing(prg, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := parseListing(string(text), 80)
	if len(got) != 2 || got[0].Number != 10 || got[0].Text != `print "ab{return}20 cd"` || got[1].Number != 20 || got[1].Text != "1{$0d}x" {
		t.Fatalf("%+v", got)
	}
	if want := listedLength("10 " + got[0].Text); got[0].ListLength != want {
		t.Errorf("length %d, want %d", got[0].ListLength, want)
	}
}

// Sources that spell bytes differently from the detokeniser are not stale.
func TestListingNotStale(t *testing.T) {
	for _, src := range []string{
		`print "{white}hi{clr}"`, `print "{CLR}"`, "a=1:rem {rvon}", "print \"a{return}b\"",
	} {
		res, ds := sbasic.Compile([]byte(src+"\n"), sbasic.Options{Path: "main.sbas"})
		if sbasic.HasErrors(ds) {
			t.Fatalf("%q: %v", src, ds)
		}
		prg, _, _ := basic.Tokenize([]byte(res.Text), basic.Options{LoadAddress: 0x0801, Dialect: res.Dialect})
		if listingStale(res, 0x0801, prg) {
			t.Errorf("%q is stale", src)
		}
		prg[len(prg)-4]++
		if !listingStale(res, 0x0801, prg) {
			t.Errorf("%q: a changed PRG is not stale", src)
		}
	}
}
