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
				a.Goal.Value != b.Goal.Value || a.Goal.Mask != b.Goal.Mask || a.Replace != b.Replace || a.Solution != b.Solution ||
				a.Goal.File != b.Goal.File || a.Goal.Min != b.Goal.Min || a.Goal.NonZero != b.Goal.NonZero {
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

// fakeProject is the window of a tutorial in memory: the files of the
// scratch project, and the facts the window would give about them.
type fakeProject struct {
	files map[string]string
	main  string
}

func (p *fakeProject) facts(f Facts) Facts {
	f.Text = p.files[p.main]
	f.File = func(path string) ([]byte, bool) {
		s, ok := p.files[path]
		return []byte(s), ok
	}
	return f
}

// solve plays a tutorial the way a user would: it types the solution of each
// text step and checks the goals with the facts the window would give.
func TestSolutionsReachTheEnd(t *testing.T) {
	for _, id := range IDs() {
		tu, err := Load(id, "en")
		if err != nil {
			t.Fatal(err)
		}
		p := &fakeProject{files: map[string]string{}, main: tu.MainPath()}
		for _, f := range tu.Files("x") {
			p.files[f.Path] = f.Data
		}
		head := p.files[p.main]
		body, dirty := "", false
		memVal := 1
		f := Facts{MemActive: true}
		f.Mem = func(a int) (int, bool) { return memVal, true }
		r := Start(tu, p.facts(f))
		for !r.Done() {
			st := r.Cur()
			switch st.Goal.Kind {
			case GoalText:
				if st.Solution == "" {
					t.Fatalf("%s: text step %q has no solution", id, st.Title)
				}
				if r.Met(p.facts(f)) {
					t.Errorf("%s: step %q is met before the user does anything", id, st.Title)
				}
				if st.Replace && dirty {
					checkCode(t, id, tu, p.files) // a chapter is finished
				}
				if st.Replace {
					body = st.Solution
				} else {
					body += st.Solution + "\n"
				}
				p.files[p.main] = head + body
				dirty = true
			case GoalMem:
				memVal = st.Goal.Value
			case GoalBuild:
				f.Builds++
			case GoalRun:
				f.Runs++
			case GoalDebug:
				f.Debugs++
			case GoalBreakpoint:
				f.BPHits++
			case GoalStep:
				f.Steps++
			case GoalExport:
				f.Exports++
			case GoalBreakpoints:
				f.Breakpoints = 1
			case GoalPanel:
				f.Panel = st.Goal.Match
			case GoalView:
				if r.Met(p.facts(f)) {
					t.Errorf("%s: step %q is met before the user does anything", id, st.Title)
				}
				f.Views = []string{st.Goal.Match}
			case GoalHelpCell:
				if r.Met(p.facts(f)) {
					t.Errorf("%s: step %q is met before the user does anything", id, st.Title)
				}
				f.HelpCell, f.HelpCellOK = st.Goal.Addr, true
			case GoalTestsPass:
				f.TestPasses++
			case GoalTestsFail:
				f.TestFails++
			case GoalProfile:
				f.Profiles++
			case GoalTimeline:
				f.Timelines++
			case GoalFile:
				if r.Met(p.facts(f)) {
					t.Errorf("%s: step %q is met before the user does anything", id, st.Title)
				}
				p.files[st.Goal.File] = strings.Repeat("\xff", max(st.Goal.Min, 1))
			case GoalMemChange:
				// The first look is the starting value; a change completes it.
				if r.Update(p.facts(f)) {
					t.Fatalf("%s: step %q is met by the first look", id, st.Title)
				}
				memVal++
			case GoalRead:
				r.Next(p.facts(f))
				continue
			}
			if !r.Update(p.facts(f)) {
				t.Fatalf("%s: step %d %q (%s) does not complete", id, r.Step+1, st.Title, st.Goal.Kind)
			}
		}
		if dirty {
			checkCode(t, id, tu, p.files)
		}
	}
}

// checkCode assembles or tokenizes the program a tutorial has built so far.
func checkCode(t *testing.T, id string, tu *Tutorial, files map[string]string) {
	t.Helper()
	text := files[tu.MainPath()]
	switch tu.Kind {
	case KindBasic:
		_, _, diags := basic.Tokenize([]byte(text), basic.Options{})
		for _, d := range diags {
			if d.Severity == basic.Error {
				t.Errorf("%s: %v\n%s", id, d, text)
			}
		}
	case KindAsm:
		r := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: tu.MainPath(), Files: zpasm.MapSource(files)})
		for _, d := range r.Diagnostics {
			if d.Severity == zpasm.SevError {
				t.Errorf("%s: %v\n%s", id, d, text)
			}
		}
	}
}

// The tutorial "first" ends in a program that shows the sprite pointer, the
// sprite data at $2000 (a multiple of 64) and the player's calls.
func TestFirstTutorialProgram(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tu, err := Load("first", lang)
		if err != nil {
			t.Fatal(err)
		}
		files := map[string]string{}
		for _, f := range tu.Files("x") {
			files[f.Path] = f.Data
		}
		if len(files["src/sprite.bin"]) != 64 || strings.Trim(files["src/sprite.bin"], "\x00") != "" {
			t.Fatalf("%s: the sprite file is not 64 zero bytes", lang)
		}
		files["src/sprite.bin"] = "\x80" + strings.Repeat("\x00", 62) + "\x01" // pixels in two corners
		var last Step
		for _, st := range tu.Steps {
			if st.Replace {
				last = st
			}
		}
		files["src/main.asm"] += last.Solution
		r := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "src/main.asm", Files: zpasm.MapSource(files)})
		if !r.OK() {
			t.Fatalf("%s: %v", lang, r.Diagnostics)
		}
		prg := r.PRG()
		at := func(addr int) int { return int(prg[addr-0x0801+2]) }
		if at(0x2000) != 0x80 || at(0x203F) != 0x01 {
			t.Errorf("%s: the sprite is not at $2000", lang)
		}
		labels := map[string]int{}
		for _, l := range r.Labels {
			labels[l.Name] = int(l.Value)
		}
		for _, n := range []string{"start", "irq", "music_init", "music_play", "sprite"} {
			if _, ok := labels[n]; !ok {
				t.Errorf("%s: no label %q", lang, n)
			}
		}
		if labels["sprite"] != 0x2000 || labels["sprite"]%64 != 0 {
			t.Errorf("%s: sprite at %#x", lang, labels["sprite"])
		}
		if labels["start"] != 0x080D {
			t.Errorf("%s: start at %#x, the SYS line says 2061", lang, labels["start"])
		}
	}
}

func TestFileAndStepGoals(t *testing.T) {
	data := map[string]string{"src/sprite.bin": strings.Repeat("\x00", 64)}
	f := Facts{File: func(p string) ([]byte, bool) { s, ok := data[p]; return []byte(s), ok }}
	tu := &Tutorial{ID: "x", Kind: KindAsm, Title: "x", Steps: []Step{
		{Goal: Goal{Kind: GoalFile, File: "src/sprite.bin", Min: 64, NonZero: true}},
		{Goal: Goal{Kind: GoalText, File: "src/main.asm", Match: "lda*sta"}},
		{Goal: Goal{Kind: GoalBreakpoints}},
		{Goal: Goal{Kind: GoalStep}},
		{Goal: Goal{Kind: GoalPanel, Match: "io"}},
		{Goal: Goal{Kind: GoalExport}},
	}}
	r := Start(tu, f)
	if r.Update(f) {
		t.Fatal("an empty sprite counted as drawn")
	}
	data["src/sprite.bin"] = strings.Repeat("\x00", 63) // too short, no pixels
	if r.Update(f) {
		t.Fatal("a short empty file counted")
	}
	data["src/sprite.bin"] = strings.Repeat("\x00", 10) + "\x18" + strings.Repeat("\x00", 53)
	if !r.Update(f) || r.Step != 1 {
		t.Fatalf("a drawn sprite: step %d", r.Step)
	}
	// A text goal with a file ignores the buffer being edited.
	f.Text = "lda #1\nsta $d020"
	if r.Update(f) {
		t.Fatal("the text of another file counted")
	}
	data["src/main.asm"] = "\tlda #1\n\tsta $d020\n"
	if !r.Update(f) || r.Step != 2 {
		t.Fatalf("file text: step %d", r.Step)
	}
	if r.Update(f) {
		t.Fatal("no breakpoint set")
	}
	f.Breakpoints = 2
	if !r.Update(f) || r.Step != 3 {
		t.Fatalf("breakpoints: step %d", r.Step)
	}
	if r.Update(f) {
		t.Fatal("no step taken")
	}
	f.Steps++
	if !r.Update(f) || r.Step != 4 {
		t.Fatalf("step: step %d", r.Step)
	}
	f.Panel = "memory"
	if r.Update(f) {
		t.Fatal("another panel counted")
	}
	f.Panel = "io"
	if !r.Update(f) || r.Step != 5 {
		t.Fatalf("panel: step %d", r.Step)
	}
	if r.Update(f) {
		t.Fatal("nothing exported")
	}
	f.Exports++
	if !r.Update(f) || !r.Done() {
		t.Fatal("export")
	}
	// Without a project there is no file to look at.
	r = Start(tu, Facts{})
	if r.Update(Facts{}) {
		t.Fatal("a file goal was met without a project")
	}
}

func TestMemChangeNeedsAFirstLookAndAChange(t *testing.T) {
	tu := &Tutorial{ID: "x", Kind: KindAsm, Title: "x", Steps: []Step{
		{Goal: Goal{Kind: GoalMemChange, Addr: 0xC000}}, {Goal: Goal{Kind: GoalMemChange, Addr: 0xC000}}}}
	v := 5
	f := Facts{MemActive: true, Mem: func(a int) (int, bool) { return v, true }}
	r := Start(tu, f)
	if !r.Wants() {
		t.Fatal("a memchange goal must ask for the machine's memory")
	}
	if r.Update(f) || r.Update(f) {
		t.Fatal("the first looks counted as a change")
	}
	v = 6
	if !r.Update(f) || r.Step != 1 {
		t.Fatalf("change: step %d", r.Step)
	}
	// The next step starts from a new first look, not from the old value.
	if r.Update(f) {
		t.Fatal("the next step used the old base")
	}
	v = 7
	if !r.Update(f) || !r.Done() {
		t.Fatal("second change")
	}
	f.MemActive = false
	r = Start(tu, f)
	if r.Update(f) {
		t.Fatal("answered without a machine")
	}
}

func TestListOrderAndExtraFiles(t *testing.T) {
	l := List("en")
	if len(l) < 3 || l[0].ID != "first" {
		t.Fatalf("the list: %+v", l)
	}
	for _, src := range []string{
		"id='x'\nkind='asm'\ntitle='t'\n[[file]]\npath='../x'\n[[step]]\n",
		"id='x'\nkind='asm'\ntitle='t'\n[[file]]\npath='/x'\n[[step]]\n",
		"id='x'\nkind='asm'\ntitle='t'\n[[file]]\npath='a/b'\nzeros=999999\n[[step]]\n",
		"id='x'\nkind='asm'\ntitle='t'\n[[step]]\n[step.goal]\nkind='file'\nfile='a\\\\b'\n",
		"id='x'\nkind='asm'\ntitle='t'\n[[step]]\n[step.goal]\nkind='file'\n",
		"id='x'\nkind='asm'\ntitle='t'\n[[step]]\n[step.goal]\nkind='text'\nmatch='a'\nfile='..'\n",
		"id='x'\nkind='asm'\ntitle='t'\n[[step]]\n[step.goal]\nkind='panel'\n",
		"id='x'\nkind='asm'\ntitle='t'\n[[step]]\n[step.goal]\nkind='memchange'\naddr=-1\n",
	} {
		if _, err := parse([]byte(src)); err == nil {
			t.Errorf("accepted %q", src)
		}
	}
	tu, err := Load("first", "en")
	if err != nil {
		t.Fatal(err)
	}
	fs := tu.Files("n")
	if len(fs) != 4 || fs[0].Path != "pagezero.toml" || fs[1].Path != "src/main.asm" {
		t.Errorf("files: %+v", fs)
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

// The text a tutorial puts into the project follows the language.
func TestScaffoldFollowsTheLanguage(t *testing.T) {
	for _, id := range IDs() {
		en, _ := Load(id, "en")
		pl, err := Load(id, "pl")
		if err != nil {
			t.Fatal(err)
		}
		a, b := en.Files("x")[1].Data, pl.Files("x")[1].Data
		if a == b {
			t.Errorf("%s: the scaffold is not translated", id)
		}
		if strings.Contains(strings.ToLower(b), "tutorial program") {
			t.Errorf("%s: English comment in the Polish scaffold: %q", id, b)
		}
	}
}
