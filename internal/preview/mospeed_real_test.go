package preview

// Rows from files the real MOSpeed 1.0.7.3 wrote; see
// ../toolchain/testdata/mospeed/README.md.

import (
	"context"
	"os"
	"strings"
	"testing"

	"pagezero/internal/toolchain"
)

func realFx(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../toolchain/testdata/mospeed/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func realRows(t *testing.T, prog, src string) *Listing {
	t.Helper()
	prg := realFx(t, prog+".prg")
	load := int(prg[0]) | int(prg[1])<<8
	lines := toolchain.NewBasicLines("src/"+prog+".bas", realFx(t, src))
	l := &Listing{}
	mospeedRows(context.Background(), l, ParseMoSpeedDbg(realFx(t, prog+".prg.dbg")), load, prg[2:], lines, "src/"+prog+".bas", nil)
	l.Index()
	return l
}

func TestMoSpeedRealRows(t *testing.T) {
	l := realRows(t, "loop", "loop.bas")
	if l.Truncated || len(l.Rows) < 40 || len(l.Rows) > 80 {
		t.Fatalf("%d rows, truncated %v", len(l.Rows), l.Truncated)
	}
	// The program part ends with the RTS after JSR END; the runtime is not listed.
	last := l.Rows[len(l.Rows)-1]
	if last.Text != "RTS" || last.Addr != 0x87b {
		t.Errorf("last row: %+v", last)
	}
	// Every instruction row of the numbered lines is mapped to a source line.
	want := map[int]int{10: 1, 20: 2, 30: 3, 40: 4, 50: 5}
	seen := map[int]bool{}
	for _, r := range l.Rows {
		if r.Kind == KindHeader && strings.HasPrefix(r.Text, "line ") || r.Addr < 0x81f {
			continue
		}
		if r.Line == 0 {
			t.Errorf("row without a source line: %+v", r)
		}
		seen[r.Line] = true
	}
	for _, line := range want {
		if !seen[line] {
			t.Errorf("source line %d has no rows", line)
		}
	}
	// Bytes and cycles come from the program: LDY #5 is A0 05, 2 cycles.
	for _, r := range l.Rows {
		if r.Text == "LDY #5" {
			if r.Addr != 0x81f || r.Size != 2 || r.Cycles != 2 || len(r.Bytes) != 2 || r.Bytes[0] != 0xA0 || r.Bytes[1] != 5 || r.Line != 1 {
				t.Errorf("LDY row: %+v", r)
			}
		}
		if r.Text == "STY 53280" && (r.Size != 3 || r.Cycles != 4) {
			t.Errorf("STY row: %+v", r)
		}
	}
	// The sums of a source line add up its rows.
	if s := SumLines(l, "src/loop.bas", 1, 1); s.Bytes != 5 || s.MinCycles != 6 {
		t.Errorf("line 1: %+v", s)
	}
	// ROM names. The generated code calls its own runtime (JSR START), which
	// is no ROM; MOSpeed names the ROM entries itself, so no row is a ROM note.
	for _, r := range l.Rows {
		if r.Note != "" && !strings.HasPrefix(r.Note, "ROM ") {
			t.Errorf("note %q", r.Note)
		}
	}
}

func TestMoSpeedRealRowsOfALabelSource(t *testing.T) {
	l := realRows(t, "labels", "labels.bas")
	// "start:" (BASIC line 100, a rem MOSpeed made) has no code; the three
	// others are source lines 2 to 4.
	for line := 2; line <= 4; line++ {
		if len(l.RowsOfLine("src/labels.bas", line)) == 0 {
			t.Errorf("source line %d has no rows", line)
		}
	}
	var texts []string
	for _, i := range l.RowsOfLines("src/labels.bas", 4, 4) {
		texts = append(texts, l.Rows[i].Text)
	}
	if got := strings.Join(texts, "|"); got != "130 goto start|JMP LINE_100|JSR END|RTS" {
		t.Errorf("line 4: %q", got)
	}
}

func TestMoSpeedRealROMNotes(t *testing.T) {
	prg := realFx(t, "loop.prg")
	load := int(prg[0]) | int(prg[1])<<8
	mem := prg[2:]
	roms := romNames(toolchain.ParseMoSpeedConstants(realFx(t, "loop.prg.nl")))
	es := ParseMoSpeedDbg(realFx(t, "loop.prg.dbg"))
	want := map[string]string{
		"JSR CHROUT":  "ROM CHROUT",  // the KERNAL, named by memmap
		"JSR REALFAC": "ROM REALFAC", // the BASIC ROM, named by MOSpeed
		"JSR FACSTR":  "ROM FACSTR",
		"JSR START":   "", // MOSpeed's own runtime
	}
	seen := map[string]bool{}
	for i, e := range es {
		w, ok := want[e.Text]
		if !ok {
			continue
		}
		r := moSpeedRow(es, i, e.Text, load, mem, roms)
		if r.Note != w {
			t.Errorf("%s at %#x: note %q, want %q", e.Text, e.Addr, r.Note, w)
		}
		if r.Size != 3 || r.Cycles != 6 {
			t.Errorf("%s: %+v", e.Text, r)
		}
		seen[e.Text] = true
	}
	for text := range want {
		if !seen[text] {
			t.Errorf("%s is not in the real listing", text)
		}
	}
	// Without MOSpeed's table a BASIC ROM call shows its address.
	for i, e := range es {
		if e.Text == "JSR REALFAC" {
			if r := moSpeedRow(es, i, e.Text, load, mem, nil); r.Note != "ROM $BBA2" {
				t.Errorf("without names: %q", r.Note)
			}
			break
		}
	}
}
