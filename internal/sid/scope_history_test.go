package sid

import (
	"testing"
	"time"
)

func TestPlayerScopeHistory(t *testing.T) {
	p, out, _ := newTestPlayer(t, threeVoiceTune())
	if h := p.ScopeHistory(); len(h.SIDs) != 0 {
		t.Error("history before anything ran")
	}
	if err := p.Play(1); err != nil {
		t.Fatal(err)
	}
	p.SetScope(ScopeAll)
	keep := DefaultSampleRate * ScopeHistoryMs / 1000
	deadline := time.Now().Add(5 * time.Second)
	var h ScopeFrame
	for time.Now().Before(deadline) {
		out.drain()
		if h = p.ScopeHistory(); len(h.SIDs) == 1 && len(h.SIDs[0][0]) >= keep {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if len(h.SIDs) != 1 || len(h.SIDs[0][0]) != keep || len(h.SIDs[0][2]) != keep {
		t.Fatalf("history has %d chips, want %d samples per voice", len(h.SIDs), keep)
	}
	// The history is longer than one frame and is a copy.
	if f := p.Scope(); len(f.SIDs) == 1 && len(h.SIDs[0][0]) <= len(f.SIDs[0][0]) {
		t.Errorf("history %d is not longer than a frame %d", len(h.SIDs[0][0]), len(f.SIDs[0][0]))
	}
	h.SIDs[0][0][0] = 12345
	if p.ScopeHistory().SIDs[0][0][0] == 12345 {
		t.Error("history shares memory with the caller")
	}
	// Turned off, nothing is kept.
	p.SetScope(0)
	waitFrames(t, p, out, int(p.frame.Load())+3)
	if h := p.ScopeHistory(); len(h.SIDs) != 0 {
		t.Error("history kept with the scope off")
	}
}
