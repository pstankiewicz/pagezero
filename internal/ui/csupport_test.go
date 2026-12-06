package ui

import (
	"errors"
	"image"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	pzbuild "pagezero/internal/build"
	"pagezero/internal/cheaders"
	"pagezero/internal/editor/view"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/lsp"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

const testMachineH = `#define COLOR_BLUE    0x06            /* the default border */
#define COLOR_NAVY    COLOR_BLUE
#define CHIP          (*(struct __chip*)0xD000)
struct __chip {
    unsigned char   ctrl;       /* Control register */
    unsigned char   pad[2];
    unsigned char   colors[4];  /* Colours */
};
void __fastcall__ say (const char* s);
/* Print a string */
`

func testIndex() *cheaders.Index {
	x := cheaders.NewIndex()
	cheaders.ParseHeader(testMachineH, "machine.h", x, map[string]int{})
	return x
}

const cProject = "name = \"demo\"\n[[targets]]\nlanguage = \"c\"\ncompiler = \"cc65\"\nsources = [\"src/main.c\"]\n"

// noClangd is a harness whose project has a C file and no language server.
func noClangd(t *testing.T, text string, set settings.Settings) *harness {
	t.Helper()
	return noClangdIn(t, text, set, true)
}

// noClangdIn is noClangd with the project folder trusted or not.
func noClangdIn(t *testing.T, text string, set settings.Settings, trusted bool) *harness {
	t.Helper()
	root := writeProject(t, map[string]string{"pagezero.toml": cProject, "src/main.c": text})
	if trusted {
		set.Trust.Folders = []string{root}
	}
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	deps := ide.DefaultDeps()
	deps.LoadSettings = func() (settings.Settings, error) { return set, nil }
	opts := Options{Tr: tr, Path: root, Deps: &deps, Config: &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}}
	h := &harness{t: t, size: image.Pt(1100, 640)}
	h.s = newState(opts, func() {})
	h.s.lsp.mk = func(settings.Settings, ide.Workspace, func()) (*lsp.Manager, error) {
		return nil, settings.ErrNotFound
	}
	h.frame()
	h.frame()
	// The project loads in the background; wait for it.
	h.waitFor("main.c shown", func() bool { return strings.HasSuffix(h.s.doc.Path, "main.c") })
	h.s.cSettings()
	// The real headers may be being read; let that end before the test index replaces them.
	h.waitFor("the header read", func() bool { return !h.s.cs.loading })
	h.s.cs.idx = testIndex()
	return h
}

func hoverOn(h *harness, text, word string) int {
	i := strings.Index(text, word)
	if i < 0 {
		h.t.Fatalf("no %q in the text", word)
	}
	return i
}

// Ported from test_hover (plugin test_csupport.py, MIT): with no clangd the
// header index answers.
func TestParityHoverFromTheHeaderIndex(t *testing.T) {
	text := "void f(void) {\n    CHIP.ctrl = COLOR_NAVY;\n    say(\"x\");\n    POKE(0xD020, 1); // COLOR_BLUE\n}\n"
	h := noClangd(t, text, settings.Default())
	hover := func(word string) string {
		h.s.ed.HideHover()
		h.s.hover(h.s.cur, h.s.ed, hoverOn(h, text, word))
		return h.s.ed.HoverText()
	}
	if got := hover("ctrl"); !strings.HasPrefix(got, "CHIP.ctrl · $D000") || !strings.Contains(got, "struct __chip: Control register") {
		t.Errorf("ctrl: %q", got)
	}
	if got := hover("CHIP"); !strings.Contains(got, "struct __chip at $D000") {
		t.Errorf("CHIP: %q", got)
	}
	if got := hover("COLOR_NAVY"); !strings.Contains(got, "#define COLOR_NAVY COLOR_BLUE") || !strings.Contains(got, "As a colour: blue") {
		t.Errorf("COLOR_NAVY: %q", got)
	}
	if got := hover("say"); !strings.Contains(got, "void __fastcall__ say") || !strings.Contains(got, "machine.h (cc65)") {
		t.Errorf("say: %q", got)
	}
	if got := hover("0xD020"); !strings.Contains(got, "$D020 · 53280") || !strings.Contains(strings.ToLower(got), "border") {
		t.Errorf("0xD020: %q", got)
	}
	// The word in the trailing comment is not hovered.
	i := strings.LastIndex(text, "COLOR_BLUE")
	h.s.ed.HideHover()
	h.s.hover(h.s.cur, h.s.ed, i)
	if h.s.ed.HoverShown() {
		t.Errorf("hover in a comment: %q", h.s.ed.HoverText())
	}
}

// Ported from test_completion: members after a register block, and names by
// prefix.
func TestParityCompletionFallsBackToTheIndex(t *testing.T) {
	text := "void f(void) {\n    CHIP.c\n    COL\n}\n"
	h := noClangd(t, text, settings.Default())
	h.s.ed.SetCaret(strings.Index(text, "CHIP.c") + len("CHIP.c"))
	h.s.lspComplete(h.s.cur, h.s.ed, false)
	if !h.s.ed.CompletionOpen() {
		t.Fatal("no popup for CHIP.c")
	}
	h.press(key.NameReturn, 0)
	if !strings.Contains(string(h.s.doc.Buf.Bytes()), "CHIP.ctrl\n") {
		t.Fatalf("text %q", h.s.doc.Buf.Bytes())
	}
	h.s.ed.SetCaret(strings.Index(string(h.s.doc.Buf.Bytes()), "COL") + 3)
	h.s.lspComplete(h.s.cur, h.s.ed, false)
	if !h.s.ed.CompletionOpen() {
		t.Fatal("no popup for COL")
	}
	h.press(key.NameReturn, 0)
	if !strings.Contains(string(h.s.doc.Buf.Bytes()), "\n    COLOR_BLUE\n") {
		t.Fatalf("text %q", h.s.doc.Buf.Bytes())
	}
	// a member of the user's own struct: nothing from the headers
	h.s.ed.SetCaret(strings.Index(string(h.s.doc.Buf.Bytes()), "}"))
	h.typeText("s.co")
	h.s.ed.CloseCompletion()
	h.s.lspComplete(h.s.cur, h.s.ed, false)
	if h.s.ed.CompletionOpen() {
		t.Error("a popup for a member of the user's struct")
	}
}

func TestHoverPrefersClangdAndFallsBack(t *testing.T) {
	text := "COLOR_BLUE;\nBAD;\n"
	root := writeProject(t, map[string]string{"pagezero.toml": cProject, "src/main.c": text})
	srv := newFakeServer()
	h := lspHarness(t, root, srv)
	h.waitFor("clangd", func() bool { return h.s.lspStatusText() == "clangd" })
	h.s.cSettings()
	h.s.cs.idx = testIndex()
	h.s.hover(h.s.cur, h.s.ed, hoverOn(h, text, "BAD"))
	h.waitFor("clangd's hover", func() bool { return h.s.ed.HoverText() == "fake hover" })
	h.s.ed.HideHover()
	// clangd knows nothing on the first line: the index answers.
	h.s.hover(h.s.cur, h.s.ed, hoverOn(h, text, "COLOR_BLUE"))
	h.waitFor("the index's hover", func() bool { return strings.Contains(h.s.ed.HoverText(), "#define COLOR_BLUE") })
}

// Ported from test_no_check_when_switched_off.
func TestParityNoCheckWhenSwitchedOff(t *testing.T) {
	set := settings.Default()
	set.LSP.CheckOnSave = false
	h := noClangd(t, "int main(void){return 0;}\n", set)
	h.s.csCheckOnSave(h.s.cur)
	if len(h.s.cs.checkTok) != 0 {
		t.Fatal("a check was started")
	}
	// On: a token is taken for the file.
	on := noClangd(t, "int main(void){return 0;}\n", settings.Default())
	on.s.cs.set.Tools.CC65 = "/nonexistent/cc65"
	on.s.csCheckOnSave(on.s.cur)
	if len(on.s.cs.checkTok) != 1 {
		t.Fatalf("tokens %v", on.s.cs.checkTok)
	}
}

// Ported from test_the_check_on_save_needs_a_trusted_folder: the check runs in
// a trusted folder only. A folder is untrusted when the list does not have it
// (False) or cannot be read (None, the editor without trust of the plugin);
// the reason is said once.
func TestParityTheCheckOnSaveNeedsATrustedFolder(t *testing.T) {
	for _, c := range []struct {
		name string
		mode string // "trusted", "untrusted", "unreadable"
		runs bool
	}{{"trusted", "trusted", true}, {"untrusted", "untrusted", false}, {"unreadable", "unreadable", false}} {
		t.Run(c.name, func(t *testing.T) {
			h := noClangdIn(t, "int main(void){return 0;}\n", settings.Default(), c.mode == "trusted")
			if c.mode == "unreadable" {
				h.s.lsp.load = func() (settings.Settings, error) { return settings.Settings{}, errors.New("broken") }
				h.s.reloadTrust()
			}
			h.s.cs.set.Tools.CC65 = "/nonexistent/cc65"
			h.s.csCheckOnSave(h.s.cur)
			if got := len(h.s.cs.checkTok) == 1; got != c.runs {
				t.Fatalf("check started: %v, want %v", got, c.runs)
			}
			if c.runs {
				return
			}
			want := h.s.tr.TF("c_check_unavailable", map[string]any{"Err": h.s.tr.T("c_check_needs_trust")})
			if h.s.status != want {
				t.Errorf("status %q, want %q", h.s.status, want)
			}
			h.s.status = ""
			h.s.csCheckOnSave(h.s.cur) // the next save does not say it again
			if h.s.status != "" {
				t.Errorf("said again: %q", h.s.status)
			}
		})
	}
}

func TestCheckMessagesBecomeUnderlinesAndProblems(t *testing.T) {
	h := noClangd(t, "int main(void)\n{\n    return nope;\n}\n", settings.Default())
	od := h.s.cur
	h.s.csShowCheck(od, []toolchain.Diagnostic{
		{Line: 3, Severity: toolchain.Error, Message: "Undefined symbol: 'nope'", Tool: "cc65"},
		{Line: 0, Severity: toolchain.Error, Message: "no place"},
	})
	if h.s.probs.Len() != 1 {
		t.Fatalf("problems %d", h.s.probs.Len())
	}
	if p := h.s.probs.At(0); p.File != "src/main.c" || p.Line != 3 || p.Tool != "cc65" || p.Severity != toolchain.Error {
		t.Fatalf("problem %+v", p)
	}
	if sq := h.s.lspSquiggles(od, 2, nil); len(sq) != 1 || sq[0].Start != 0 || sq[0].End != -1 || sq[0].Severity != view.SquiggleError {
		t.Fatalf("squiggles %+v", sq)
	}
	h.s.csShowCheck(od, nil) // a clean check clears them
	if h.s.probs.Len() != 0 || len(h.s.lspSquiggles(od, 2, nil)) != 0 {
		t.Fatal("old messages stay")
	}
}

// The real cc65, when installed: save a broken file and the error appears.
func TestRealCheckOnSave(t *testing.T) {
	p := pzbuild.ResolvePrograms(settings.Default())
	if p.CC65 == "" || p.Ca65 == "" || p.Ld65 == "" || p.CC65Home == "" {
		t.Skip("cc65 is not installed")
	}
	h := noClangd(t, "int main(void)\n{\n    return nope;\n}\n", settings.Default())
	if !h.s.saveDoc(h.s.cur) {
		t.Fatal("save failed")
	}
	h.waitFor("the cc65 message", func() bool {
		for i := 0; i < h.s.probs.Len(); i++ {
			if q := h.s.probs.At(i); q.Tool == "cc65" && q.Line == 3 {
				return true
			}
		}
		return false
	})
}

func TestHeaderIndexIsReadOnceAndRetried(t *testing.T) {
	h := noClangd(t, "int main(void){return 0;}\n", settings.Default())
	c := &h.s.cs
	c.idx = nil
	c.tc = func(string) (toolchainInfo, bool) { return toolchainInfo{kind: "cc65", home: t.TempDir()}, true }
	h.waitFor("a failed read", func() bool { return !c.failedAt.IsZero() && !c.loading })
	if c.idx != nil {
		t.Fatal("an index of nothing was kept")
	}
	failed := c.failedAt
	for range 3 {
		h.frame()
	}
	if c.failedAt != failed || c.loading {
		t.Fatal("it tried again at once")
	}
}
