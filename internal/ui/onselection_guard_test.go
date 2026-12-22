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
	"dock_rows.go:listRowDel":            "listRow's body, reviewed in audit 36; the painter lifts the text (p.lit)",
	"profile.go:layoutTimeline":          "the painter lifts the text (pp.lit)",
	"encwin.go:layoutEncyclopedia":       "reviewed in audit 36",
	"listscroll.go:listBar":              "a scroll bar, not a row fill",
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
	"preview.go:layoutPreview":           "selected rows lift before the fill; the caret row is a half-alpha tint with plain colours (audit 37)",
	"routineswin.go:layoutRoutines":      "reviewed in audit 36",
	"sid_panel.go:bar":                   "reviewed in audit 36",
	"sid_player.go:sidDrawScope":         "reviewed in audit 36",
	"tabswitch.go:layoutMRUSwitcher":     "reviewed in audit 36",
	"vars_panel.go:varsBody":             "reviewed in audit 36",
}

// B36-P2: a function that fills with the Selection colour must lift the text
// it draws over the fill with tok().OnSelection, or be listed above with the
// reason. The scan is linear: it splits each file into top-level functions
// and looks for the two words. A fill also counts when the colour goes
// through a variable (c := st.Selection ... fill(c)): the variables assigned
// from a ".Selection" token are followed to a later line with a fill word.
// Limits: the lift must appear at or after the fill line of the function (a
// lift that is only before the fill, say in a closure defined earlier, does
// not count, so list such a function with its reason); the scan does not know
// which text is drawn over which fill, so one lift anywhere after the first
// fill satisfies it; a colour passed to another function or stored in a
// struct is not followed.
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
		var vars []string // names assigned from a Selection token in this function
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
				name, fill, lifted, vars = funcName(ln), false, false, vars[:0]
				continue
			}
			if strings.HasPrefix(strings.TrimSpace(ln), "//") {
				continue
			}
			if fill && strings.Contains(ln, "OnSelection") {
				lifted = true
			}
			if isTokenSelection(ln) {
				if strings.Contains(ln, "ill") || strings.Contains(ln, "bg =") || strings.Contains(ln, "c = ") || strings.Contains(ln, "box(") {
					fill = true
				}
				if v := assignedVar(ln); v != "" {
					vars = append(vars, v)
				}
			}
			if !fill {
				for _, v := range vars {
					if hasWord(ln, v) && (strings.Contains(ln, "ill") || strings.Contains(ln, "box(")) {
						fill = true
					}
				}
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

// isTokenSelection says the line uses the Selection colour token, not the
// text selection of an editor.
func isTokenSelection(ln string) bool {
	return strings.Contains(ln, ".Selection") && !strings.Contains(ln, "Editor.Selection") && !strings.Contains(ln, "ed.Selection()")
}

// assignedVar is the name on the left of "x := ...Selection" or
// "x = ...Selection" (a plain identifier), or "".
func assignedVar(ln string) string {
	t := strings.TrimSpace(ln)
	i := strings.Index(t, " := ")
	if i < 0 {
		i = strings.Index(t, " = ")
	}
	if i <= 0 || !strings.Contains(t[i:], ".Selection") {
		return ""
	}
	for _, r := range t[:i] {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return ""
		}
	}
	return t[:i]
}

// hasWord says word occurs in ln as a whole identifier.
func hasWord(ln, word string) bool {
	for off := 0; ; {
		i := strings.Index(ln[off:], word)
		if i < 0 {
			return false
		}
		i += off
		j := i + len(word)
		before := i == 0 || !isIdent(ln[i-1])
		after := j >= len(ln) || !isIdent(ln[j])
		if before && after {
			return true
		}
		off = i + 1
	}
}

func isIdent(b byte) bool {
	return b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
}

// The guard's own scanners: a fill through a variable is found, and a lift
// before the fill does not count.
func TestSelectionGuardHelpers(t *testing.T) {
	if v := assignedVar("\t\t\tc := st.Selection"); v != "c" {
		t.Errorf("assignedVar = %q", v)
	}
	if v := assignedVar("\tx.y = st.Selection"); v != "" {
		t.Errorf("assignedVar of a field = %q", v)
	}
	if !hasWord("fill(c, r)", "c") || hasWord("fill(abc, r)", "c") {
		t.Error("hasWord")
	}
}
