package ide

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// mapLines is a Lines of a build: "file:line" to the addresses of the line.
type mapLines map[string][]uint16

func (m mapLines) AddrsOf(file string, line int) []uint16 { return m[fmt.Sprintf("%s:%d", file, line)] }

func (m mapLines) LineAt(addr uint16) (string, int, bool) {
	for k, as := range m {
		for _, a := range as {
			if a == addr {
				i := strings.LastIndexByte(k, ':')
				l, _ := strconv.Atoi(k[i+1:])
				return k[:i], l, true
			}
		}
	}
	return "", 0, false
}

func byAddr(b *Breakpoints) map[int]Breakpoint {
	got := map[int]Breakpoint{}
	for _, x := range b.List() {
		got[x.Line] = x
	}
	return got
}

func TestAddressBreakpointsFollowTheirLineAfterARebuild(t *testing.T) {
	var b Breakpoints
	b.Resolve(mapLines{"a.asm:4": {0xC002}, "a.asm:7": {0xC010}})
	b.ToggleAddr(0xC002) // on the line a.asm:4
	b.ToggleAddr(0xC010) // on a.asm:7
	b.ToggleAddr(0xD000) // no source line
	// A rebuild: line 4 moved, line 7 lost its code.
	b.Resolve(mapLines{"a.asm:4": {0xC006}})
	got := byAddr(&b)
	if len(got) != 3 {
		t.Fatalf("%+v", b.List())
	}
	if m, ok := got[0xC006]; !ok || !m.Resolved || m.SrcLine != 4 {
		t.Fatalf("line 4 did not move: %+v", got)
	}
	if l, ok := got[0xC010]; !ok || l.Resolved {
		t.Fatalf("line 7 is not marked as lost: %+v", got)
	}
	if d, ok := got[0xD000]; !ok || !d.Resolved {
		t.Fatalf("an address without a line changed: %+v", got)
	}
	if _, ok := b.GetAddr(0xC006); !ok {
		t.Fatal("GetAddr does not find the moved breakpoint")
	}
	// A failed build (no debug information) changes nothing, and the next
	// one still follows: line 7 has code again.
	b.Resolve(nil)
	b.Resolve(mapLines{"a.asm:4": {0xC00A}, "a.asm:7": {0xC020}})
	got = byAddr(&b)
	if _, ok := got[0xC00A]; !ok {
		t.Fatalf("line 4 did not follow after a failed build: %+v", got)
	}
	if l, ok := got[0xC020]; !ok || !l.Resolved {
		t.Fatalf("line 7 did not come back: %+v", got)
	}
}

func TestAddressBreakpointsThatMeetAreOne(t *testing.T) {
	var b Breakpoints
	b.Resolve(mapLines{"a.asm:1": {0x100}, "a.asm:2": {0x102}})
	b.ToggleAddr(0x100)
	b.ToggleAddr(0x102)
	b.Resolve(mapLines{"a.asm:1": {0x200}, "a.asm:2": {0x200}})
	if n := b.Len(); n != 1 {
		t.Fatalf("%d breakpoints: %+v", n, b.List())
	}
}
