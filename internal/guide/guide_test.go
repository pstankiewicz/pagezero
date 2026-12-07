package guide

import "testing"

func cur(t *testing.T, e *Engine, want string) {
	t.Helper()
	got, ok := e.Current()
	if want == "" && ok || want != "" && (!ok || got != want) {
		t.Fatalf("Current = %q %v, want %q", got, ok, want)
	}
}

func TestNextStepsInOrder(t *testing.T) {
	e := New()
	cur(t, e, NextProject)
	e.SetProject(true)
	cur(t, e, NextCode)
	e.HasCode(true)
	cur(t, e, NextBuild)
	e.Stage(StageBuilt)
	cur(t, e, NextRun)
	e.Stage(StageRan)
	cur(t, e, NextDebug)
	e.Stage(StageDebug)
	cur(t, e, "")
	e.Stage(StageProject) // never goes back
	cur(t, e, "")
	e.SetProject(false)
	cur(t, e, NextProject)
}

func TestEventHintsComeFirstAndHide(t *testing.T) {
	e := New()
	e.SetProject(true)
	e.Raise(BuildError)
	cur(t, e, BuildError)
	e.Skip(BuildError)
	cur(t, e, NextCode)
	e.Raise(BuildError) // a new event shows it again
	cur(t, e, BuildError)
	e.Never(BuildError)
	cur(t, e, NextCode)
	e.Raise(BuildError)
	cur(t, e, NextCode)
	e.Raise(IRQNoAck)
	e.Clear(IRQNoAck)
	cur(t, e, NextCode)
}

func TestOffShowsNothingAndDoneIsKept(t *testing.T) {
	e := New()
	e.Enabled = false
	cur(t, e, "")
	e.Enabled = true
	e.Never(NextProject)
	f := New()
	f.Restore(e.Done())
	cur(t, f, "")
	f.Reset()
	cur(t, f, NextProject)
	f.Restore([]string{"", "x"})
	if len(f.Done()) != 1 {
		t.Errorf("Done = %v", f.Done())
	}
}
