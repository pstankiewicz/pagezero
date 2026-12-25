package mcp

import (
	"runtime"
	"strings"
	"testing"
)

// asmFirst is a project whose first target is assembler and whose second is
// structured BASIC.
func asmFirst() map[string]string {
	return map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nname = \"mapdraw\"\nsources = [\"src/main.asm\"]\n" +
			"[[targets]]\nname = \"main\"\nsources = [\"src/main.sbas\"]\n",
		"src/main.sbas": sbasSrc, "src/main.asm": goodSrc,
	}
}

func TestBasicCallsDefaultToBasicTarget(t *testing.T) {
	r := newRig(t, opts{files: asmFirst()})
	r.init()
	if got := r.ok("listing", nil); got["target"] != "main" {
		t.Errorf("listing target %v", got["target"])
	}
	if got := r.ok("basic_cost", nil); got["target"] != "main" {
		t.Errorf("basic_cost target %v", got["target"])
	}
	// A span without a target reaches the span check of the BASIC target.
	_, isErr, text := r.tool("profile", map[string]any{"from": "nowhere.sbas:1", "to": "10"})
	if !isErr || !strings.Contains(text, "no source file \"nowhere.sbas\"") {
		t.Errorf("profile span: %v %q", isErr, text)
	}
}

func TestBasicCallsNameTheBasicTargets(t *testing.T) {
	r := newRig(t, opts{files: asmFirst()})
	r.init()
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"listing", map[string]any{"target": "mapdraw"}},
		{"basic_cost", map[string]any{"target": "mapdraw"}},
		{"profile", map[string]any{"target": "mapdraw", "from": "10", "to": "20"}},
	} {
		_, isErr, text := r.tool(c.tool, c.args)
		if !isErr || !strings.Contains(text, `BASIC targets: main; pass target "main"`) {
			t.Errorf("%s: %v %q", c.tool, isErr, text)
		}
	}
	// A project without BASIC says which targets it has.
	r = newRig(t, opts{files: map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nname = \"mapdraw\"\nsources = [\"src/main.asm\"]\n",
		"src/main.asm":  goodSrc,
	}})
	r.init()
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"listing", nil},
		{"basic_cost", nil},
		{"profile", map[string]any{"from": "10", "to": "20"}},
	} {
		_, isErr, text := r.tool(c.tool, c.args)
		if !isErr || !strings.Contains(text, "needs a BASIC or structured BASIC target") || !strings.Contains(text, "mapdraw (auto, .asm)") {
			t.Errorf("%s: %v %q", c.tool, isErr, text)
		}
	}
}

func TestRunNamesTheTargetItStarted(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	r := newRig(t, opts{files: asmFirst()})
	r.init()
	got := r.ok("run", nil)
	if got["started"] != true || got["target"] != "mapdraw" {
		t.Fatalf("run %v", got)
	}
	others, _ := got["other_targets"].([]any)
	if len(others) != 1 || others[0] != "main" || !strings.Contains(got["target_note"].(string), "first target") {
		t.Errorf("other targets %v", got)
	}
	r.ok("stop", nil)
	got = r.ok("run", map[string]any{"target": "mapdraw"})
	if _, has := got["other_targets"]; has {
		t.Errorf("a named target lists others: %v", got)
	}
}
