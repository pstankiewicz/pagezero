package mcp

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"pagezero/internal/cli"
	"pagezero/internal/settings"
)

func (r *rig) launched() []string {
	r.cfgMu.Lock()
	defer r.cfgMu.Unlock()
	var out []string
	for _, c := range r.cfgs {
		out = append(out, c.SoundDevice)
	}
	return out
}

func waitEnded(t *testing.T, s *fakeSession, what string) {
	t.Helper()
	select {
	case <-s.done:
	case <-time.After(10 * time.Second):
		t.Fatalf("the emulator was not closed: %s", what)
	}
}

func TestRunSoundDevice(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	r.ok("run", nil)
	if got := r.launched(); len(got) != 1 || got[0] != "dummy" {
		t.Fatalf("default run: sound devices %q, want [dummy]", got)
	}
	r.ok("stop", nil)
	r.ok("run", map[string]any{"sound": true})
	if got := r.launched(); len(got) != 2 || got[1] != "" {
		t.Fatalf("sound true: sound devices %q, want VICE's own", got)
	}
}

func TestSoundDeviceSetting(t *testing.T) {
	r := newRig(t, opts{set: func(s *settings.Settings) { s.Emulator.SoundDevice = settings.SoundDeviceNone }})
	r.init()
	r.ok("run", map[string]any{"sound": true})
	if got := r.launched(); len(got) != 1 || got[0] != "dummy" {
		t.Fatalf("setting none: sound devices %q, want [dummy]", got)
	}
}

func TestViceLogTool(t *testing.T) {
	r := newRig(t, opts{})
	r.output = "Initializing SID\nCannot initialize SID engine\x1b[31m\r\nlast\x00line\n"
	r.init()
	if got := r.ok("vice_log", nil); got["available"] != false {
		t.Fatalf("before any run: %v", got)
	}
	r.ok("run", nil)
	got := r.ok("vice_log", nil)
	log, _ := got["log"].(string)
	if got["available"] != true || !strings.Contains(log, "Cannot initialize SID engine?[31m\nlast?line") || strings.ContainsAny(log, "\x1b\x00\r") {
		t.Fatalf("log %q", log)
	}
	if got["hint"] == nil {
		t.Errorf("no hint for the SID message: %v", got)
	}
	one := r.ok("vice_log", map[string]any{"lines": 1})
	if one["log"] != "last?line" || one["truncated"] != true {
		t.Fatalf("lines 1: %v", one)
	}
	if _, isErr, _ := r.tool("vice_log", map[string]any{"lines": 201}); !isErr {
		t.Error("lines 201 was accepted")
	}
}

func TestTailLogCaps(t *testing.T) {
	big := strings.Repeat("é", maxLogBytes) // 2 bytes each: over the byte cap
	got, cut := tailLog(big, maxLogLines)
	if !cut || len(got) > maxLogBytes || strings.Contains(got, "\uFFFD") {
		t.Errorf("byte cap: cut=%v len=%d", cut, len(got))
	}
	var lines []string
	for i := 0; i < 500; i++ {
		lines = append(lines, "x")
	}
	got, cut = tailLog(strings.Join(lines, "\n"), maxLogLines)
	if !cut || strings.Count(got, "\n") != maxLogLines-1 {
		t.Errorf("line cap: cut=%v lines=%d", cut, strings.Count(got, "\n")+1)
	}
	if got, cut = tailLog("a\xffb\n", 10); cut || got != "a?b" {
		t.Errorf("bad UTF-8: %q %v", got, cut)
	}
}

// The emulator of the server ends when the client disconnects (the input
// ends), before Serve returns.
func TestDisconnectClosesEmulator(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	r.ok("run", nil)
	s := <-r.sessions
	r.in.Close()
	waitEnded(t, s, "client disconnect") // the cleanup waits for Serve to return
}

func TestIdleTimeoutClosesEmulator(t *testing.T) {
	old := idleCheck
	idleCheck = 10 * time.Millisecond
	t.Cleanup(func() { idleCheck = old })
	r := newRig(t, opts{idle: 300 * time.Millisecond})
	r.init()
	r.ok("run", nil)
	s := <-r.sessions
	// a call keeps the emulator open: it counts as activity
	for i := 0; i < 3; i++ {
		time.Sleep(150 * time.Millisecond)
		r.ok("vice_log", nil)
		select {
		case <-s.done:
			t.Fatal("the emulator was closed while calls kept coming")
		default:
		}
	}
	waitEnded(t, s, "idle timeout")
	// the server still works, and a new run starts a new emulator
	r.ok("run", nil)
	s2 := <-r.sessions
	if s2 == s {
		t.Fatal("no new emulator")
	}
}

func TestNoIdleTimeoutKeepsEmulator(t *testing.T) {
	old := idleCheck
	idleCheck = 10 * time.Millisecond
	t.Cleanup(func() { idleCheck = old })
	r := newRig(t, opts{})
	r.init()
	r.ok("run", nil)
	s := <-r.sessions
	time.Sleep(200 * time.Millisecond)
	select {
	case <-s.done:
		t.Fatal("the emulator was closed with the idle timeout off")
	default:
	}
}

func TestIdleTimeoutFlag(t *testing.T) {
	for _, args := range [][]string{{"-idle-timeout"}, {"-idle-timeout", "x"}, {"-idle-timeout=-1"}, {"--idle-timeout", "99999999"}} {
		var out, errb bytes.Buffer
		if code := Run(args, strings.NewReader(""), &out, &errb, "test"); code != cli.ExitUsage {
			t.Errorf("%v: exit %d, want %d (stderr %q)", args, code, cli.ExitUsage, errb.String())
		}
		if out.Len() != 0 {
			t.Errorf("%v: wrote to the protocol stream: %q", args, out.String())
		}
	}
	root := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": goodSrc})
	for _, args := range [][]string{{"-idle-timeout", "0", root}, {"-idle-timeout=5", root}} {
		if code := Run(args, strings.NewReader(""), io.Discard, io.Discard, "test"); code != cli.ExitOK {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}
