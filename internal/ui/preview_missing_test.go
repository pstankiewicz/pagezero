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
			"cc65 is not set up: give its path in the settings or put it in PATH",
			"Brak cc65: podaj ścieżkę w ustawieniach lub dodaj do PATH"},
		{"binutils", preview.MissingTool{Tool: "cc65", Part: toolchain.PartBinutils, Hint: "ca65 and ld65 not found"},
			"ca65 and ld65 are not set up: give their paths in the settings or put them in PATH",
			"Brak ca65 i ld65: podaj ich ścieżki w ustawieniach lub dodaj do PATH"},
		{"home", preview.MissingTool{Tool: "cc65", Part: toolchain.PartHome, Hint: "cc65 data directory not found"},
			"The cc65 data folder was not found: set tools.cc65_home in the settings or CC65_HOME",
			"Nie znaleziono folderu danych cc65: ustaw tools.cc65_home w ustawieniach lub CC65_HOME"},
		{"jar", preview.MissingTool{Tool: "kickass", Part: toolchain.PartJar, Hint: "KickAssembler needs its jar"},
			"KickAssembler needs its jar: set tools.kickass_jar in the settings",
			"KickAssembler potrzebuje swojego pliku jar: ustaw tools.kickass_jar w ustawieniach"},
		{"java", preview.MissingTool{Tool: "kickass", Part: toolchain.PartJava, Hint: "java not found"},
			"java is not set up: give its path in the settings or put it in PATH",
			"Brak java: podaj ścieżkę w ustawieniach lub dodaj do PATH"},
		{"prog8 java", preview.MissingTool{Tool: "prog8c", Key: "prog8_no_java", Hint: "english"},
			"Prog8 needs Java, and no working Java runtime was found. Set tools.java in the settings, set JAVA_HOME, or put java in PATH. Other languages do not need Java.",
			"Prog8 wymaga Javy"},
		{"prog8 bad java", preview.MissingTool{Tool: "prog8c", Key: "prog8_bad_java", Arg: "/j", Hint: "english"},
			"tools.java is set to /j, which is not a working Java runtime.", "tools.java wskazuje /j"},
		{"prog8 prog8c", preview.MissingTool{Tool: "prog8c", Key: "prog8_no_prog8c", Hint: "english"},
			"prog8c was not found. Set tools.prog8c in the settings (the prog8c jar or a prog8c launcher) or put prog8c in PATH.", "Nie znaleziono prog8c."},
		{"prog8 64tass", preview.MissingTool{Tool: "prog8c", Key: "prog8_no_64tass", Hint: "english"},
			"Prog8 needs 64tass. Set tools.64tass in the settings or put 64tass in PATH.", "Prog8 wymaga 64tass."},
		{"prog8 jar", preview.MissingTool{Tool: "prog8c", Key: "prog8_bad_jar", Arg: "/p.jar", Hint: "english"},
			"The prog8c jar /p.jar was not found. Use an absolute path in tools.prog8c, or a path inside the project for the target's prog8c.", "Nie znaleziono pliku jar prog8c: /p.jar."},
		{"no hint", preview.MissingTool{Tool: "prog8c"},
			"prog8c is not set up: give its path in the settings or put it in PATH",
			"Brak prog8c: podaj ścieżkę w ustawieniach lub dodaj do PATH"},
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
// "give its path" one, when cc65 is found but its folder is not.
func TestPreviewStatusMissingPieces(t *testing.T) {
	h := previewCHarness(t)
	h.s.disp.Do(ide.CmdTogglePreview)
	h.frame()
	p := &h.s.prev
	p.waiting, p.stale, p.have = false, false, true
	p.out = preview.Outcome{Provider: "c", Entry: "main.c", Err: &preview.MissingTool{
		Tool: "cc65", Part: toolchain.PartHome, Hint: "cc65 data directory not found"}}
	want := "The cc65 data folder was not found: set tools.cc65_home in the settings or CC65_HOME"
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
		toolchain.ACME:    {"en": "acme is not set up: give its path", "pl": "Brak acme: podaj"},
		toolchain.Tass64:  {"en": "64tass is not set up: give its path", "pl": "Brak 64tass: podaj"},
		toolchain.DASM:    {"en": "dasm is not set up: give its path", "pl": "Brak dasm: podaj"},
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
