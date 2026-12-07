package ui

import (
	"strings"
	"testing"
	"time"
)

func TestGoToAddressFindsTheSourceLine(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	h.s.gut.SetDebounce(15 * time.Millisecond)
	h.s.gut.Touch()
	h.waitFor("the first snapshot", func() bool { return h.s.gut.Latest().Cell("src/main.asm", 2).OK })

	// Open another file first, so the jump has to switch tabs.
	h.s.openPath(root + "/src/irq.asm")
	h.frame()
	for _, in := range []string{"$0803", "2051", "0x0803", "$0801+2"} {
		h.s.status = ""
		h.s.gotoAddress(in)
		h.frame()
		cur := h.s.fgroup().cur()
		if cur == nil || !strings.HasSuffix(cur.od.doc.Path, "main.asm") {
			t.Fatalf("%q: shown file is not main.asm (status %q)", in, h.s.status)
		}
		if line, _ := cur.ed.Caret(); line != 2 {
			t.Errorf("%q: caret on line %d, want 2", in, line)
		}
		h.s.openPath(root + "/src/irq.asm")
	}

	h.s.status = ""
	h.s.gotoAddress("$c000")
	if h.s.status == "" {
		t.Error("an address outside the program gave no message")
	}
	h.s.status = ""
	h.s.gotoAddress("hello world")
	if !strings.Contains(h.s.status, "hello world") {
		t.Errorf("a bad address says %q", h.s.status)
	}
}

func TestGoToBasicLine(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"b\"\n[[targets]]\nname = \"main\"\nsources = [\"main.bas\"]\n",
		"main.bas":      "10 print 1\r\n20 print 2\r\n30 goto 10\r\n",
	})
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	h.s.openPath(root + "/main.bas")
	h.frame()
	h.s.gotoBasicLine("30")
	if line, _ := h.s.fgroup().cur().ed.Caret(); line != 2 {
		t.Errorf("caret on line %d, want 2", line)
	}
	h.s.status = ""
	h.s.gotoBasicLine("25")
	if h.s.status == "" {
		t.Error("a missing BASIC line gave no message")
	}
	h.s.status = ""
	h.s.gotoBasicLine("abc")
	if h.s.status == "" {
		t.Error("a bad number gave no message")
	}
}
