package tutorial

import (
	"strconv"
	"strings"
	"testing"

	"pagezero/internal/lang/basic"
	"pagezero/internal/zpasm"
)

func TestAtLeastTenTutorialsInOrder(t *testing.T) {
	want := []string{"first", "basic", "asm", "memcells", "cycles", "screen", "tests", "ship", "detective", "profiler"}
	for _, lang := range []string{"en", "pl"} {
		l := List(lang)
		if len(l) < 10 {
			t.Fatalf("%s: %d tutorials", lang, len(l))
		}
		for i, id := range want {
			if l[i].ID != id {
				t.Errorf("%s: place %d is %q, want %q", lang, i+1, l[i].ID, id)
			}
		}
	}
	for _, id := range want[3:] {
		tu, err := Load(id, "en")
		if err != nil {
			t.Fatal(err)
		}
		if n := len(tu.Steps); n < 5 || n > 9 {
			t.Errorf("%s: %d steps, want 5 to 9", id, n)
		}
	}
}

// Every tutorial starts from files that assemble.
func TestTutorialStartFilesAssemble(t *testing.T) {
	for _, id := range IDs() {
		for _, lang := range []string{"en", "pl"} {
			tu, err := Load(id, lang)
			if err != nil {
				t.Fatal(err)
			}
			if tu.Kind != KindAsm {
				continue
			}
			files := map[string]string{}
			for _, f := range tu.Files("x") {
				files[f.Path] = f.Data
			}
			r := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: tu.MainPath(), Files: zpasm.MapSource(files)})
			for _, d := range r.Diagnostics {
				if d.Severity == zpasm.SevError {
					t.Errorf("%s/%s: %v", id, lang, d)
				}
			}
		}
	}
}

// The "detective" program has its bug, and the fix the text names assembles.
func TestDetectiveBugAndFix(t *testing.T) {
	tu, err := Load("detective", "en")
	if err != nil {
		t.Fatal(err)
	}
	src := tu.Files("x")[1].Data
	if !strings.Contains(src, "ldx #$08") || !strings.Contains(src, "bne copy") {
		t.Fatal("the buggy program changed")
	}
	fixed := strings.Replace(strings.Replace(src, "ldx #$08", "ldx #$07", 1), "bne copy", "bpl copy", 1)
	r := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "src/main.asm", Files: zpasm.MapSource{"src/main.asm": fixed}})
	if !r.OK() {
		t.Fatal(r.Diagnostics)
	}
}

// lastNumber is the line number of the last numbered line of a program.
func lastNumber(buf string) int {
	n := 0
	for _, l := range strings.Split(buf, "\n") {
		f, _, _ := strings.Cut(strings.TrimSpace(l), " ")
		if v, err := strconv.Atoi(f); err == nil {
			n = v
		}
	}
	return n
}

// Typing the BASIC steps works with the automatic line numbers on and off.
// On, Enter writes the next number (10 on from the line above) and the user
// types only the text after it, or erases it and types another number.
func TestBasicStepsWithAutoNumbersOnAndOff(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tu, err := Load("basic", lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, auto := range []bool{false, true} {
			buf, stub := tu.Files("x")[1].Data, ""
			for _, st := range tu.Steps {
				if st.Goal.Kind != GoalText {
					continue
				}
				if MatchLine(st.Goal.Match, buf) {
					t.Fatalf("%s auto=%v: step %q is met before typing", lang, auto, st.Title)
				}
				for _, line := range strings.Split(strings.TrimRight(st.Solution, "\n"), "\n") {
					typed := line
					if stub != "" {
						num, rest, _ := strings.Cut(line, " ")
						buf = strings.TrimSuffix(buf, stub) // the number is erased or kept
						if num == strings.TrimSpace(stub) {
							typed = stub + rest
						}
						stub = ""
					}
					buf += typed + "\n"
					if auto {
						stub = strconv.Itoa(lastNumber(buf)+10) + " "
						buf += stub
					}
				}
				if !MatchLine(st.Goal.Match, buf) {
					t.Errorf("%s auto=%v: step %q is not met by its solution:\n%s", lang, auto, st.Title, buf)
				}
			}
			buf = strings.TrimSuffix(buf, stub)
			_, _, diags := basic.Tokenize([]byte(buf), basic.Options{})
			for _, d := range diags {
				if d.Severity == basic.Error {
					t.Errorf("%s auto=%v: %v\n%s", lang, auto, d, buf)
				}
			}
		}
	}
}

func TestNewGoalKinds(t *testing.T) {
	tu := &Tutorial{ID: "x", Kind: KindAsm, Title: "x", Steps: []Step{
		{Goal: Goal{Kind: GoalView, Match: ViewMemMap}},
		{Goal: Goal{Kind: GoalHelpCell, Addr: 0xD020}},
		{Goal: Goal{Kind: GoalTestsFail}},
		{Goal: Goal{Kind: GoalTestsPass}},
		{Goal: Goal{Kind: GoalProfile}},
		{Goal: Goal{Kind: GoalTimeline}},
	}}
	f := Facts{Views: []string{ViewPreview}, Profiles: 3}
	r := Start(tu, f)
	if r.Update(f) {
		t.Fatal("another view counted")
	}
	f.Views = []string{ViewPreview, ViewMemMap}
	if !r.Update(f) || r.Step != 1 {
		t.Fatalf("view: step %d", r.Step)
	}
	f.HelpCell, f.HelpCellOK = 0xD021, true
	if r.Update(f) {
		t.Fatal("another cell counted")
	}
	f.HelpCell, f.HelpCellOK = 0xD020, false
	if r.Update(f) {
		t.Fatal("a hidden panel counted")
	}
	f.HelpCellOK = true
	if !r.Update(f) || r.Step != 2 {
		t.Fatalf("helpcell: step %d", r.Step)
	}
	f.TestPasses++
	if r.Update(f) {
		t.Fatal("a pass counted as a failure")
	}
	f.TestFails++
	if !r.Update(f) || r.Step != 3 {
		t.Fatalf("testsfail: step %d", r.Step)
	}
	if r.Update(f) {
		t.Fatal("an old pass counted")
	}
	f.TestPasses++
	if !r.Update(f) || r.Step != 4 {
		t.Fatalf("testspass: step %d", r.Step)
	}
	if r.Update(f) {
		t.Fatal("an old profile counted")
	}
	f.Profiles++
	if !r.Update(f) || r.Step != 5 {
		t.Fatalf("profile: step %d", r.Step)
	}
	if r.Update(f) {
		t.Fatal("a profile counted as a timeline")
	}
	f.Timelines++
	if !r.Update(f) || !r.Done() {
		t.Fatal("timeline")
	}
	for _, src := range []string{
		"id='x'\nkind='asm'\ntitle='t'\n[[step]]\n[step.goal]\nkind='view'\nmatch='nope'\n",
		"id='x'\nkind='asm'\ntitle='t'\n[[step]]\n[step.goal]\nkind='helpcell'\naddr=70000\n",
	} {
		if _, err := parse([]byte(src)); err == nil {
			t.Errorf("accepted %q", src)
		}
	}
}
