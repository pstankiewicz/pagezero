package tutorial

import (
	"fmt"
	"strings"
	"testing"
)

func TestMatchLineWaitsForTheLineToEnd(t *testing.T) {
	pat := SolutionPattern("30 poke 53280,2:poke 53281,6")
	cases := []struct {
		text string
		want bool
	}{
		{"30 poke 53280,2:poke 53281", false},
		{"30 poke 53280,2:poke 53281,6", false}, // not ended yet
		{"30 poke 53280,2:poke 53281,6\n", true},
		{"30 POKE 53280, 2 : POKE 53281, 6\r\n", true},
		{"30 poke 53280,2:poke 53281,\n", false},
	}
	for _, c := range cases {
		if got := MatchLine(pat, c.text); got != c.want {
			t.Errorf("MatchLine(%q) = %v", c.text, got)
		}
	}
}

// A step that asks for typed code is done only by all of its solution with
// the last line ended: no part of the solution may satisfy the goal.
func TestTypedGoalsNeedTheWholeSolution(t *testing.T) {
	checked := 0
	for _, id := range IDs() {
		for _, lang := range []string{"en", "pl"} {
			tu, err := Load(id, lang)
			if err != nil {
				t.Fatal(err)
			}
			for i, st := range tu.Steps {
				if st.Solution == "" {
					continue
				}
				where := fmt.Sprintf("%s/%s step %d", id, lang, i+1)
				if st.Goal.Kind != GoalText {
					t.Errorf("%s: a solution but the goal is %q", where, st.Goal.Kind)
					continue
				}
				run := &Run{T: tu}
				met := func(text string) bool {
					return run.met(st.Goal, Facts{Text: text, File: func(string) ([]byte, bool) { return []byte(text), true }})
				}
				sol := strings.TrimRight(st.Solution, "\n")
				if !met(sol + "\n") {
					t.Errorf("%s: the full solution and Enter do not meet the goal", where)
				}
				if met(sol) {
					t.Errorf("%s: the solution without Enter meets the goal", where)
				}
				for n := 0; n < len(sol); n++ {
					if p := sol[:n]; met(p) || met(p+"\n") {
						t.Fatalf("%s: the prefix %q meets the goal", where, p)
					}
				}
				checked++
			}
		}
	}
	if checked < 20 {
		t.Errorf("only %d typed steps checked", checked)
	}
}
