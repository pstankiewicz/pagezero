package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// rawErrorUses is how many times each UI file calls Error() on an error. A
// raw error text is English; each use below was checked: it shows the text of
// an external tool, of the operating system or of a file the user wrote, or
// it is not shown at all. A new use must be checked the same way (translate
// it with a message key, as errText does) and then added here.
var rawErrorUses = map[string]int{
	"commands.go":     2,
	"diagmsg.go":      1,
	"debug_editor.go": 2, // checkText: the condition and log template checkers name the wrong character or field in English
	"diskcmd.go":      1, // the last resort of diskErr, after every known disk error has its own message
	"drive_debug.go":  2, // VICE's own answer when switching the target fails in an unknown way
	"errtext.go":      1, // osErrText: an error that is not about files keeps its own text
	"find.go":         1,
	"gfx_import.go":   1,
	"gametests.go":    7, // the text of the OS, of VICE or of a test file the user wrote
	"mega65_debug.go": 4, // keys of the translation table of the MEGA65 breakpoint refusals, never shown
	"gitpanel.go":     2, // the text of git itself, or of the system when git cannot start
	"memmap.go":       1,
	"music.go":        2,
	"preview.go":      3,
	"prgproject.go":   1, // the text of the OS or of the build tool
	"sid_panel.go":    2,
}

func TestNoNewRawErrorTextsInTheUI(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(b), ".Error()"); n != rawErrorUses[f] {
			t.Errorf("%s calls Error() %d times, the checked list has %d: show a translated message instead, or check the new use and update rawErrorUses", f, n, rawErrorUses[f])
		}
	}
}
