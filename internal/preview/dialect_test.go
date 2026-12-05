package preview

import "testing"

// A .sbs file is tokenized with the words of Simons' BASIC: HIRES is the
// two bytes $64 $01 after the link and the line number.
func TestBasicListingDialect(t *testing.T) {
	if !(Basic{}).Handles("p.sbs") || !(Basic{}).Handles("p.tsb") {
		t.Fatal("Basic does not handle .sbs and .tsb")
	}
	l := build(t, Basic{}, "p.sbs", "10 hires 0,1\n")
	if len(l.Rows) < 2 {
		t.Fatalf("rows: %v", l.Diags)
	}
	if r := l.Rows[1]; r.Bytes[4] != 0x64 || r.Bytes[5] != 0x01 {
		t.Errorf("bytes: % x", r.Bytes)
	}
}
