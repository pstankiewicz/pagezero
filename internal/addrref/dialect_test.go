package addrref

import (
	"strings"
	"testing"

	"pagezero/internal/lang/basic"
)

func TestBasicCRLFAndDialects(t *testing.T) {
	check(t, "crlf", LangBasic, "10 V=53248\r\n20 POKE V+|32,0\r\n", want{addr: 0xD020, strong: true})
	for _, d := range basic.Dialects() {
		i := strings.IndexByte("10 POKE 5328|0,1\n", '|')
		text := newText("10 POKE 53280,1\n")
		doc := Scan(LangBasic, d, text)
		refs := doc.Resolve(text, i, testEnv(), d)
		if len(refs) == 0 || !refs[0].Known || refs[0].Addr != 0xD020 {
			t.Errorf("%s: %+v", d.Name, refs)
		}
	}
}

// A hand check of the shape of a Ref for the window.
func TestRefRange(t *testing.T) {
	src := "  sta $D000+32 ; x\n"
	tx := newText(src)
	d := Scan(LangAsm, nil, tx)
	refs := d.Resolve(tx, strings.Index(src, "D000")+1, testEnv(), nil)
	if len(refs) == 0 {
		t.Fatal("no reference")
	}
	r := refs[0]
	if got := src[r.Start:r.End]; got != "$D000+32" {
		t.Errorf("range covers %q", got)
	}
	if r.Via != ViaExpr || !r.Strong || r.Addr != 0xD020 {
		t.Errorf("%+v", r)
	}
	// The token alone comes second.
	if len(refs) < 2 || src[refs[1].Start:refs[1].End] != "$D000" || refs[1].Addr != 0xD000 {
		t.Errorf("refs: %+v", refs)
	}
}
