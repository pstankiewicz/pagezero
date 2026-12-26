package mcp

import (
	"fmt"
	"runtime"
	"strings"
	"testing"

	"pagezero/internal/profiler"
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

// R71-P1: profile on VICE without a target uses the target run started: an
// assembler target gets no BASIC lines even when a BASIC target exists.
func TestProfileVICEUsesRunTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	r := newRig(t, opts{files: asmFirst()})
	r.init()
	r.dbg.Prof = &profiler.Profile{Total: 100, Instrs: []profiler.InstrStat{{Addr: 0x0810, Cycles: 100, Count: 1, Func: 0x0810}}}
	if run := r.ok("run", nil); run["target"] != "mapdraw" {
		t.Fatalf("run %v", run)
	}
	st := r.ok("profile", map[string]any{"emulator": "vice", "action": "start", "basic_lines": true})
	if st["counting"] != true || st["basic_lines"] != false {
		t.Errorf("assembler run: %v", st)
	}
}

// R71-R5: a MOSpeed-only project gets the MOSpeed message, and other_targets
// is capped with a count.
func TestMOSpeedAndOtherTargetsCap(t *testing.T) {
	r := newRig(t, opts{files: map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/main.bas\"]\ncompiler = \"mospeed\"\n",
		"src/main.bas":  "10 print 1\n",
	}})
	r.init()
	_, isErr, text := r.tool("listing", nil)
	if !isErr || !strings.Contains(text, "MOSpeed") || strings.Contains(text, "the project has none") {
		t.Errorf("listing: %v %q", isErr, text)
	}
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	toml := "name = \"demo\"\n"
	for i := 0; i < 30; i++ {
		toml += fmt.Sprintf("[[targets]]\nname = \"t%02d\"\nsources = [\"src/main.asm\"]\n", i)
	}
	r = newRig(t, opts{files: map[string]string{"pagezero.toml": toml, "src/main.asm": goodSrc}})
	r.init()
	got := r.ok("run", nil)
	others, _ := got["other_targets"].([]any)
	if len(others) != maxOtherTargets || got["other_targets_count"] != float64(29) {
		t.Errorf("other targets %d %v", len(others), got["other_targets_count"])
	}
}

func TestWriteMemoryIsDestructive(t *testing.T) {
	if !toolWriteMemory.destructive {
		t.Error("write_memory must carry destructiveHint")
	}
}
