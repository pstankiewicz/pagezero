package mcp

import (
	"testing"
)

func TestBuildReportsBasicMemory(t *testing.T) {
	files := map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/a.bas\"]\n" +
			"[[targets]]\nname = \"big\"\nsources = [\"src/b.bas\"]\n" +
			"[[targets]]\nname = \"asm\"\nsources = [\"src/main.asm\"]\n",
		"src/a.bas":    "10 dim a(9),b(n)\n20 x=1\n",
		"src/b.bas":    "10 dim a(9000)\n",
		"src/main.asm": goodSrc,
	}
	r := newRig(t, opts{files: files})
	r.init()
	b := r.ok("build", nil)
	m, _ := b["basic_memory"].(map[string]any)
	if b["ok"] != true || m == nil {
		t.Fatalf("build %v", b)
	}
	if m["variables"].(float64) != 14 || m["arrays"].(float64) != 5+2+10*5+5+2 || m["limit"].(float64) != 38911 ||
		m["strings_counted"] != false {
		t.Fatalf("basic_memory %v", m)
	}
	un, _ := m["unknown"].([]any)
	if len(un) != 1 || un[0] != "b" {
		t.Fatalf("unknown %v", m["unknown"])
	}
	want := m["limit"].(float64) - m["program"].(float64) - m["variables"].(float64) - m["arrays"].(float64)
	if m["free"].(float64) != want {
		t.Fatalf("free %v, want %v", m["free"], want)
	}

	// A program that does not fit: the build fails, with the numbers.
	b = r.ok("build", map[string]any{"target": "big", "warnings": "all"})
	m, _ = b["basic_memory"].(map[string]any)
	if b["ok"] != false || m == nil || m["free"].(float64) >= 0 {
		t.Fatalf("big build %v", b)
	}

	// Another language has no estimate.
	if b = r.ok("build", map[string]any{"target": "asm"}); b["basic_memory"] != nil {
		t.Fatalf("asm build %v", b)
	}
}
