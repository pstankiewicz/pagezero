package ui

import (
	"image"
	"testing"
)

// R67B-R2: a picture scan that panics ends the "looking" state as an empty
// result and wakes the window.
func TestImportScanPanicEndsScanning(t *testing.T) {
	r := newDockRig(t, image.Pt(800, 600))
	d := &importDlg{scanning: true}
	woke := false
	d.scan("root", func(string) []string { panic("walk") }, func() { woke = true })
	if !woke {
		t.Fatal("the window was not woken")
	}
	r.s.pollImport(d)
	if d.scanning || len(d.files) != 0 {
		t.Fatalf("scanning %v files %v after a failed scan", d.scanning, d.files)
	}
	d.scanning = true
	d.scan("root", func(string) []string { return []string{"a.png"} }, func() {})
	r.s.pollImport(d)
	if d.scanning || len(d.files) != 1 {
		t.Fatalf("scanning %v files %v", d.scanning, d.files)
	}
}
