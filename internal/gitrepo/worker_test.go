package gitrepo

import (
	"context"
	"testing"
	"time"
)

// A keyed job submitted while a job with the same key runs must not take
// the running job's place in the queue: it waits and runs after it (R64B-B3).
func TestWorkerKeyedJobWhileSameKeyRuns(t *testing.T) {
	woke := make(chan struct{}, 16)
	w := NewWorker(func() { woke <- struct{}{} })
	defer w.Close()
	gate := make(chan struct{})
	started := make(chan struct{})
	w.Submit(&Job{Name: "a", Key: "k", Run: func(context.Context) (any, error) {
		close(started)
		<-gate
		return "a", nil
	}})
	<-started
	w.Submit(&Job{Name: "b", Key: "k", Run: func(context.Context) (any, error) { return "b", nil }})
	w.Submit(&Job{Name: "c", Key: "k", Run: func(context.Context) (any, error) { return "c", nil }}) // replaces b
	if j, waiting := w.Busy(); j == nil || j.Name != "a" || waiting != 1 {
		t.Fatalf("busy: %v %d", j, waiting)
	}
	close(gate)
	var got []string
	deadline := time.After(2 * time.Second)
	for len(got) < 2 {
		select {
		case <-woke:
		case <-deadline:
			t.Fatalf("the second keyed job never ran; got %v", got)
		}
		for _, f := range w.Poll() {
			got = append(got, f.Job.Name)
		}
	}
	if len(got) != 2 || got[0] != "a" || got[1] != "c" {
		t.Fatalf("order %v, want a,c", got)
	}
}
