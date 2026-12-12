package encyclopedia

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

func synth(id, title, body string, order int) *Entry {
	src := "id: " + id + "\norder: " + string(rune('0'+order)) + "\ntitle.en: " + title + "\ntitle.pl: " + title +
		"\nsummary.en: s\nsummary.pl: s\ntags: t\nmachine: c64\naddresses: $d012\n== idea.en\n" + body +
		"\n== idea.pl\nŹródło żółwia\n=== steps/01/src/main.asm\n        lda $d020\n        lax $10\n"
	e, err := Parse(src)
	if err != nil {
		panic(err)
	}
	return e
}

func TestSearchRanksTitleOverText(t *testing.T) {
	c := NewCatalogue([]*Entry{
		synth("a", "Other things", "raster raster", 1),
		synth("b", "Raster bars", "nothing", 2),
	}, nil)
	h := c.Search("raster")
	if len(h) != 2 || h[0].Entry.ID != "b" {
		t.Fatalf("%+v", h)
	}
	if h := c.Search("raster nothing"); len(h) != 1 || h[0].Entry.ID != "b" {
		t.Fatalf("AND: %+v", h)
	}
	if h := c.Search("ras"); len(h) != 2 {
		t.Fatalf("prefix: %d", len(h))
	}
	if h := c.Search("zzz"); len(h) != 0 {
		t.Fatalf("nothing: %d", len(h))
	}
}

func TestSearchAddressesMnemonicsAndDiacritics(t *testing.T) {
	c := NewCatalogue([]*Entry{synth("a", "A", "x", 1)}, nil)
	for _, q := range []string{"$D012", "d012", "53266", "$d020", "lax", "zrodlo", "ŻÓŁWIA"} {
		if h := c.Search(q); len(h) != 1 {
			t.Errorf("%q: %d hits", q, len(h))
		}
	}
}

func TestSearchIsLinear(t *testing.T) {
	big := strings.Repeat("[[x ", 20000) + strings.Repeat("word ", 20000)
	start := time.Now()
	e := synth("a", "A", big, 1)
	c := NewCatalogue([]*Entry{e}, nil)
	_ = c.Search(strings.Repeat("w", 3))
	_ = Spans(big, nil)
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("took %v", d)
	}
}

func TestParseRejects(t *testing.T) {
	for _, src := range []string{
		"bogus: 1\n",
		"id: x\n== nosuch.en\ntext\n",
		"id: x\n=== other/01/a\n",
		"id: x\naddresses: d012\n",
		"id: x\n== evolution\nevo: xx\n",
		"id: x\n== evolution\nevo: 01 bps=x\n",
	} {
		if _, err := Parse(src); err == nil {
			t.Errorf("accepted %q", src)
		}
	}
}

// An evolution row has a test with its cycles, a measured rate, or both.
func TestEvolutionRowKinds(t *testing.T) {
	e, err := Parse("id: x\n== evolution\nevo: 01 bps=350\nen: a\nevo: 02 test=get cycles=70 bps=2000\nen: b\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Evolution) != 2 || e.Evolution[0].Rate != 350 || e.Evolution[0].Test != "" || e.Evolution[1].Rate != 2000 || e.Evolution[1].Cycles != 70 {
		t.Fatalf("rows %+v", e.Evolution)
	}
}

func TestRegionAndCode(t *testing.T) {
	e, err := Parse("id: x\n=== steps/01/src/main.asm\na\n; [loop]\nb\nc\n; [/loop]\nd\n")
	if err != nil {
		t.Fatal(err)
	}
	if f, l, ok := e.Region("01", "loop"); !ok || f != 3 || l != 4 {
		t.Fatalf("region %d-%d %v", f, l, ok)
	}
	if got := e.Code("01"); got != "a\nb\nc\nd\n" {
		t.Fatalf("code %q", got)
	}
}

// @code takes an optional file of the step; the main source by default.
func TestCodeOfAnotherFile(t *testing.T) {
	e, err := Parse("id: x\n== steps.en\n@code 01\n\n@code 01 src/drive.asm\n=== steps/01/src/main.asm\nmain\n=== steps/01/src/drive.asm\ndrive\n")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, b := range e.Blocks("en", func(string) string { return "" }) {
		if b.Kind == KindCode {
			got = append(got, b.Step+" "+b.File+" "+b.Text)
		}
	}
	if len(got) != 2 || got[0] != "01 src/main.asm main\n" || got[1] != "01 src/drive.asm drive\n" {
		t.Fatalf("code blocks %q", got)
	}
}

// Headers reads only the metadata and does not load the encyclopedia.
func TestHeadersDoNotLoad(t *testing.T) {
	before := loads.Load()
	hs := Headers()
	if len(hs) == 0 || hs[0].ID == "" {
		t.Fatalf("headers %+v", hs)
	}
	if len(RelatedToAddress(0x0400)) == 0 {
		t.Error("no entry about the screen")
	}
	if loads.Load() != before {
		t.Error("Headers loaded the catalogue")
	}
}

// The heap the loaded encyclopedia keeps, for the size report; run alone
// (go test -run TestLoadHeap -v) for a meaningful number.
func TestLoadHeap(t *testing.T) {
	if Loaded() {
		t.Skip("already loaded by another test")
	}
	var a, b runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&a)
	start := time.Now()
	c := Load()
	d := time.Since(start)
	runtime.GC()
	runtime.ReadMemStats(&b)
	t.Logf("Load: %d entries in %v, %d KB kept on the heap", len(c.All()), d, (int64(b.HeapAlloc)-int64(a.HeapAlloc))/1024)
	runtime.KeepAlive(c)
}
