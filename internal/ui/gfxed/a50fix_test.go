package gfxed

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/gfx"
)

// A raw file of 63-byte sprites is written back with the same layout (A50-B3).
func TestSprites63RoundTrip(t *testing.T) {
	in := make([]byte, 5*63)
	for i := range in {
		in[i] = byte(i*7 + 1)
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "s.bin")
	if err := os.WriteFile(p, in, 0o644); err != nil {
		t.Fatal(err)
	}
	ed, err := Open(tr(t), p, &Choice{ID: "gfx_choice_sprites", Kind: KindSprites})
	if err != nil {
		t.Fatal(err)
	}
	out, _, err := ed.Encode("")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, in) {
		t.Fatalf("saved %d bytes, read %d", len(out), len(in))
	}
	// 64-byte files stay 64-byte files.
	in64 := make([]byte, 3*64)
	p64 := filepath.Join(dir, "s64.bin")
	os.WriteFile(p64, in64, 0o644)
	ed, err = Open(tr(t), p64, &Choice{ID: "gfx_choice_sprites", Kind: KindSprites})
	if err != nil {
		t.Fatal(err)
	}
	if out, _, _ = ed.Encode(""); len(out) != len(in64) {
		t.Fatalf("64-byte file saved as %d bytes", len(out))
	}
}

// Saving a Petmate project keeps the fields the editor does not model (A50-B4).
func TestPetmateKeepsUnknownFields(t *testing.T) {
	cells := func(code int) string {
		row := ""
		for x := 0; x < 40; x++ {
			if x > 0 {
				row += ","
			}
			row += `{"code":` + string(rune('0'+code)) + `,"color":1}`
		}
		return row
	}
	rows := ""
	for y := 0; y < 25; y++ {
		if y > 0 {
			rows += ","
		}
		rows += "[" + cells(2) + "]"
	}
	src := `{"version":3,"zoom":{"zoomLevel":2},"customFonts":{"f1":{"name":"x","font":[1,2,3]}},` +
		`"screens":[0],"framebufs":[{"width":40,"height":25,"backgroundColor":6,"borderColor":14,` +
		`"borderWidth":4,"charset":"upper","name":"s","customFont":"f1","framebuf":[` + rows + `]}]}`
	ed, err := FromBytes(tr(t), "p.petmate", []byte(src), nil)
	if err != nil {
		t.Fatal(err)
	}
	ts := ed.model().(*gfx.TextScreen)
	if err := ts.SetCell(0, 0, gfx.Cell{Code: 65, Colour: 1}); err != nil {
		t.Fatal(err)
	}
	out, _, err := ed.Encode("")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"zoom", "customFonts", "version"} {
		if doc[k] == nil {
			t.Errorf("document field %q lost", k)
		}
	}
	if string(doc["version"]) != "3" {
		t.Errorf("version %s, want 3", doc["version"])
	}
	var frames []map[string]json.RawMessage
	if err := json.Unmarshal(doc["framebufs"], &frames); err != nil || len(frames) != 1 {
		t.Fatalf("framebufs: %v %d", err, len(frames))
	}
	for _, k := range []string{"borderWidth", "customFont"} {
		if frames[0][k] == nil {
			t.Errorf("screen field %q lost", k)
		}
	}
	var fb [][]struct{ Code int }
	if err := json.Unmarshal(frames[0]["framebuf"], &fb); err != nil || fb[0][0].Code != 65 {
		t.Errorf("edit not saved: %v", err)
	}
}

// The status says once that the oldest undo steps were dropped (A50-P1).
func TestUndoTrimmedStatus(t *testing.T) {
	bm := gfx.NewBitmap(false)
	ed, err := NewEditor(tr(t), bm)
	if err != nil {
		t.Fatal(err)
	}
	w, h := bm.Size()
	vals := make([]int, w*h)
	said := false
	for i := 0; i < 400; i++ {
		for j := range vals {
			vals[j] = i & 1
		}
		if err := ed.Edit(func() error { return bm.Write(0, 0, w, h, vals) }); err != nil {
			t.Fatal(err)
		}
		if ed.Status() == tr(t).T("gfx_undo_trimmed") {
			if said {
				t.Fatal("reported twice")
			}
			said = true
			ed.SetStatus("")
		}
	}
	if !said {
		t.Fatal("trimmed history not reported")
	}
}
