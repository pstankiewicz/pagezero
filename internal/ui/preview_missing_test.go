package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/preview"
	"pagezero/internal/toolchain"
)

func TestMissingToolTexts(t *testing.T) {
	cases := []struct {
		name           string
		mt             preview.MissingTool
		wantEN, wantPL string
	}{
		{"program", preview.MissingTool{Tool: "cc65", Part: toolchain.PartTool, Hint: "cc65 not found"},
			"cc65 is not set up: locate it in the Tools window (Tools > Tools and Emulators) or put it in PATH",
			"Brak cc65: wskaż go w oknie Narzędzia"},
		{"binutils", preview.MissingTool{Tool: "cc65", Part: toolchain.PartBinutils, Hint: "ca65 and ld65 not found"},
			"ca65 and ld65 are not set up: locate them in the Tools window (Tools > Tools and Emulators) or put them in PATH",
			"Brak ca65 i ld65: wskaż je w oknie Narzędzia"},
		{"home", preview.MissingTool{Tool: "cc65", Part: toolchain.PartHome, Hint: "cc65 data directory not found"},
			"The cc65 data folder was not found: set it in the Tools window (Tools > Tools and Emulators) or set CC65_HOME",
			"Nie znaleziono folderu danych cc65: ustaw go w oknie Narzędzia"},
		{"jar", preview.MissingTool{Tool: "kickass", Part: toolchain.PartJar, Hint: "KickAssembler needs its jar"},
			"KickAssembler needs its jar: locate it in the Tools window (Tools > Tools and Emulators)",
			"KickAssembler potrzebuje swojego pliku jar: wskaż go w oknie Narzędzia"},
		{"java", preview.MissingTool{Tool: "kickass", Part: toolchain.PartJava, Hint: "java not found"},
			"java is not set up: locate it in the Tools window (Tools > Tools and Emulators) or put it in PATH",
			"Brak java: wskaż go w oknie Narzędzia"},
		{"prog8 java", preview.MissingTool{Tool: "prog8c", Key: "prog8_no_java", Hint: "english"},
			"Prog8 needs Java, and no working Java runtime was found. Set up Java in the Tools window (Tools > Tools and Emulators), set JAVA_HOME, or put java in PATH. Other languages do not need Java.",
			"Prog8 wymaga Javy"},
		{"prog8 bad java", preview.MissingTool{Tool: "prog8c", Key: "prog8_bad_java", Arg: "/j", Hint: "english"},
			"The Java path /j is not a working Java runtime. Set it in the Tools window (Tools > Tools and Emulators).", "Ścieżka Javy /j"},
		{"prog8 prog8c", preview.MissingTool{Tool: "prog8c", Key: "prog8_no_prog8c", Hint: "english"},
			"prog8c was not found. Set it up in the Tools window (Tools > Tools and Emulators) (the prog8c jar or a prog8c launcher) or put prog8c in PATH.", "Nie znaleziono prog8c."},
		{"prog8 64tass", preview.MissingTool{Tool: "prog8c", Key: "prog8_no_64tass", Hint: "english"},
			"Prog8 needs 64tass. Set it up in the Tools window (Tools > Tools and Emulators) or put 64tass in PATH.", "Prog8 wymaga 64tass."},
		{"prog8 jar", preview.MissingTool{Tool: "prog8c", Key: "prog8_bad_jar", Arg: "/p.jar", Hint: "english"},
			"The prog8c jar /p.jar was not found. Set prog8c in the Tools window (Tools > Tools and Emulators), or use a path inside the project for the target's prog8c.", "Nie znaleziono pliku jar prog8c: /p.jar."},
		{"mospeed jar", preview.MissingTool{Tool: "mospeed", Key: "mospeed_no_jar", Hint: "english"},
			"MOSpeed is not set up. Locate MOSpeed's jar (basicv2.jar) in the Tools window (Tools > Tools and Emulators).",
			"MOSpeed nie jest skonfigurowany."},
		{"mospeed bad jar", preview.MissingTool{Tool: "mospeed", Key: "mospeed_bad_jar", Arg: "/m.jar", Hint: "english"},
			"The MOSpeed jar /m.jar is not an existing file. Locate MOSpeed's jar (basicv2.jar) in the Tools window (Tools > Tools and Emulators).",
			"Plik jar MOSpeeda /m.jar"},
		{"mospeed java", preview.MissingTool{Tool: "mospeed", Key: "mospeed_no_java", Hint: "english"},
			"MOSpeed needs Java, and no working Java runtime was found. Set up Java in the Tools window (Tools > Tools and Emulators), set JAVA_HOME, or put java in PATH. Other languages do not need Java.",
			"MOSpeed wymaga Javy"},
		{"mospeed bad java", preview.MissingTool{Tool: "mospeed", Key: "mospeed_bad_java", Arg: "/j", Hint: "english"},
			"The Java path /j is not a working Java runtime. Set it in the Tools window (Tools > Tools and Emulators).", "Ścieżka Javy /j"},
		{"no hint", preview.MissingTool{Tool: "prog8c"},
			"prog8c is not set up: locate it in the Tools window (Tools > Tools and Emulators) or put it in PATH",
			"Brak prog8c: wskaż go w oknie Narzędzia"},
		// The last resort: nothing the toolchain describes, so the hint shows.
		{"hint", preview.MissingTool{Tool: "x", Hint: "reason\nsecond line"},
			"x cannot run: reason", "x nie może działać: reason"},
		{"unknown key", preview.MissingTool{Tool: "x", Key: "nope", Hint: "reason"},
			"x cannot run: reason", "x nie może działać: reason"},
	}
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		for _, c := range cases {
			mt := c.mt
			got := s.missingToolText(&mt)
			if lang == "en" && got != c.wantEN {
				t.Errorf("en/%s: %q, want %q", c.name, got, c.wantEN)
			}
			if lang == "pl" {
				if !strings.Contains(got, c.wantPL) && got != c.wantPL {
					t.Errorf("pl/%s: %q, want %q", c.name, got, c.wantPL)
				}
				if mt.Key != "" && mt.Key != "nope" && strings.Contains(got, "english") {
					t.Errorf("pl/%s leaks the English hint: %q", c.name, got)
				}
			}
		}
	}
}

// The status line of the panel shows the text of the missing piece, not the
// "locate it" one, when cc65 is found but its folder is not.
func TestPreviewStatusMissingPieces(t *testing.T) {
	h := previewCHarness(t)
	h.s.disp.Do(ide.CmdTogglePreview)
	h.frame()
	p := &h.s.prev
	p.waiting, p.stale, p.have = false, false, true
	p.out = preview.Outcome{Provider: "c", Entry: "main.c", Err: &preview.MissingTool{
		Tool: "cc65", Part: toolchain.PartHome, Hint: "cc65 data directory not found"}}
	want := "The cc65 data folder was not found: set it in the Tools window (Tools > Tools and Emulators) or set CC65_HOME"
	if got, _ := h.s.previewStatus(); got != want {
		t.Errorf("status %q, want %q", got, want)
	}
	p.out.Err = &preview.MissingTool{Tool: "prog8c", Key: "prog8_no_64tass", Hint: "english"}
	if got, _ := h.s.previewStatus(); !strings.HasPrefix(got, "Prog8 needs 64tass.") {
		t.Errorf("prog8 status %q", got)
	}
}

// Build and check on save word the same cases, through the error they get.
func TestCompilerErrText(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		for _, part := range []toolchain.Part{toolchain.PartTool, toolchain.PartBinutils, toolchain.PartHome, toolchain.PartJar, toolchain.PartJava} {
			cp := &toolchain.CompilerProblem{Kind: toolchain.CC65, Part: part, Msg: "english text"}
			err := fmt.Errorf("wrap: %w", cp)
			want := s.missingToolText(&preview.MissingTool{Tool: "cc65", Part: part, Hint: "english text"})
			if got := s.compilerErrText(err); got != want || strings.Contains(got, "english text") {
				t.Errorf("%s/%s: %q, want %q", lang, part, got, want)
			}
			if got := s.compilerErrLine(err); got != want {
				t.Errorf("%s/%s line: %q", lang, part, got)
			}
		}
		other := errors.New("boom\nmore")
		if got := s.compilerErrText(other); got != "boom\nmore" {
			t.Errorf("other: %q", got)
		}
		if got := s.compilerErrLine(other); got != "boom" {
			t.Errorf("other line: %q", got)
		}
	}
}

// Every assembler and compiler the toolchain refuses for a missing program
// comes out in the UI's language, with no English text of the toolchain.
func TestToolchainProblemsAreLocalized(t *testing.T) {
	want := map[toolchain.Kind]map[string]string{
		toolchain.ACME:    {"en": "acme is not set up: locate it", "pl": "Brak acme: wskaż"},
		toolchain.Tass64:  {"en": "64tass is not set up: locate it", "pl": "Brak 64tass: wskaż"},
		toolchain.DASM:    {"en": "dasm is not set up: locate it", "pl": "Brak dasm: wskaż"},
		toolchain.KickAss: {"en": "KickAssembler needs its jar", "pl": "KickAssembler potrzebuje swojego pliku jar"},
		toolchain.CA65:    {"en": "ca65 and ld65 are not set up", "pl": "Brak ca65 i ld65"},
		toolchain.CC65:    {"en": "cc65 is not set up", "pl": "Brak cc65"},
		toolchain.Oscar64: {"en": "oscar64 is not set up", "pl": "Brak oscar64"},
		toolchain.LLVMMOS: {"en": "llvm-mos is not set up", "pl": "Brak llvm-mos"},
	}
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		for k, w := range want {
			var err error
			if _, isC := map[toolchain.Kind]bool{toolchain.CC65: true, toolchain.Oscar64: true, toolchain.LLVMMOS: true}[k]; isC {
				err = toolchain.CheckCompiler(k, toolchain.Programs{})
			} else {
				_, err = mustAdapter(t, k).Plan(toolchain.Request{}, toolchain.Programs{})
			}
			var cp *toolchain.CompilerProblem
			if !errors.As(err, &cp) {
				t.Fatalf("%s: %v is not a CompilerProblem", k, err)
			}
			got := s.compilerErrText(fmt.Errorf("build: %w", err))
			if !strings.HasPrefix(got, w[lang]) || strings.Contains(got, " not found") {
				t.Errorf("%s/%s: %q, want prefix %q", lang, k, got, w[lang])
			}
		}
		// KickAssembler with its jar but no java names java.
		_, err = mustAdapter(t, toolchain.KickAss).Plan(toolchain.Request{}, toolchain.Programs{KickAssJar: "/k.jar"})
		if got := s.compilerErrText(err); !strings.Contains(got, "java") || strings.Contains(got, "not found") {
			t.Errorf("%s/java: %q", lang, got)
		}
		// ca65 with its tools but no data folder.
		_, err = mustAdapter(t, toolchain.CA65).Plan(toolchain.Request{}, toolchain.Programs{Ca65: "/a", Ld65: "/l"})
		if got := s.compilerErrText(err); !strings.Contains(got, "cc65") || strings.Contains(got, "directory") {
			t.Errorf("%s/home: %q", lang, got)
		}
	}
}

func mustAdapter(t *testing.T, k toolchain.Kind) toolchain.Adapter {
	t.Helper()
	a, ok := toolchain.ByKind(k)
	if !ok {
		t.Fatalf("no adapter %s", k)
	}
	return a
}

// The three things the C panel can say at once stay apart: an untrusted
// folder says "press Refresh" (and nothing else), a pressed Refresh with a
// missing piece says which piece, and the optimisation level of the tab is on
// the header button and in the request throughout.
func TestPreviewStatusMissingToolUntrustedAndOptimisation(t *testing.T) {
	h := previewCCompilerHarness(t)
	h.s.disp.Do(ide.CmdTogglePreview)
	h.frame()
	h.frame()
	od := h.s.cur
	od.prevOpt = "size"
	p := &h.s.prev
	press := h.s.tr.T("preview_press_refresh")
	optBtn := h.s.tr.TF("preview_btn_opt", map[string]any{"Opt": h.s.previewOptLabel("size")})
	if !strings.Contains(optBtn, "size") {
		t.Fatalf("button text %q", optBtn)
	}
	// The button is drawn with the width of its text, so a wrong level in the
	// label would change it.
	btn := func() int {
		h.frame()
		for _, b := range p.btns {
			if b.id == btnOpt {
				return (b.x1 - b.x0) / p.cw
			}
		}
		return -1
	}
	wantW := len([]rune(optBtn)) + 2 // the brackets

	// Untrusted: the compiler has not run, and an outcome from before does
	// not show in the status.
	p.waiting, p.stale, p.have = true, false, true
	p.out = preview.Outcome{Provider: "c", Entry: "main.c", Err: &preview.MissingTool{
		Tool: "cc65", Part: toolchain.PartHome, Hint: "cc65 data directory not found"}}
	if got, _ := h.s.previewStatus(); got != press {
		t.Errorf("untrusted status %q, want %q", got, press)
	}
	if got := btn(); got != wantW {
		t.Errorf("untrusted button width %d, want %d", got, wantW)
	}
	// Refresh pressed in the untrusted folder, tool still missing.
	p.waiting = false
	want := "The cc65 data folder was not found: set it in the Tools window (Tools > Tools and Emulators) or set CC65_HOME"
	if got, _ := h.s.previewStatus(); got != want {
		t.Errorf("missing tool status %q, want %q", got, want)
	}
	if got := btn(); got != wantW {
		t.Errorf("button width after refresh %d, want %d", got, wantW)
	}
	if got := h.s.previewRequest(od, "main.c").Options["optimize"]; got != "size" {
		t.Errorf("request level %q, want size", got)
	}
	// A listing of a working compile shows the tool and the level it used.
	l := previewCListing()
	l.Tool, l.Optimize = "cc65", "size"
	p.out = preview.Outcome{Provider: "c", Entry: "main.c", Listing: l}
	if got, _ := h.s.previewStatus(); !strings.Contains(got, "cc65") || !strings.Contains(got, "size") {
		t.Errorf("listing status %q lacks the tool and level", got)
	}
}
