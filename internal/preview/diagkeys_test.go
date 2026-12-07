package preview

import "testing"

func TestBasicListingKeepsMessageKeys(t *testing.T) {
	l := build(t, Basic{}, "p.bas", "10 print 1\n10 print 2\n")
	if len(l.Diags) == 0 || len(l.DiagKeys) != len(l.Diags) {
		t.Fatalf("%v %v", l.Diags, l.DiagKeys)
	}
	k := l.DiagKeys[0]
	if k.Key != "bas_line_dup" || len(k.Args) != 2 || k.Loc != "p.bas:2: " {
		t.Fatalf("%+v", k)
	}
	s := build(t, SBasic{}, "p.sbas", "goto nowhere\n")
	if len(s.DiagKeys) == 0 || s.DiagKeys[0].Key != "sb_no_label" || s.DiagKeys[0].Args[0] != "nowhere" {
		t.Fatalf("%+v", s.DiagKeys)
	}
}
