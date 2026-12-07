package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// "10 SYS 2061" and LDA #$01 / STA $D020 / RTS.
var inspectPRG = []byte{
	0x01, 0x08, 0x0b, 0x08, 0x0a, 0x00, 0x9e, '2', '0', '6', '1', 0, 0, 0,
	0xa9, 0x01, 0x8d, 0x20, 0xd0, 0x60,
}

func inspectRig(t *testing.T, name string, data []byte) (*harness, string) {
	t.Helper()
	h := musicRig(t, nil)
	path := filepath.Join(h.s.ws.Project.Root, "build", name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return h, path
}

func TestOpeningAPRGShowsTheInspector(t *testing.T) {
	h, path := inspectRig(t, "demo.prg", inspectPRG)
	if !h.s.openPath(path) {
		t.Fatalf("not opened: %s", h.s.status)
	}
	v := h.s.currentPRG()
	if v == nil || v.path != filepath.Clean(path) {
		t.Fatalf("current tab is not the inspector: %+v", v)
	}
	od := h.s.fgroup().cur().od
	text := string(od.doc.Buf.Bytes())
	for _, want := range []string{
		"Load address:  $0801", "End address:   $0812", "BASIC program that starts with SYS 2061 ($080D)",
		"Entry point:   $080D", "---- BASIC listing (BASIC V2) ----", "---- Disassembly from $080D ----", "LDA #$01", "---- Hex dump ----",
		"0801  0B 08 0A 00",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the report does not contain %q:\n%s", want, text)
		}
	}
	if !od.doc.Buf.ReadOnly() {
		t.Error("the inspector must be read-only")
	}
	if got := h.s.tabTitle(h.s.fgroup().cur()); !strings.Contains(got, "demo.prg") {
		t.Errorf("tab title %q", got)
	}
	// Opening it again shows the same tab.
	n := len(h.s.docs)
	h.s.openPath(path)
	if len(h.s.docs) != n {
		t.Error("a second inspector tab was opened")
	}
	// The file on disk is untouched.
	if b, _ := os.ReadFile(path); string(b) != string(inspectPRG) {
		t.Error("the PRG was changed")
	}
}

func TestInspectorReportIsLocalized(t *testing.T) {
	h, path := inspectRig(t, "demo.prg", inspectPRG)
	tr, _ := i18n.New("pl")
	h.s.tr = tr
	h.s.openPath(path)
	text := string(h.s.fgroup().cur().od.doc.Buf.Bytes())
	for _, want := range []string{"Adres ładowania: $0801", "Listing BASIC (BASIC V2)", "Deasemblacja od $080D", "Zrzut szesnastkowy"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q missing in:\n%s", want, text)
		}
	}
}

func TestInspectorRefusesBadFiles(t *testing.T) {
	h, path := inspectRig(t, "tiny.prg", []byte{1})
	if h.s.openPath(path) || !strings.Contains(h.s.status, "tiny.prg") || h.s.currentPRG() != nil {
		t.Errorf("a one byte file: %q", h.s.status)
	}
	h, path = inspectRig(t, "huge.prg", make([]byte, 2+0x10000+1))
	if h.s.openPath(path) || !strings.Contains(h.s.status, "huge.prg") {
		t.Errorf("an oversized file: %q", h.s.status)
	}
}

func TestInspectorExports(t *testing.T) {
	h, path := inspectRig(t, "demo.prg", inspectPRG)
	h.s.openPath(path)
	if !h.s.cmdEnabled(ide.CmdPrgExportListing) || !h.s.cmdEnabled(ide.CmdPrgExportSource) {
		t.Fatal("the export commands must be enabled in the inspector")
	}
	dir := filepath.Dir(path)

	h.s.disp.Do(ide.CmdPrgExportSource)
	src, err := os.ReadFile(filepath.Join(dir, "demo.asm"))
	if err != nil || string(src) != "* = $080D\n        LDA #$01\n        STA $d020\n        RTS\n" {
		t.Fatalf("source: %q %v (%s)", src, err, h.s.status)
	}
	// A second export never overwrites.
	h.s.openPath(path)
	h.s.disp.Do(ide.CmdPrgExportSource)
	if _, err := os.Stat(filepath.Join(dir, "demo-1.asm")); err != nil {
		t.Fatalf("second export: %v", err)
	}

	h.s.openPath(path)
	h.s.disp.Do(ide.CmdPrgExportListing)
	bas, err := os.ReadFile(filepath.Join(dir, "demo.bas"))
	if err != nil || !strings.Contains(string(bas), "sys") {
		t.Fatalf("listing: %q %v (%s)", bas, err, h.s.status)
	}
	if b, _ := os.ReadFile(path); string(b) != string(inspectPRG) {
		t.Error("the PRG was changed")
	}
}

func TestExportCommandsNeedTheInspector(t *testing.T) {
	h := musicRig(t, nil)
	if h.s.cmdEnabled(ide.CmdPrgExportListing) || h.s.cmdEnabled(ide.CmdPrgExportSource) {
		t.Error("the export commands are enabled in a code tab")
	}
	h.s.prgExportSource() // must not panic
	h.s.prgExportListing()
	// Machine code has no listing, but has a disassembly.
	_, path := inspectRig(t, "code.prg", []byte{0x00, 0xc0, 0xa9, 0x00, 0x60})
	h.s.openPath(path)
	if h.s.cmdEnabled(ide.CmdPrgExportListing) || !h.s.cmdEnabled(ide.CmdPrgExportSource) {
		t.Error("export availability for machine code")
	}
}
