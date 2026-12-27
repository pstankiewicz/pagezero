package mcp

import (
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
)

// shellExit runs a shell that ends the given way and returns its error.
func shellExit(t *testing.T, script string) error {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	err := exec.Command("sh", "-c", script).Run()
	if err == nil {
		t.Fatal("the shell ended cleanly")
	}
	return err
}

// goneRun starts the fake emulator, ends it with err and returns the rig.
func goneRun(t *testing.T, err error) *rig {
	t.Helper()
	r := newRig(t, opts{})
	r.init()
	r.ok("run", nil)
	s := <-r.sessions
	s.err = err
	s.Stop()
	time.Sleep(300 * time.Millisecond)
	return r
}

func TestGoneReasonExitCode(t *testing.T) {
	r := goneRun(t, shellExit(t, "exit 3"))
	_, isErr, text := r.tool("read_memory", map[string]any{"address": 0x400, "length": 4})
	if !isErr || !strings.Contains(text, "exit code 3") {
		t.Fatalf("%v %q", isErr, text)
	}
}

func TestGoneReasonSignalKeptAfterTold(t *testing.T) {
	r := goneRun(t, shellExit(t, "kill -9 $$"))
	_, _, first := r.tool("read_memory", map[string]any{"address": 0x400, "length": 4})
	if !strings.Contains(first, "SIGKILL") || !strings.Contains(first, "memory pressure") || !strings.Contains(first, "The emulator has ended") {
		t.Fatalf("first %q", first)
	}
	// told once: the reason stays for every tool, briefly
	for _, tool := range []string{"registers", "read_memory", "pause", "step"} {
		args := map[string]any{}
		if tool == "read_memory" {
			args = map[string]any{"address": 0x400, "length": 4}
		}
		_, isErr, text := r.tool(tool, args)
		if !isErr || !strings.Contains(text, "SIGKILL") {
			t.Errorf("%s: %v %q", tool, isErr, text)
		}
		if strings.Contains(text, "Pause the program first") {
			t.Errorf("%s: misleading hint: %q", tool, text)
		}
	}
	// a new run forgets it
	r.ok("run", nil)
	if n := r.srv.goneNote(r.srv.controller()); n != "" {
		t.Errorf("note after a new run: %q", n)
	}
}

func TestGoneReasonStopTool(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	r.ok("run", nil)
	<-r.sessions
	r.ok("stop", nil)
	time.Sleep(300 * time.Millisecond)
	_, isErr, text := r.tool("read_memory", map[string]any{"address": 0x400, "length": 4})
	if !isErr || !strings.Contains(text, "the stop tool ended it") {
		t.Fatalf("%v %q", isErr, text)
	}
	_, _, again := r.tool("registers", nil)
	if !strings.Contains(again, "the stop tool ended it") {
		t.Errorf("second %q", again)
	}
}

func TestGoneNeverStarted(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	_, isErr, text := r.tool("read_memory", map[string]any{"address": 0x400, "length": 4})
	if !isErr || strings.Contains(text, "emulator has ended") || strings.Contains(text, "ended earlier") {
		t.Fatalf("%v %q", isErr, text)
	}
	if !strings.Contains(text, "no debug session") && !strings.Contains(text, "No program is running") {
		t.Errorf("message changed: %q", text)
	}
}

// A refusal that carries the controller's own "no emulator" text gets the
// reason too, whichever tool made it.
func TestExplainGoneOnRawError(t *testing.T) {
	r := goneRun(t, shellExit(t, "exit 7"))
	res := errResult("Cannot read memory: ide: no emulator is running. Pause the program first.")
	r.srv.explainGone(res)
	if !strings.Contains(res.text, "exit code 7") {
		t.Fatalf("%q", res.text)
	}
	n := newRig(t, opts{})
	n.init()
	raw := errResult("Cannot read memory: ide: no emulator is running.")
	n.srv.explainGone(raw)
	if strings.Contains(raw.text, "ended") {
		t.Fatalf("never started: %q", raw.text)
	}
}

// A start that fails after VICE began is not a kill by memory pressure: the
// stop is ours and the attach error is the reason (audit 75, R75-P1).
func TestGoneFailedStartNamesTheCause(t *testing.T) {
	exit := shellExit(t, "kill -9 $$")
	r := newRig(t, opts{})
	r.attachErr, r.exitErr = errors.New("attach refused: monitor port closed"), exit
	r.init()
	_, isErr, text := r.tool("run", nil)
	if !isErr {
		t.Fatalf("run succeeded: %q", text)
	}
	if strings.Contains(text, "The emulator has ended") || strings.Contains(text, "SIGKILL") {
		t.Errorf("run's own refusal carries an end note: %q", text)
	}
	time.Sleep(300 * time.Millisecond)
	_, isErr, text = r.tool("registers", nil)
	if !isErr || !strings.Contains(text, "attach refused") {
		t.Fatalf("registers: %v %q", isErr, text)
	}
	if strings.Contains(text, "SIGKILL") || strings.Contains(text, "memory pressure") {
		t.Errorf("the start failure is reported as a kill: %q", text)
	}
}
