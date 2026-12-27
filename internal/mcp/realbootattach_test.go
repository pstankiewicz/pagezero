package mcp

import (
	"strings"
	"testing"
)

// PAGEZERO_VICE_TESTS=1 go test ./internal/mcp/ -run RealBootAttach -v
func TestRealBootAttach(t *testing.T) {
	r := realRig(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/a.bas\"]\n" +
			"[[targets]]\nname = \"disk\"\noutput = \"build/disk.d64\"\nprograms = [{ target = \"main\", name = \"hello\" }]\n",
		"src/a.bas": "10 print \"marker-zq7\"\n",
	})
	run := r.ok("run", map[string]any{"target": "disk", "boot": "attach"})
	if run["started"] != true || run["autostart"] != "none" {
		t.Fatalf("run %v", run)
	}
	// Nothing was started: BASIC sits at READY. and the marker is not there.
	sc := r.ok("screen", nil)
	text := ""
	for _, l := range sc["lines"].([]any) {
		text += l.(string) + "\n"
	}
	if !strings.Contains(text, "READY.") || strings.Contains(strings.ToLower(text), "marker-zq7") {
		t.Fatalf("attach screen\n%s", text)
	}
	r.ok("stop", nil)

	run = r.ok("run", map[string]any{"target": "disk", "boot": "attach", "type_after_boot": "LOAD\"HELLO\",8\nRUN\n"})
	if run["started"] != true || run["typed_keys"] == nil {
		t.Fatalf("run %v", run)
	}
	if got := r.ok("wait_for_screen", map[string]any{"text": "marker-zq7", "timeout_seconds": 60}); got["found"] != true {
		t.Fatalf("marker %v", got)
	}
}
