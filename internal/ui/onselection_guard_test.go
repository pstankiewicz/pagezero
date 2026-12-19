package ui

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// selectionFillAllowed lists the functions that fill with the Selection
// colour and were reviewed: the text over the fill is Text (which passes AA
// on Selection in every theme), the painter lifts it (dockPainter.text), or
// the fill is a bar or a frame. A new function with a Selection fill fails the
// test until its text is lifted or it is reviewed and listed here.
var selectionFillAllowed = map[string]string{
	"binview.go:drawHexRow":              "reviewed in audit 36",
	"dock_groups.go:layoutPanelRow":      "reviewed in audit 36",
	"dock_panels.go:layoutDisasm":        "reviewed in audit 36",
	"dock_regs.go:layoutRegsTitle":       "reviewed in audit 36",
	"dock_rows.go:listRow":               "reviewed in audit 36",
	"encwin.go:layoutEncyclopedia":       "reviewed in audit 36",
	"exwin.go:layoutExamples":            "reviewed in audit 36",
	"exwin.go:layoutExamplesDD":          "reviewed in audit 36",
	"flow_panel.go:flowLane":             "reviewed in audit 36",
	"gitpanel_view.go:gitLayoutBranches": "reviewed in audit 36",
	"gitpanel_view.go:gitLayoutChanges":  "reviewed in audit 36",
	"gitpanel_view.go:gitLayoutHistory":  "reviewed in audit 36",
	"gitpanel_view.go:gitLayoutModules":  "reviewed in audit 36",
	"gitpanel_view.go:gitLayoutStash":    "reviewed in audit 36",
	"gitpanel_view.go:gitLayoutTags":     "reviewed in audit 36",
	"menu.go:layoutMenuBar":              "reviewed in audit 36",
	"music.go:chip":                      "reviewed in audit 36",
	"newproject.go:npExpList":            "reviewed in audit 36",
	"petscii.go:layoutPetPicker":         "reviewed in audit 36",
	"routineswin.go:layoutRoutines":      "reviewed in audit 36",
	"sid_panel.go:bar":                   "reviewed in audit 36",
	"sid_player.go:sidDrawScope":         "reviewed in audit 36",
	"tabswitch.go:layoutMRUSwitcher":     "reviewed in audit 36",
	"vars_panel.go:varsBody":             "reviewed in audit 36",
}

// B36-P2: a function that fills with the Selection colour must lift the text
// it draws over the fill with tok().OnSelection, or be listed above with the
// reason. The scan is linear: it splits each file into top-level functions
// and looks for the two words.
func TestSelectionFillsLiftTheirText(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var bad []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(b), "\n")
		name, fill, lifted := "", false, false
		flush := func() {
			if name != "" && fill && !lifted {
				key := f + ":" + name
				if _, ok := selectionFillAllowed[key]; !ok {
					bad = append(bad, key)
				}
			}
		}
		for _, ln := range lines {
			if strings.HasPrefix(ln, "func ") {
				flush()
				name, fill, lifted = funcName(ln), false, false
				continue
			}
			if strings.HasPrefix(strings.TrimSpace(ln), "//") {
				continue
			}
			if strings.Contains(ln, "OnSelection") {
				lifted = true
			}
			if strings.Contains(ln, ".Selection") && !strings.Contains(ln, "Editor.Selection") && !strings.Contains(ln, "ed.Selection()") &&
				(strings.Contains(ln, "ill") || strings.Contains(ln, "bg =") || strings.Contains(ln, "c = ") || strings.Contains(ln, "box(")) {
				fill = true
			}
		}
		flush()
	}
	sort.Strings(bad)
	for _, k := range bad {
		t.Errorf("%s fills with Selection and never calls OnSelection (lift the text, or list it in selectionFillAllowed with a reason)", k)
	}
}

// funcName is the name of the function declared on a "func" line.
func funcName(ln string) string {
	rest := strings.TrimPrefix(ln, "func ")
	if strings.HasPrefix(rest, "(") {
		if i := strings.Index(rest, ")"); i >= 0 {
			rest = strings.TrimSpace(rest[i+1:])
		}
	}
	if i := strings.IndexAny(rest, "([ "); i >= 0 {
		rest = rest[:i]
	}
	return rest
}
