package tutorial

import (
	"strings"
	"testing"

	"pagezero/internal/lang/basic"
	"pagezero/internal/zpasm"
)

func TestMatch(t *testing.T) {
	cases := []struct {
		pat, text string
		want      bool
	}{
		{`print*"hello`, "10 PRINT  \"Hello, world\"", true},
		{"inc$d020*jmp", "loop\tINC $D020\r\n  jmp loop", true},
		{"jmp*inc", "inc $d020\njmp loop", false},
		{"a*b*c", "xxaxxbxxc", true},
		{"a*b*c", "xxaxxcxxb", false},
		{"*", "", true},
		{"abc", "", false},
	}
	for _, c := range cases {
		if got := Match(c.pat, c.text); got != c.want {
			t.Errorf("Match(%q, %q) = %v", c.pat, c.text, got)
		}
	}
	if Match(strings.Repeat("a", MaxMatch+1), "a") {
		t.Error("a pattern over the cap matched")
	}
	// A big buffer is cut, not walked quadratically.
	big := strings.Repeat("x", 3*MaxBuffer) + "needle"
	if Match("needle", big) {
		t.Error("text past the cap was searched")
	}
}

func TestEveryTutorialLoadsInBothLanguages(t *testing.T) {
	ids := IDs()
	if len(ids) < 2 {
		t.Fatalf("tutorials: %v", ids)
	}
	for _, id := range ids {
		en, err := Load(id, "en")
		if err != nil {
			t.Fatal(err)
		}
		pl, err := Load(id, "pl_PL")
		if err != nil {
			t.Fatal(err)
		}
		if len(en.Steps) != len(pl.Steps) || en.Kind != pl.Kind {
			t.Fatalf("%s: %d and %d steps", id, len(en.Steps), len(pl.Steps))
		}
		for i := range en.Steps {
			a, b := en.Steps[i], pl.Steps[i]
			if a.Goal.Kind != b.Goal.Kind || a.Goal.Match != b.Goal.Match || a.Goal.Addr != b.Goal.Addr ||
				a.Goal.Value != b.Goal.Value || a.Goal.Mask != b.Goal.Mask || a.Replace != b.Replace || a.Solution != b.Solution {
				t.Errorf("%s step %d: the languages differ in what is checked", id, i+1)
			}
			for _, s := range []Step{a, b} {
				if s.Title == "" || s.Text == "" || s.Goal.Text == "" {
					t.Errorf("%s step %d: empty text", id, i+1)
				}
			}
			if a.Text == b.Text || a.Goal.Text == b.Goal.Text {
				t.Errorf("%s step %d: not translated", id, i+1)
			}
		}
	}
}

// solve plays a tutorial the way a user would: it types the solution of each
// text step and checks the goals with the facts the window would give.
func TestSolutionsReachTheEnd(t *testing.T) {
	for _, id := range IDs() {
		tu, err := Load(id, "en")
		if err != nil {
			t.Fatal(err)
		}
		sc := Scaffold(tu.Kind, "x")
		head := sc[1].Data
		body, dirty := "", false
		f := Facts{Text: head, MemActive: true}
		f.Mem = func(a int) (int, bool) { return 1, true }
		r := Start(tu, f)
		for !r.Done() {
			st := r.Cur()
			switch st.Goal.Kind {
			case GoalText:
				if st.Solution == "" {
					t.Fatalf("%s: text step %q has no solution", id, st.Title)
				}
				if r.Met(f) {
					t.Errorf("%s: step %q is met before the user does anything", id, st.Title)
				}
				if st.Replace && dirty {
					checkCode(t, id, tu.Kind, f.Text) // a chapter is finished
				}
				if st.Replace {
					body = st.Solution
				} else {
					body += st.Solution + "\n"
				}
				f.Text = head + body
				dirty = true
			case GoalBuild:
				f.Builds++
			case GoalRun:
				f.Runs++
			case GoalDebug:
				f.Debugs++
			case GoalBreakpoint:
				f.BPHits++
			case GoalRead:
				r.Next(f)
				continue
			}
			if !r.Update(f) {
				t.Fatalf("%s: step %d %q (%s) does not complete", id, r.Step+1, st.Title, st.Goal.Kind)
			}
		}
		if dirty {
			checkCode(t, id, tu.Kind, f.Text)
		}
	}
}

func checkCode(t *testing.T, id, kind, text string) {
	t.Helper()
	switch kind {
	case KindBasic:
		_, _, diags := basic.Tokenize([]byte(text), basic.Options{})
		for _, d := range diags {
			if d.Severity == basic.Error {
				t.Errorf("%s: %v\n%s", id, d, text)
			}
		}
	case KindAsm:
		r := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "a.asm", Files: zpasm.MapSource{"a.asm": text}})
		for _, d := range r.Diagnostics {
			if d.Severity == zpasm.SevError {
				t.Errorf("%s: %v\n%s", id, d, text)
			}
		}
	}
}

func TestCountersCountFromTheStepStart(t *testing.T) {
	tu := &Tutorial{ID: "x", Kind: KindBasic, Title: "x", Steps: []Step{
		{Goal: Goal{Kind: GoalBuild}}, {Goal: Goal{Kind: GoalBuild}}}}
	f := Facts{Builds: 5}
	r := Start(tu, f)
	if r.Update(f) {
		t.Fatal("an old build counted")
	}
	f.Builds++
	if !r.Update(f) || r.Step != 1 {
		t.Fatalf("step %d", r.Step)
	}
	if r.Update(f) { // the same build must not satisfy the next step
		t.Fatal("one build completed two steps")
	}
	r.Back(f)
	if r.Step != 0 {
		t.Error("Back")
	}
}

func TestMemGoalNeedsARunningMachine(t *testing.T) {
	tu := &Tutorial{ID: "x", Kind: KindAsm, Title: "x", Steps: []Step{{Goal: Goal{Kind: GoalMem, Addr: 0xD015, Value: 1}}}}
	f := Facts{Mem: func(a int) (int, bool) { return 1, true }}
	r := Start(tu, f)
	if !r.Wants() || r.Update(f) {
		t.Fatal("answered without a machine")
	}
	f.MemActive = true
	if !r.Update(f) || !r.Done() {
		t.Fatal("not completed")
	}
}

func TestParseRejectsBadFiles(t *testing.T) {
	for _, src := range []string{
		"",
		"id='x'\nkind='basic'\ntitle='t'\n",
		"id='x'\nkind='nope'\ntitle='t'\n[[step]]\n",
		"id='x'\nkind='basic'\ntitle='t'\n[[step]]\n[step.goal]\nkind='text'\n",
		"id='x'\nkind='basic'\ntitle='t'\n[[step]]\n[step.goal]\nkind='mem'\naddr=70000\n",
		"id='x'\nkind='basic'\ntitle='t'\n[[step]]\n[step.goal]\nkind='fly'\n",
	} {
		if _, err := parse([]byte(src)); err == nil {
			t.Errorf("accepted %q", src)
		}
	}
}
