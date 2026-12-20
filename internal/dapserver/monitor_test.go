package dapserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"

	"pagezero/internal/ide"
)

// A second initialize while the monitor goroutine builds breakpoint events
// must not race on the line base (run with -race).
func TestLineBaseRaceWithMonitor(t *testing.T) {
	s := NewServer(Config{}, io.Discard)
	ses := &session{root: t.TempDir(), notes: map[int]string{}}
	b := ide.Breakpoint{ID: 1, File: "src/main.asm", Line: 5}
	ctx := context.Background()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { // the request goroutine
		defer wg.Done()
		for i := range 200 {
			args := `{"linesStartAt1":true}`
			if i%2 == 0 {
				args = `{"linesStartAt1":false}`
			}
			if _, err := s.initialize(ctx, json.RawMessage(args)); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	go func() { // the monitor goroutine
		defer wg.Done()
		for range 200 {
			line := s.breakpointBody(ses, b, nil)["line"]
			if line != 5 && line != 4 {
				t.Errorf("line %v", line)
				return
			}
		}
	}()
	wg.Wait()
}

// A panic in the monitor goroutine ends the session with an error the client
// sees and a log line, and the adapter survives.
func TestMonitorPanicEndsTheSession(t *testing.T) {
	var out, logs bytes.Buffer
	s := NewServer(Config{Stderr: &logs}, &out)
	// No controller: the monitor's first look at it panics.
	s.runMonitor(context.Background(), nil, &session{notes: map[int]string{}})
	if !strings.Contains(logs.String(), "monitor: panic") {
		t.Fatalf("log %q", logs.String())
	}
	var events []string
	var stderr string
	r := bufio.NewReader(&out)
	for {
		body, err := readMessage(r)
		if err != nil {
			break
		}
		var m struct {
			Event string `json:"event"`
			Body  struct {
				Category string `json:"category"`
				Output   string `json:"output"`
				ExitCode *int   `json:"exitCode"`
			} `json:"body"`
		}
		if err := json.Unmarshal(body, &m); err != nil {
			t.Fatal(err)
		}
		events = append(events, m.Event)
		if m.Event == "output" && m.Body.Category == "stderr" {
			stderr = m.Body.Output
		}
		if m.Event == "exited" && (m.Body.ExitCode == nil || *m.Body.ExitCode != 1) {
			t.Fatalf("exit code %v", m.Body.ExitCode)
		}
	}
	if got := strings.Join(events, ","); got != "output,exited,terminated" {
		t.Fatalf("events %s", got)
	}
	if !strings.Contains(stderr, "Internal error") {
		t.Fatalf("stderr %q", stderr)
	}
}
