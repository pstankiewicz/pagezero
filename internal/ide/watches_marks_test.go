package ide

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"pagezero/internal/m6502"
)

func TestWatchesStore(t *testing.T) {
	var w Watches
	if err := w.Add("counter"); err != nil {
		t.Fatal(err)
	}
	_ = w.Add("counter") // a duplicate is ignored
	if err := w.Add("b($d020), hex"); err != nil {
		t.Fatal(err)
	}
	err := w.Add("1 +")
	var me *MsgError
	if !errors.As(err, &me) || me.Key != "watchx_syntax" {
		t.Fatalf("bad text: %v", err)
	}
	if got := w.List(); len(got) != 2 {
		t.Fatalf("list %v", got)
	}
	if err := w.Replace(0, "total"); err != nil || w.List()[0] != "total" {
		t.Errorf("replace: %v %v", err, w.List())
	}
	if err := w.Replace(1, "  "); err != nil || w.Len() != 1 {
		t.Errorf("empty replace removes: %v %d", err, w.Len())
	}
	for i := 0; w.Len() < MaxWatches; i++ {
		_ = w.Add(fmt.Sprintf("%d", i+1000))
	}
	if err := w.Add("w($400)"); err == nil || !strings.Contains(err.Error(), "at most") {
		t.Errorf("cap: %v", err)
	}
	seq := w.Seq()
	w.Restore([]string{"a", "1 +", "b(1)"})
	if got := w.List(); len(got) != 2 || w.Seq() == seq {
		t.Errorf("restore drops bad texts: %v", got)
	}
}

func TestDataMarks(t *testing.T) {
	var m DataMarks
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(m.Mark(0x0810, 0x081F, MarkData))
	must(m.Mark(0x0820, 0x082F, MarkData)) // touches: merged
	if got := m.List(); len(got) != 1 || got[0].Start != 0x0810 || got[0].End != 0x082F {
		t.Fatalf("merge: %+v", got)
	}
	must(m.Mark(0x0818, 0x081B, MarkText)) // splits
	if got := m.List(); len(got) != 3 || got[0].End != 0x0817 || got[1].Kind != MarkText || got[2].Start != 0x081C {
		t.Fatalf("split: %+v", got)
	}
	if mk, ok := m.At(0x081A); !ok || mk.Kind != MarkText {
		t.Errorf("At: %+v %v", mk, ok)
	}
	if _, ok := m.At(0x0830); ok {
		t.Error("0830 is not marked")
	}
	m.Clear(0x0810, 0x0819)
	if got := m.List(); got[0].Start != 0x081A {
		t.Errorf("clear: %+v", got)
	}
	if m.Mark(5, 4, MarkData) == nil || m.Mark(1, 2, "junk") == nil {
		t.Error("bad marks accepted")
	}
	// Save and restore through JSON, with garbage in it.
	data, _ := json.Marshal(m.Export())
	var saved []DataMarkState
	_ = json.Unmarshal(data, &saved)
	saved = append(saved, DataMarkState{Start: -1, End: 5, Kind: "data"}, DataMarkState{Start: 1, End: 0x10000, Kind: "data"}, DataMarkState{Start: 1, End: 2, Kind: "x"})
	var n DataMarks
	n.Restore(saved)
	if fmt.Sprint(n.List()) != fmt.Sprint(m.List()) {
		t.Errorf("restore: %v vs %v", n.List(), m.List())
	}
	m.ClearAll()
	if m.Len() != 0 {
		t.Error("ClearAll")
	}
}

func TestParseMark(t *testing.T) {
	cases := []struct {
		in         string
		from       uint16
		start, end uint16
		kind       MarkKind
		clear      bool
		bad        bool
	}{
		{"data", 0xC000, 0xC000, 0xC000, MarkData, false, false},
		{"TEXT +16", 0xC000, 0xC000, 0xC00F, MarkText, false, false},
		{"word $c010", 0xC000, 0xC000, 0xC010, MarkWord, false, false},
		{"code $c000-$c01f", 0xC100, 0xC000, 0xC01F, MarkCode, false, false},
		{"screen $c000..$c003", 0, 0xC000, 0xC003, MarkScreen, false, false},
		{"clear +4", 0x10, 0x10, 0x13, "", true, false},
		{"data +0", 0, 0, 0, "", false, true},
		{"data +70000", 0, 0, 0, "", false, true},
		{"data $0f", 0x20, 0, 0, "", false, true},
		{"junk", 0, 0, 0, "", false, true},
		{"", 0, 0, 0, "", false, true},
		{"data a b", 0, 0, 0, "", false, true},
		{"data +10", 0xFFF8, 0, 0, "", false, true},
	}
	for _, c := range cases {
		s, e, k, cl, err := ParseMark(nil, c.from, c.in)
		if c.bad {
			if err == nil {
				t.Errorf("%q: accepted", c.in)
			}
			continue
		}
		if err != nil || s != c.start || e != c.end || k != c.kind || cl != c.clear {
			t.Errorf("%q: %x %x %q %v %v", c.in, s, e, k, cl, err)
		}
	}
}

func TestMarkerStyles(t *testing.T) {
	var m DataMarks
	_ = m.Mark(0x0800, 0x0805, MarkText)
	_ = m.Mark(0x0806, 0x0809, MarkCode)
	mem := []byte("HELLO!\xea\xea\xea\xea")
	got := m6502.DisassembleWith(mem, 0x0800, 10, nil, newMarker(&m, nil))
	if got[0].Text != `.text "HELLO!"` || got[1].Text != "NOP" {
		t.Errorf("rows: %q %q", got[0].Text, got[1].Text)
	}
}

func TestSessionKeepsWatchesAndMarks(t *testing.T) {
	ws := &WorkspaceState{Watches: []string{"a", strings.Repeat("x", 500)}, DataMarks: []DataMarkState{{1, 2, "data"}, {5, 3, "data"}}}
	ws.validate()
	if len(ws.Watches) != 1 || len(ws.DataMarks) != 1 {
		t.Errorf("validate: %+v", ws)
	}
}
