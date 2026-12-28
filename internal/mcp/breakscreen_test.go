package mcp

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestScreenBreak(t *testing.T) {
	pad := func(l ...string) []string { return append(l, "", "") }
	for _, c := range []struct {
		lines []string
		want  string
	}{
		{pad("LOAD\"*\",8,1", "", "LOADING", "?BREAK  ERROR"), "?BREAK  ERROR"},
		{pad("RUN", "BREAK", "READY."), "BREAK"},
		{pad("  break in 120  "), "break in 120"},
		{pad("READY.", "PRINT \"BREAK\""), ""},
		{pad("BREAKOUT", "THE BREAK IS OVER"), ""},
		{pad("BREAK IN"), ""},
		{nil, ""},
	} {
		if got := screenBreak(c.lines); got != c.want {
			t.Errorf("%q: %q, want %q", c.lines, got, c.want)
		}
	}
	// long input stays linear
	big := make([]string, 100000)
	for i := range big {
		big[i] = strings.Repeat("A", 40)
	}
	if screenBreak(big) != "" {
		t.Error("false break")
	}
}

func TestScreenBooting(t *testing.T) {
	for _, c := range []struct {
		lines []string
		want  bool
	}{
		{[]string{"", "   "}, true},
		{[]string{"    **** COMMODORE 64 BASIC V2 ****"}, true},
		{[]string{"READY."}, true},
		{[]string{"SEARCHING FOR *"}, true},
		{[]string{"?BREAK  ERROR"}, true},
		{[]string{"SCORE 0010", "LIVES 3"}, false},
	} {
		if got := screenBooting(c.lines); got != c.want {
			t.Errorf("%q: %v, want %v", c.lines, got, c.want)
		}
	}
}

// The run tests use fake screens that look like a boot for ever: they watch
// for a BREAK once, not for seconds. Tests of the watch set breakWait.
func init() { breakWait = 0 }

// run of a disk target (no gate: VICE autostarts it) is an error when the
// screen shows a BREAK, and the host keyboard is off unless asked for.
func TestRunDiskBreak(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	old := breakWait
	breakWait = 2 * time.Second
	defer func() { breakWait = old }()
	r := newRig(t, opts{files: bootAttachFiles()})
	r.init()
	r.dbg.Mem[0xDD00], r.dbg.Mem[0xD018] = 0x97, 0x15
	put := func(row int, s string) {
		for i, c := range s {
			v := byte(c)
			if c >= 'A' && c <= 'Z' {
				v = byte(c-'A') + 1
			}
			r.dbg.Mem[0x400+row*40+i] = v
		}
	}
	put(3, "?BREAK  ERROR")
	_, isErr, text := r.tool("run", map[string]any{"target": "game"})
	if !isErr || !strings.Contains(text, `"autostart":"break"`) || !strings.Contains(text, `"started":false`) {
		t.Fatalf("%v %q", isErr, text)
	}
	if !r.lastCfg().NoHostKeys {
		t.Error("a tool's run keeps the host keyboard")
	}
	r.ok("stop", nil)
	if _, isErr, text := r.tool("run", map[string]any{"target": "game", "host_keys": true}); !isErr {
		t.Fatalf("break not seen again: %q", text)
	}
	if r.lastCfg().NoHostKeys {
		t.Error("host_keys true still cut the keyboard off")
	}
}
