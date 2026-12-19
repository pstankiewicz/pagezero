package ide

import (
	"context"
	"slices"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/ide/idetest"
)

func useEnv() InlayEnv {
	syms := map[string]int64{"border": 0xD020, "ptr": 0xFB, "tab": 0x1000, "vec": 0x0314, "_loc": 0x2000}
	return InlayEnv{Symbol: func(n string) (int64, bool) { v, ok := syms[n]; return v, ok }}
}

func TestInlineUseOfAcrossSyntaxes(t *testing.T) {
	tests := []struct {
		row  string
		regs RegSet
		refs []InlineRef
	}{
		{"  lda #$05", RegA, nil},
		{"  lda border", RegA, []InlineRef{{"border", InlineSpan{0xD020, InlineByte, false}}}},
		{"  sta $d021 ; comment", RegA, []InlineRef{{"", InlineSpan{0xD021, InlineByte, false}}}},
		{"loop: ldx tab,y", RegX, []InlineRef{{"tab", InlineSpan{0x1000, InlineIndexY, false}}}}, // X is loaded; Y indexes
		{"  lda (ptr),y", RegA | RegY, []InlineRef{{"ptr", InlineSpan{0xFB, InlinePtrY, true}}}},
		{"  lda (ptr,x)", RegA | RegX, []InlineRef{{"ptr", InlineSpan{0xFB, InlinePtrX, true}}}},
		{"  jmp (vec)", 0, []InlineRef{{"vec", InlineSpan{0x0314, InlineWord, false}}}},
		{"  jmp tab", 0, nil},
		{"  jsr tab", 0, nil},
		{"  bne loop", 0, nil},
		{"  inx", RegX, nil},
		{"  asl", RegA, nil},
		{"  asl a", RegA, nil},
		{"  tax", RegA | RegX, nil},
		{"  lda z:ptr", RegA, []InlineRef{{"ptr", InlineSpan{0xFB, InlineByte, true}}}}, // ca65
		{"  lda a:border", RegA, []InlineRef{{"border", InlineSpan{0xD020, InlineByte, false}}}},
		{"  inc $d020", 0, []InlineRef{{"", InlineSpan{0xD020, InlineByte, false}}}},
		{"  lda unknown", RegA, nil},
		{"label:", 0, nil},
		{"  !byte 1,2", 0, nil},
		{"", 0, nil},
	}
	for _, tc := range tests {
		got := InlineUseOf(tc.row, useEnv())
		want := tc.regs
		if tc.row == "loop: ldx tab,y" {
			want |= RegY
		}
		if got.Regs != want {
			t.Errorf("%q: regs %03b, want %03b", tc.row, got.Regs, want)
		}
		if !slices.Equal(got.Refs, tc.refs) {
			t.Errorf("%q: refs %+v, want %+v", tc.row, got.Refs, tc.refs)
		}
	}
}

func TestInlineUseOfDialects(t *testing.T) {
	// The line reader is shared by the dialects: ACME ("lda border"), 64tass
	// ("lda #<tab", "lda tab,x"), KickAssembler ("lda border") and ca65
	// ("lda a:border", "lda @local"). Directive lines use nothing.
	for _, row := range []string{
		".byte 1", "!word tab", ".proc main", "* = $c000", ".segment \"CODE\"", ".const x = 1", "x = 5",
	} {
		if u := InlineUseOf(row, useEnv()); !u.Empty() {
			t.Errorf("%q uses %+v", row, u)
		}
	}
	if u := InlineUseOf("  lda #<tab", useEnv()); u.Regs != RegA || len(u.Refs) != 0 {
		t.Errorf("immediate: %+v", u)
	}
	if u := InlineUseOf("  sta tab+2,x", useEnv()); len(u.Refs) != 1 || u.Refs[0].Addr != 0x1002 || u.Refs[0].Name != "" || u.Refs[0].Kind != InlineIndexX {
		t.Errorf("expression: %+v", u)
	}
}

func inlineDebug(t *testing.T) (*Debug, *idetest.Session) {
	t.Helper()
	fake := idetest.New()
	return newDebug(fake, &Breakpoints{}, nil, false, nil), fake
}

func TestFetchInlineReadsMergedAndFollowsPointers(t *testing.T) {
	d, fake := inlineDebug(t)
	fake.Mem[0xD020] = 0x0E
	fake.Mem[0x1005] = 0x55
	fake.Mem[0xFB], fake.Mem[0xFC] = 0x00, 0x20 // ptr = $2000
	fake.Mem[0x2003] = 0x77
	fake.Mem[0x0314], fake.Mem[0x0315] = 0x31, 0xEA
	spans := []InlineSpan{
		{0xD020, InlineByte, false},
		{0x1000, InlineIndexX, false},
		{0xFB, InlinePtrY, true},
		{0x0314, InlineWord, false},
	}
	var snap Snapshot
	d.fetchInline(context.Background(), spans, debugger.Registers{X: 5, Y: 3}, &snap)
	if len(snap.Inline) != 4 {
		t.Fatalf("%d values", len(snap.Inline))
	}
	if v := snap.Inline[0]; !v.HasVal || v.Val != 0x0E {
		t.Errorf("byte: %+v", v)
	}
	if v := snap.Inline[1]; !v.HasVal || v.Val != 0x55 || v.Eff != 0x1005 {
		t.Errorf("indexed: %+v", v)
	}
	if v := snap.Inline[2]; !v.HasPtr || v.Ptr != 0x2000 || !v.HasVal || v.Val != 0x77 || v.Eff != 0x2003 {
		t.Errorf("(zp),y: %+v", v)
	}
	if v := snap.Inline[3]; !v.HasPtr || v.Ptr != 0xEA31 || v.HasVal {
		t.Errorf("word: %+v", v)
	}
	// Two rounds at most: the first reads $0314 and $FB as blocks, plus the
	// two others; the second only the pointer target.
	if n := len(fake.Calls()); n > 6 {
		t.Errorf("%d reads: %v", n, fake.Calls())
	}
}

func TestFetchInlineWrapsInTheZeroPage(t *testing.T) {
	d, fake := inlineDebug(t)
	fake.Mem[0x00FF], fake.Mem[0x0000] = 0x34, 0x12
	fake.Mem[0x1234] = 0x9A
	fake.Mem[0x0005] = 0x42
	var snap Snapshot
	d.fetchInline(context.Background(), []InlineSpan{
		{0xFF, InlinePtrZ, true},   // the high byte is at $00
		{0xF0, InlineIndexX, true}, // $F0 + $15 wraps to $05
	}, debugger.Registers{X: 0x15}, &snap)
	if v := snap.Inline[0]; v.Ptr != 0x1234 || v.Val != 0x9A {
		t.Errorf("pointer at $FF: %+v", v)
	}
	if v := snap.Inline[1]; v.Eff != 0x05 || v.Val != 0x42 {
		t.Errorf("wrapped index: %+v", v)
	}
}

func TestFetchInlineCapsTheSpans(t *testing.T) {
	d, _ := inlineDebug(t)
	spans := make([]InlineSpan, 200)
	for i := range spans {
		spans[i] = InlineSpan{Addr: uint16(0x1000 + i*40)}
	}
	var snap Snapshot
	d.fetchInline(context.Background(), spans, debugger.Registers{}, &snap)
	if len(snap.Inline) != MaxInlineSpans {
		t.Fatalf("%d values, want %d", len(snap.Inline), MaxInlineSpans)
	}
}
