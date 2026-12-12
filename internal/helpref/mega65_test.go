package helpref

import (
	"strings"
	"testing"

	"pagezero/internal/lang/basic"
	"pagezero/internal/m6502"
)

// Every BASIC 65 page is for a BASIC 65 word, has both languages and a
// token in its header, and its example tokenizes as BASIC 65.
func TestBASIC65Pages(t *testing.T) {
	keys := Keys(basic65Src)
	if len(keys) < 60 {
		t.Fatalf("%d pages", len(keys))
	}
	for _, k := range keys {
		if _, ok := basic.BASIC65.Lookup(k); !ok {
			t.Errorf("page %q is for no BASIC 65 word", k)
			continue
		}
		for _, lang := range []string{"en", "pl"} {
			doc, ok := BASICDialect(lang, "basic65", k)
			if !ok || !strings.Contains(doc.Markdown, "BASIC 65") || !strings.Contains(doc.Markdown, "$") {
				t.Errorf("%s/%s: %+v", lang, k, doc)
			}
			if Summary(lang, basic.BASIC65, k) == "" {
				t.Errorf("%s/%s: no summary", lang, k)
			}
		}
		doc, _ := BASICDialect("en", "basic65", k)
		if doc.Example != "" {
			if _, _, diags := basic.Tokenize([]byte(doc.Example), basic.Options{Dialect: basic.BASIC65}); len(diags) != 0 {
				t.Errorf("%s: example: %v", k, diags)
			}
		}
	}
	if doc, ok := BASICDialect("en", "basic65", "border"); !ok || !strings.Contains(doc.Markdown, "$FE $3C") {
		t.Errorf("border: %+v", doc)
	}
	// BASIC 7.0's COLOR page is not shown for BASIC 65, whose COLOR differs.
	if _, ok := BASICDialect("en", "basic65", "color"); ok {
		t.Error("BASIC 65 COLOR has a page from another BASIC")
	}
}

// The 45GS02's words have pages on the 45GS02 only, with the prefixed
// opcodes in the table; STZ means "store Z" there.
func TestOpcodePages45GS02(t *testing.T) {
	for _, k := range Keys(op45) {
		for _, lang := range []string{"en", "pl"} {
			doc, ok := OpcodeCPU(m6502.M45GS02, lang, ACME, k, nil)
			if !ok || !strings.Contains(doc.Markdown, "| ") {
				t.Errorf("%s/%s: %+v", lang, k, doc)
			}
		}
		if k != "stz" && k != "asr" { // ASR is also the NMOS ALR
			if _, ok := OpcodeCPU(m6502.W65C02, "en", ACME, k, nil); ok {
				t.Errorf("%s has a page on the 65C02", k)
			}
		}
	}
	doc, _ := OpcodeCPU(m6502.M45GS02, "en", ACME, "ldq", nil)
	if !strings.Contains(doc.Markdown, "$42 $42 $A5") || !strings.Contains(doc.Markdown, "$42 $42 $EA $B2") {
		t.Errorf("ldq: %s", doc.Markdown)
	}
	doc, _ = OpcodeCPU(m6502.M45GS02, "en", ACME, "lda", nil)
	if !strings.Contains(doc.Markdown, "$EA $B2") {
		t.Errorf("lda [zp],z: %s", doc.Markdown)
	}
	doc, _ = OpcodeCPU(m6502.M45GS02, "en", ACME, "stz", nil)
	if !strings.Contains(doc.Markdown, "Z register") {
		t.Errorf("stz: %s", doc.Markdown)
	}
	doc, _ = OpcodeCPU(m6502.W65C02, "en", ACME, "stz", nil)
	if strings.Contains(doc.Markdown, "Z register") {
		t.Errorf("65C02 stz: %s", doc.Markdown)
	}
}
