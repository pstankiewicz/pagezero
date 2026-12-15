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
	"errtext.go":      1, // osErrText: an error that is not about files keeps its own text
	"find.go":         1,
	"gfx_import.go":   1,
	"gametests.go":    5, // the text of the OS, of VICE or of a test file the user wrote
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

// rawErrorArgUses is how many times each UI file passes a bare value as the
// "Err" argument of a message ("Err": err, "Err": st.Err, "Err": fmt.Sprint(err)).
// Printing an error that way shows the English text of the operating system or
// of a library ("open /x: permission denied") inside a translated sentence:
// pass s.osErrText(err), or an own message key, instead. A bare value that is
// already a string made by a tool or a checker (never an OS error) is allowed
// below, each entry checked. The track B group is fixed on its branch
// (its owner removes the entries when it merges).
var rawErrorArgUses = map[string]int{
	// track B (debugger and game tests), fixed on its branch
	"gametests.go":    1,                                                                    // fmt.Sprint(err)
	"dock_heatgfx.go": 1, "dock_history.go": 1, "dock_panels.go": 1, "dock_variables.go": 1, // msg: debugger texts
	"shell.go": 1, // text is already a translated message
	// strings that the tool or checker made, not OS errors
	"coverage.go": 1,
	"csupport.go": 1,
	"measure.go":  1,
	"profile.go":  2,
	"sid_hvsc.go": 1,
	"vicline.go":  1,
	"scripts.go":  1, // the message of a Lua script error
	"music.go":    2, // reason and rf.Reason: text of the exporter
}

// rawErrorArgs counts the "Err" arguments of src whose value is a bare name,
// a field or an fmt call: no translating call wraps them.
func rawErrorArgs(src string) int {
	n := 0
	const marker = `"Err": `
	for i := 0; ; {
		j := strings.Index(src[i:], marker)
		if j < 0 {
			return n
		}
		i += j + len(marker)
		depth, end := 0, i
		for end < len(src) {
			c := src[end]
			if c == '(' || c == '[' || c == '{' {
				depth++
			} else if c == ')' || c == ']' {
				depth--
			} else if c == '}' && depth == 0 || c == ',' && depth == 0 || c == '\n' {
				break
			} else if c == '}' {
				depth--
			}
			end++
		}
		expr := strings.TrimSpace(src[i:end])
		switch {
		case strings.HasPrefix(expr, "fmt."):
			n++
		case strings.ContainsAny(expr, `("`):
			// a call (s.osErrText, s.diskErr, firstLine) or a literal or a message key
		default:
			n++
		}
	}
}

func TestNoErrorPassedRawToAMessage(t *testing.T) {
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
		if n := rawErrorArgs(string(b)); n != rawErrorArgUses[f] {
			t.Errorf("%s passes a bare value as Err %d times, allowed %d: use s.osErrText(err) or a message key", f, n, rawErrorArgUses[f])
		}
	}
}

func TestRawErrorArgsScanner(t *testing.T) {
	cases := map[string]int{
		`m{"Err": err}`:                        1,
		`m{"Err": st.Err, "Name": n}`:          1,
		`m{"Name": n, "Err": fmt.Sprint(err)}`: 1,
		`m{"Err": s.osErrText(err)}`:           0,
		`m{"Err": s.tr.T("k")}`:                0,
		`m{"Err": firstLine(err)}`:             0,
		`m{"Err": "literal"}`:                  0,
	}
	for src, want := range cases {
		if got := rawErrorArgs(src); got != want {
			t.Errorf("%s: %d, want %d", src, got, want)
		}
	}
}
