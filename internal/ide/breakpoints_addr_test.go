package ide

import (
	"strings"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/ide/idetest"
)

func TestAddressBreakpoints(t *testing.T) {
	var b Breakpoints
	if !b.ToggleAddr(0xC002) || b.Toggle("", 3) {
		t.Fatal("toggle")
	}
	b.Toggle("a.asm", 3)
	if got, ok := b.GetAddr(0xC002); !ok || !got.ByAddr || !got.Resolved || got.File != "" {
		t.Fatalf("%+v", got)
	}
	if a, ok := b.List()[0].Address(); !ok || a != 0xC002 {
		t.Fatal("address")
	}
	// They are no gutter marks of any file, and a build does not unresolve them.
	if m := b.InFile("", nil); len(m) != 0 {
		t.Fatalf("marks %v", m)
	}
	b.Resolve(nil)
	// They are saved and come back.
	st := b.Export()
	var c Breakpoints
	c.Restore(cleanBreakpoints(st))
	if _, ok := c.GetAddr(0xC002); !ok || c.Len() != 2 {
		t.Fatalf("restored %+v", c.List())
	}
	if !b.ToggleAddr(0xC002) == false {
		t.Fatal("second toggle")
	}
}

func TestAddressBreakpointReachesTheSession(t *testing.T) {
	fake := idetest.New()
	bps := &Breakpoints{}
	d := newDebug(fake, bps, cInfo(t), false, nil)
	d.start()
	defer d.Close()
	fake.StopAt(0x810, debugger.ReasonBreakpoint, "main.c", 5)
	bps.ToggleAddr(0xC002)
	d.SyncBreakpoints()
	waitCond(t, "the breakpoint", func() bool {
		for _, c := range fake.Calls() {
			if strings.HasPrefix(c, "AddBreakpoint :0 ") && strings.HasSuffix(c, "addr=$C002") {
				return true
			}
		}
		return false
	})
}
