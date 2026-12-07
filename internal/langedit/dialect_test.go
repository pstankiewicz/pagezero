package langedit

import (
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/lang/basic"
)

const sbsProg = "10 hires 0,1\n20 on error goto 100\n30 goto 10\n100 end proc\n"

func TestDialectHover(t *testing.T) {
	b := buf(sbsProg)
	p := For("basic", Env{Suffix: ".sbs"})
	md := hoverOf(t, p, b, at(sbsProg, "hires", 1))
	contains(t, md, "**HIRES**", "Simons' BASIC", "token $64 $01", "Starts the high-resolution")
	contains(t, hoverOf(t, p, b, at(sbsProg, "on error", 0)), "**ON ERROR**", "token $64 $43")
	// V2 words still work, and the jump targets of the line.
	contains(t, hoverOf(t, p, b, at(sbsProg, "goto 10", 0)), "**GOTO**")
	contains(t, hoverOf(t, p, b, at(sbsProg, "30 goto 10", 9)), "**line 10**")
	// A V2 file has no hover on the word.
	pv := For("basic", Env{Suffix: ".bas"})
	if h, ok := pv.Hover(b, at(sbsProg, "hires", 1)); ok && strings.Contains(h.Markdown, "token") {
		t.Errorf("hires in a .bas file: %q", h.Markdown)
	}
	// The #dialect directive decides in a .bas file.
	src := "#dialect tsb\n10 cls\n"
	pd := For("basic", Env{Suffix: ".bas"})
	contains(t, hoverOf(t, pd, buf(src), at(src, "cls", 0)), "**CLS**", "TSB", "$64 $3C", "clears the screen")
	// A .tsb file knows TSB without a directive.
	pt := For("basic", Env{Suffix: ".tsb"})
	contains(t, hoverOf(t, pt, buf("10 do\n"), 4), "**DO**")
}

func TestDialectHoverPolish(t *testing.T) {
	l, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	p := For("basic", Env{Suffix: ".sbs", Tr: l.TF})
	contains(t, hoverOf(t, p, buf(sbsProg), 5), "Włącza ekran graficzny hi-res")
}

func TestDialectCompletion(t *testing.T) {
	src := "10 hir"
	p := For("basic", Env{Suffix: ".sbs"})
	c, ok := p.Complete(buf(src), len(src))
	if !ok {
		t.Fatal("no completion")
	}
	var found bool
	for _, it := range c.Items {
		if it.Label == "hires" && strings.Contains(it.Detail, "$64 01") && strings.Contains(it.Detail, "high-resolution") {
			found = true
		}
	}
	if !found {
		t.Error("hires is not offered with its token and help")
	}
	// Not in a V2 file.
	pv := For("basic", Env{Suffix: ".bas"})
	c, _ = pv.Complete(buf(src), len(src))
	for _, it := range c.Items {
		if it.Label == "hires" {
			t.Error("hires offered in a V2 file")
		}
	}
}

// Every word of every dialect has its help in both languages.
func TestDialectWordsHaveHelp(t *testing.T) {
	for _, tag := range []string{"en", "pl"} {
		l, err := i18n.New(tag)
		if err != nil {
			t.Fatal(err)
		}
		p := &basicProv{env: Env{Tr: l.TF}}
		for _, d := range basic.Dialects() {
			if d.IsMachine() {
				continue // the help of BASIC 3.5 and 7.0 words is in helpref (machine_test.go)
			}
			for _, w := range d.Words() {
				if p.wordHelp(w.Text) == "" {
					t.Errorf("%s: no help for %q of %s", tag, w.Text, d.ID)
				}
			}
		}
	}
}

// Every BASIC V2 keyword has its help in both languages.
func TestV2WordsHaveHelp(t *testing.T) {
	for _, tag := range []string{"en", "pl"} {
		l, err := i18n.New(tag)
		if err != nil {
			t.Fatal(err)
		}
		p := &basicProv{env: Env{Tr: l.TF}}
		for _, k := range basic.Keywords {
			if p.v2Help(k.Text) == "" {
				t.Errorf("%s: no help for %q", tag, k.Text)
			}
			if tag == "en" && p.v2Help(k.Text) != basic.Describe(k.Text) {
				t.Errorf("the English help of %q differs from basic.Describe", k.Text)
			}
		}
	}
}

func TestV2HelpPolishAndEnglish(t *testing.T) {
	b := buf(bas)
	contains(t, hoverOf(t, For("basic", Env{}), b, at(bas, "poke", 0)), "writes a byte")
	l, _ := i18n.New("pl")
	contains(t, hoverOf(t, For("basic", Env{Tr: l.TF}), buf(bas), at(bas, "poke", 0)), "zapisuje bajt")
}

// Every control code that has help has it in both languages, and the English
// text is the one of basic.ControlHelp.
func TestControlCodesHaveHelp(t *testing.T) {
	for _, tag := range []string{"en", "pl"} {
		l, err := i18n.New(tag)
		if err != nil {
			t.Fatal(err)
		}
		p := &basicProv{env: Env{Tr: l.TF}}
		n := 0
		for code := 0; code < 256; code++ {
			want := basic.ControlHelp(byte(code))
			if want == "" {
				continue
			}
			n++
			got := p.ctlHelp(byte(code))
			if got == "" || tag == "en" && got != want {
				t.Errorf("%s: code $%02x: %q, want %q", tag, code, got, want)
			}
		}
		if n < 30 {
			t.Errorf("only %d codes have help", n)
		}
	}
	l, _ := i18n.New("pl")
	md := hoverOf(t, For("basic", Env{Tr: l.TF}), buf(bas), at(bas, "{clr}", 1))
	contains(t, md, "Czyść ekran")
}
