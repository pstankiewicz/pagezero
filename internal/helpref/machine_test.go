package helpref

import (
	"bytes"
	"strings"
	"testing"

	"pagezero/internal/lang/basic"
)

// Every word of BASIC 3.5 and 7.0 has a page in both languages, with a token
// in the header, and no page is left for a word no machine has.
func TestMachinePagesCoverEveryWord(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range []*basic.Dialect{basic.BASIC35, basic.BASIC7, basic.X16} {
		for _, w := range d.Words() {
			if d != basic.X16 {
				seen[w.Text] = true
			}
			for _, lang := range []string{"en", "pl"} {
				doc, ok := BASICDialect(lang, d.ID, w.Text)
				if !ok {
					t.Errorf("%s/%s: no page for %q", lang, d.ID, w.Text)
					continue
				}
				if !strings.Contains(doc.Markdown, d.Name) || !strings.Contains(doc.Markdown, "$") {
					t.Errorf("%s/%s/%s: header %q", lang, d.ID, w.Text, doc.Markdown)
				}
				if Summary(lang, d, w.Text) == "" {
					t.Errorf("%s/%s/%s: no summary", lang, d.ID, w.Text)
				}
			}
		}
	}
	for _, k := range Keys(cbmSrc) {
		if !seen[k] {
			t.Errorf("page %q is for no word", k)
		}
	}
	if _, ok := BASICDialect("en", "basic35", "dopen"); ok {
		t.Error("DOPEN is not a BASIC 3.5 word")
	}
	for _, k := range Keys(x16Src) {
		if _, ok := basic.X16.Lookup(k); !ok {
			t.Errorf("X16 page %q is for no word", k)
		}
	}
	if doc, ok := BASICDialect("en", "x16", "color"); !ok || !strings.Contains(doc.Markdown, "$CE $8D") || strings.Contains(doc.Markdown, "BASIC 3.5") {
		t.Errorf("x16 color: %+v", doc)
	}
	if _, ok := BASICDialect("en", "basic7", "rlum"); ok {
		t.Error("RLUM is not a BASIC 7.0 word")
	}
}

// The numbered examples tokenize in their dialect without a diagnostic.
func TestMachineExamplesTokenize(t *testing.T) {
	for _, d := range []*basic.Dialect{basic.BASIC35, basic.BASIC7, basic.X16} {
		for _, w := range d.Words() {
			doc, ok := BASICDialect("en", d.ID, w.Text)
			if !ok || doc.Example == "" || doc.Example[0] < '0' || doc.Example[0] > '9' {
				continue
			}
			prg, _, diags := basic.Tokenize([]byte(doc.Example), basic.Options{Dialect: d})
			if len(diags) != 0 {
				t.Errorf("%s/%s: %v", d.ID, w.Text, diags)
				continue
			}
			tok := []byte{byte(w.Token)}
			if w.Token > 0xff {
				tok = []byte{byte(w.Token >> 8), byte(w.Token)}
			}
			if !bytes.Contains(prg, tok) {
				t.Logf("%s/%s: example has no token of its own word", d.ID, w.Text)
			}
		}
	}
}

// In BASIC 7.0 the prefix tables come first, so POKE needs poK.
func TestBASICInAbbreviation(t *testing.T) {
	doc, ok := BASICIn("en", basic.BASIC7, "poke")
	if !ok || !strings.Contains(doc.Markdown, "`poK`") {
		t.Errorf("%q", doc.Markdown)
	}
	doc, _ = BASICIn("en", nil, "poke")
	if !strings.Contains(doc.Markdown, "`pO`") {
		t.Errorf("%q", doc.Markdown)
	}
}
