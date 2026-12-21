package ui

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// petProject writes a small project with a BASIC and an assembler file.
func petProject(t *testing.T) (root, bas, asmf string) {
	t.Helper()
	root = filepath.Join(t.TempDir(), "pet")
	bas = filepath.Join(root, "pet.bas")
	asmf = filepath.Join(root, "main.asm")
	files := map[string]string{
		"pagezero.toml": "name = \"pet\"\n[[targets]]\nname = \"main\"\nsources = [\"main.asm\"]\n",
		"pet.bas":       "10 print \"{clr}{red}Hello {CBM-A}{SHIFT-A}{$c0}{rvon}World{rvof}\"\n20 print \"\"\n",
		"main.asm":      "start lda #$01 ; set\n  sta $d020;border\n  jmp start\n",
	}
	for rel, body := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root, bas, asmf
}

func petHarness(t *testing.T) (*harness, string, string) {
	root, bas, asmf := petProject(t)
	h := newHarnessOpts(t, Options{Path: asmf})
	h.waitTree()
	_ = root
	return h, bas, asmf
}

func TestFormatDocumentCommand(t *testing.T) {
	h, _, asmf := petHarness(t)
	s := h.s
	s.openPath(asmf)
	h.frame()
	if !s.cmdEnabled(ide.CmdEditFormat) {
		t.Fatal("format must be enabled for assembler")
	}
	s.runCommand(ide.CmdEditFormat)
	h.frame()
	got := string(s.fgroup().cur().od.doc.Buf.Bytes())
	want := "start   lda     #$01            ; set\n        sta     $d020           ;border\n        jmp     start\n"
	if got != want {
		t.Fatalf("formatted:\n%q\nwant\n%q", got, want)
	}
	s.runCommand(ide.CmdEditFormat)
	if again := string(s.fgroup().cur().od.doc.Buf.Bytes()); again != want {
		t.Fatal("second run changed the text")
	}
	h.press("Z", key.ModShortcut)
	if undone := string(s.fgroup().cur().od.doc.Buf.Bytes()); !strings.HasPrefix(undone, "start lda") {
		t.Fatalf("one undo should restore the source: %q", undone)
	}
	// The key is bound.
	if s.keymap.Shortcut(ide.CmdEditFormat) == "" {
		t.Fatal("format has no shortcut")
	}
}

func TestPetsciiKeyboardMode(t *testing.T) {
	h, bas, _ := petHarness(t)
	s := h.s
	s.openPath(bas)
	h.frame()
	ed := s.fgroup().cur().ed
	if !s.cmdEnabled(ide.CmdEditPetsciiKeys) {
		t.Fatal("keys must be enabled for BASIC")
	}
	// Off: Ctrl+3 types nothing.
	ed.SetCaret(strings.Index(string(s.fgroup().cur().od.doc.Buf.Bytes()), "20 print \"") + 10)
	h.frame()
	before := string(s.fgroup().cur().od.doc.Buf.Bytes())
	h.press("3", key.ModCtrl)
	if string(s.fgroup().cur().od.doc.Buf.Bytes()) != before {
		t.Fatal("Ctrl+3 typed with the mode off")
	}
	s.runCommand(ide.CmdEditPetsciiKeys)
	h.frame()
	h.press("3", key.ModCtrl)
	h.press("B", key.ModAlt|key.ModShift)
	// Option on macOS also sends the character it makes; it must be dropped.
	h.router.Queue(key.Event{Name: "A", Modifiers: key.ModAlt, State: key.Press})
	h.router.Queue(key.EditEvent{Text: "å"})
	h.frame()
	h.frame()
	got := string(s.fgroup().cur().od.doc.Buf.Bytes())
	if !strings.Contains(got, "20 print \"{red}{SHIFT-B}{CBM-A}\"") {
		t.Fatalf("text %q", got)
	}
	// A plain letter types again afterwards.
	h.typeText("x")
	if got := string(s.fgroup().cur().od.doc.Buf.Bytes()); !strings.Contains(got, "{CBM-A}x\"") {
		t.Fatalf("plain typing broken: %q", got)
	}
}

func TestPetsciiPicker(t *testing.T) {
	h, bas, asmf := petHarness(t)
	s := h.s
	s.openPath(bas)
	h.frame()
	s.fgroup().cur().ed.SetCaret(strings.Index(string(s.fgroup().cur().od.doc.Buf.Bytes()), "20 print \"") + 10)
	s.runCommand(ide.CmdEditPetsciiPicker)
	h.frame()
	h.frame()
	if !s.look.pick.open {
		t.Fatal("picker did not open")
	}
	// The first cell is code $01.
	win := h.size
	cell := 28
	x := (win.X-16*cell)/2 + cell/2
	y := 40 + 30 + cell/2
	h.click(x, y)
	h.frame()
	if got := string(s.fgroup().cur().od.doc.Buf.Bytes()); !strings.Contains(got, "20 print \"{CTRL-A}\"") {
		t.Fatalf("text %q", got)
	}
	h.frame()
	h.frame()
	h.press(key.NameEscape, 0)
	if s.look.pick.open {
		t.Fatal("Esc did not close the picker")
	}
	// A language without PETSCII strings gets a message, not a picker.
	s.openPath(filepath.Join(filepath.Dir(asmf), "pagezero.toml"))
	h.frame()
	s.runCommand(ide.CmdEditPetsciiPicker)
	if s.look.pick.open {
		t.Fatal("picker opened for a file without PETSCII strings")
	}
}

func TestPixelFontToggleRestylesEditors(t *testing.T) {
	h, bas, _ := petHarness(t)
	s := h.s
	s.openPath(bas)
	h.frame()
	ed := s.fgroup().cur().ed
	s.setPixelFont(true, false)
	h.frame()
	if !ed.PixelFont {
		t.Fatal("editor did not take the pixel font")
	}
	s.runCommand(ide.CmdViewPixelFont)
	h.frame()
	if ed.PixelFont {
		t.Fatal("toggle command did not turn it off")
	}
	s.runCommand(ide.CmdViewPetsciiGlyphs)
	if ed.Petscii.Mode != 0 {
		t.Fatal("glyphs not turned off")
	}
}

// TestPetsciiScreenshots renders the pixel font, PETSCII strings in both
// character sets and the picker. It runs only with PZ_SHOTS=<dir>.
func TestPetsciiScreenshots(t *testing.T) {
	dir := os.Getenv("PZ_SHOTS")
	if dir == "" {
		t.Skip("set PZ_SHOTS=<dir> to write screenshots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	h, bas, asmf := petHarness(t)
	h.size = image.Pt(1000, 420)
	s := h.s
	s.openPath(asmf)
	h.frame()
	s.setPixelFont(true, false)
	h.shot(t, dir, "pz-pixel-font-asm.png")
	s.setPixelFont(false, false)
	s.openPath(bas)
	h.frame()
	h.shot(t, dir, "pz-petscii-lower.png")
	s.look.petsciiLower = false
	s.restyleEditors()
	h.shot(t, dir, "pz-petscii-upper.png")
	s.setPixelFont(true, false)
	h.shot(t, dir, "pz-petscii-upper-pixel.png")
	s.runCommand(ide.CmdEditPetsciiPicker)
	h.size = image.Pt(1000, 640)
	h.shot(t, dir, "pz-petscii-picker.png")
}

// Alt+Shift+F is Format; in the C64 keyboard mode it types the shifted
// graphic instead, and with the mode off Format runs from the key.
func TestPetsciiModeKeysBeatShortcuts(t *testing.T) {
	h, bas, asmf := petHarness(t)
	s := h.s
	s.openPath(bas)
	h.frame()
	s.runCommand(ide.CmdEditPetsciiKeys)
	h.frame()
	ed := s.fgroup().cur().ed
	ed.SetCaret(strings.Index(string(s.fgroup().cur().od.doc.Buf.Bytes()), "20 print \"") + 10)
	h.frame()
	h.press("F", key.ModAlt|key.ModShift)
	h.frame()
	if got := string(s.fgroup().cur().od.doc.Buf.Bytes()); !strings.Contains(got, "{SHIFT-F}") {
		t.Fatalf("Alt+Shift+F in the mode: %q", got)
	}
	// The mode off: the key is Format again.
	s.runCommand(ide.CmdEditPetsciiKeys)
	s.openPath(asmf)
	h.frame()
	h.frame()
	h.press("F", key.ModAlt|key.ModShift)
	h.frame()
	want := "start   lda     #$01            ; set\n        sta     $d020           ;border\n        jmp     start\n"
	if got := string(s.fgroup().cur().od.doc.Buf.Bytes()); got != want {
		t.Fatalf("Alt+Shift+F with the mode off: %q", got)
	}
}

// C47-P6: macOS says Option, the others say Alt.
func TestPetsciiKeysOnMessageNamesTheOSKey(t *testing.T) {
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	if m := tr.T(petsciiKeysOnKey("darwin")); !strings.Contains(m, "Option+") || strings.Contains(m, "Alt+") {
		t.Errorf("darwin: %q", m)
	}
	if m := tr.T(petsciiKeysOnKey("windows")); !strings.Contains(m, "Alt+") {
		t.Errorf("windows: %q", m)
	}
}
