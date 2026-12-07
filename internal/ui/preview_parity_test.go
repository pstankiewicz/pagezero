package ui

// Ported from the C64 Studio plugin's test_cview.py (MIT, see
// THIRD_PARTY_NOTICES.md): what the 6502 panel does with a C file. The
// plugin's pane is a web page driven by messages; PageZero's is the native
// panel of preview.go, so these tests look at the panel state and the
// request it builds.

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"pagezero/internal/ide"
	"pagezero/internal/preview"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// test_the_provider_and_the_command, test_the_key_needs_a_c64_c_file: the
// command works on a C file with the C provider; a header (or any other file
// nobody handles) gets "no preview", and nothing is compiled.
func TestParityPreviewProviderForCAndHeader(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nlanguage = \"c\"\ncompiler = \"oscar64\"\nsources = [\"main.c\"]\n",
		"main.c":        "#include \"util.h\"\nint main(void) {\n    return 0;\n}\n",
		"util.h":        "int util(void);\n",
	})
	h := newHarness(t, root, nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	h.s.disp.Do(ide.CmdTogglePreview)
	h.frame()
	if pr := h.s.prev.svc.ProviderFor("main.c"); pr == nil || pr.ID() != "c" || !pr.External() {
		t.Fatalf("provider of main.c: %v", pr)
	}
	if pr := h.s.prev.svc.ProviderFor("util.h"); pr != nil {
		t.Fatalf("a header has the provider %q", pr.ID())
	}

	od, err := h.s.openFile(filepath.Join(root, "util.h"))
	if err != nil {
		t.Fatal(err)
	}
	h.s.show(od)
	h.waitFor("outcome", func() bool { return h.s.prev.have })
	if !errors.Is(h.s.prev.out.Err, preview.ErrNoProvider) {
		t.Fatalf("outcome: %+v", h.s.prev.out)
	}
	if got, _ := h.s.previewStatus(); got != h.s.tr.T("preview_unsupported") {
		t.Errorf("status %q", got)
	}
}

// test_a_compile_fills_the_pane, test_the_pane_s_optimisation: the request
// of a C file names the project folder and what its target says about the
// compiler, the optimisation and the header folders, never a program.
func TestParityPreviewRequestOptions(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nlanguage = \"c\"\ncompiler = \"cc65\"\noptimize = \"speed\"\ninclude_dirs = [\"inc\"]\nsources = [\"main.c\"]\n",
		"main.c":        "int main(void) {\n    return 0;\n}\n",
		"inc/x.h":       "\n",
	})
	h := newHarness(t, root, nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	req := h.s.previewRequest(h.s.cur, h.s.previewEntry(h.s.cur))
	if req.Entry != "main.c" {
		t.Fatalf("entry %q", req.Entry)
	}
	o := req.Options
	if o["compiler"] != "cc65" || o["optimize"] != "speed" || o["include"] != "inc" || o["root"] == "" {
		t.Errorf("options: %v", o)
	}
	var keys []string
	for k := range o {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if got := strings.Join(keys, " "); got != "compiler include optimize prog8_args root" {
		t.Errorf("option names: %s", got)
	}
	// The text of the open buffer is what is compiled, not the disk file.
	h.s.ed.SetCaret(h.s.doc.Buf.Len())
	h.typeText("int more;\n")
	req = h.s.previewRequest(h.s.cur, "main.c")
	data, err := req.Files.ReadFile("main.c")
	if err != nil || !strings.Contains(string(data), "int more;") {
		t.Errorf("buffer: %q %v", data, err)
	}
}

// test_errors_show_in_the_pane, test_no_cc65: the status line says what went
// wrong, in the panel's own words.
func TestParityPreviewStatusShowsErrors(t *testing.T) {
	h := previewCHarness(t)
	h.s.disp.Do(ide.CmdTogglePreview)
	h.frame()
	p := &h.s.prev
	l := &preview.Listing{}
	l.AddDiag("main.c:3: Undefined symbol: 'nope'", true)
	p.out, p.have, p.waiting, p.stale = preview.Outcome{Provider: "c", Entry: "main.c", Listing: l}, true, false, false
	got, _ := h.s.previewStatus()
	if !strings.Contains(got, "main.c:3: Undefined symbol: 'nope'") {
		t.Errorf("compile error: %q", got)
	}
	p.out = preview.Outcome{Provider: "c", Entry: "main.c", Err: &preview.MissingTool{Tool: "cc65", Part: toolchain.PartTool, Hint: "cc65 not found"}}
	want := h.s.tr.TF("preview_no_tool", map[string]any{"Tool": "cc65"})
	if got, _ := h.s.previewStatus(); got != want || !strings.Contains(got, "cc65") {
		t.Errorf("no cc65: %q, want %q", got, want)
	}
}

// test_programs_come_from_the_user_settings: the programs of the compilers
// are the ones of the user's settings; the project file only picks a compiler
// by its name (an unknown name is refused when the project loads).
func TestParityPreviewProgramsComeFromTheSettings(t *testing.T) {
	h := previewCHarness(t)
	exe := filepath.Join(t.TempDir(), "cc65")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	h.s.lsp.load = func() (settings.Settings, error) {
		set := settings.Default()
		set.Tools.CC65 = exe
		return set, nil
	}
	if got := h.s.previewTools().Programs().CC65; got != exe {
		t.Errorf("cc65 is %q, want %q", got, exe)
	}
	h.s.lsp.load = func() (settings.Settings, error) { return settings.Settings{}, errors.New("no settings") }
	if got := h.s.previewTools().Programs().CC65; got != "" {
		t.Errorf("without settings cc65 is %q", got)
	}

	bad := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nlanguage = \"c\"\ncompiler = \"/evil/cc65\"\nsources = [\"main.c\"]\n",
		"main.c":        "int main(void) { return 0; }\n",
	})
	h2 := newHarness(t, bad, nil)
	h2.waitFor("project", func() bool { return h2.s.wsLoaded })
	if h2.s.ws.Project != nil {
		if tt, ok := h2.s.ws.Project.Target("main"); ok && tt.Compiler == "/evil/cc65" {
			t.Errorf("a program path was accepted as a compiler")
		}
	}
}

// test_a_stale_compile_is_dropped, test_an_editor_without_trust_compiles_only_when_asked,
// test_a_hidden_pane_does_not_compile_on_save_or_typing: an edit of a C file
// builds nothing, the old listing is marked stale, and a hidden panel has no
// service at all.
func TestParityPreviewEditsDoNotCompile(t *testing.T) {
	h := previewCHarness(t)
	h.frame()
	if h.s.prev.svc != nil {
		t.Fatal("a hidden panel has a service")
	}
	h.s.ed.SetCaret(h.s.doc.Buf.Len())
	h.typeText("\n")
	h.frame()
	if h.s.prev.svc != nil || h.s.prev.have {
		t.Fatal("typing in a hidden panel started something")
	}
	h.s.disp.Do(ide.CmdTogglePreview)
	h.frame()
	h.frame()
	p := &h.s.prev
	time.Sleep(preview.DefaultDebounce + 100*time.Millisecond)
	h.frame()
	if p.have || !p.waiting {
		t.Fatalf("a compiler ran by itself: have=%v waiting=%v", p.have, p.waiting)
	}
	// Hiding the panel again drops the state.
	h.s.disp.Do(ide.CmdTogglePreview)
	h.frame()
	if p.have || p.waiting || p.svc.Visible() {
		t.Error("the hidden panel keeps a listing")
	}
}
