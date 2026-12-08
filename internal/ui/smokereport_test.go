package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSmokeWriterWritesOnChange(t *testing.T) {
	p := filepath.Join(t.TempDir(), "r.json")
	w := &smokeWriter{path: p}
	w.write(SmokeReport{Title: "a", Tabs: []string{"x"}})
	st1, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	w.write(SmokeReport{Title: "a", Tabs: []string{"x"}}) // same: no rewrite
	w.write(SmokeReport{Title: "b", Modal: "Unsaved changes", Buttons: []string{"Save All"}})
	data, _ := os.ReadFile(p)
	var got SmokeReport
	if err := json.Unmarshal(data, &got); err != nil || got.Title != "b" || got.Modal != "Unsaved changes" {
		t.Fatalf("report = %s (%v)", data, err)
	}
	if st1.Size() == 0 {
		t.Fatal("empty first report")
	}
	var nilw *smokeWriter
	nilw.write(SmokeReport{}) // no flag: nothing happens
}
