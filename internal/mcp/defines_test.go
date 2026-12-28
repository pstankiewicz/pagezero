package mcp

import (
	"strings"
	"testing"
)

const defSbas = "const debug = 1\nif debug then print \"dbg\"\nprint \"hi\"\n"

func definesRig(t *testing.T, extra string) *rig {
	t.Helper()
	r := newRig(t, opts{files: map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/main.sbas\"]\n" +
			"[[targets]]\nname = \"asm\"\nsources = [\"src/main.asm\"]\n" + extra,
		"src/main.sbas": defSbas, "src/main.asm": goodSrc,
	}})
	r.init()
	return r
}

func listingText(t *testing.T, r *rig, args map[string]any) string {
	t.Helper()
	args["target"] = "main"
	var sb strings.Builder
	for _, l := range r.ok("listing", args)["lines"].([]any) {
		sb.WriteString(l.(map[string]any)["text"].(string) + "\n")
	}
	return sb.String()
}

func TestDefinesOnBuildAndListing(t *testing.T) {
	r := definesRig(t, "")
	base := listingText(t, r, map[string]any{})
	if !strings.Contains(base, "dbg") {
		t.Fatalf("debug listing:\n%s", base)
	}
	rel := listingText(t, r, map[string]any{"defines": map[string]any{"debug": 0}})
	t.Logf("debug:\n%s\nrelease:\n%s", base, rel)
	if rel == base {
		t.Errorf("override changed nothing:\n%s", rel)
	}
	got := r.ok("build", map[string]any{"target": "main", "profile": "release", "defines": map[string]any{"debug": 0}})
	if got["profile"] != "release" || got["ok"] != true {
		t.Fatalf("build %v", got)
	}
	if d, _ := got["defines"].(map[string]any); d["debug"] != float64(0) {
		t.Errorf("defines not reported: %v", got)
	}
	// A later plain build is the debug program again.
	got = r.ok("build", map[string]any{"target": "main"})
	if _, has := got["defines"]; has || got["profile"] != "debug" {
		t.Errorf("plain build %v", got)
	}
	if again := listingText(t, r, map[string]any{}); again != base {
		t.Errorf("plain listing changed:\n%s", again)
	}
}

func TestReleaseProfileDefinesReachStructuredBASIC(t *testing.T) {
	r := definesRig(t, "[profiles.release.defines]\ndebug = 0\n")
	if got := listingText(t, r, map[string]any{"profile": "release"}); got == listingText(t, r, map[string]any{}) {
		t.Errorf("release profile did not change the listing:\n%s", got)
	}
}

func TestBadDefines(t *testing.T) {
	r := definesRig(t, "")
	for name, args := range map[string]map[string]any{
		"unknown const": {"target": "main", "defines": map[string]any{"nope": 1}},
		"bad name":      {"target": "main", "defines": map[string]any{"1x": 1}},
		"big value":     {"target": "main", "defines": map[string]any{"debug": 1 << 40}},
		"fraction":      {"target": "main", "defines": map[string]any{"debug": 1.5}},
	} {
		res, isErr, text := r.tool("build", args)
		if name == "unknown const" {
			if res["ok"] != false {
				t.Errorf("%s: %v %v", name, res, text)
			}
			continue
		}
		if !isErr && res["ok"] != false {
			t.Errorf("%s accepted: %v %s", name, res, text)
		}
	}
}

// basic_cost describes the program that was built: with a release default
// profile the debug block is gone from the cost too (R76-P3).
func TestBasicCostUsesProfileDefines(t *testing.T) {
	r := newRig(t, opts{files: map[string]string{
		"pagezero.toml": "name = \"demo\"\ndefault_profile = \"release\"\n[[targets]]\nname = \"main\"\nsources = [\"src/main.sbas\"]\n" +
			"[profiles.release.defines]\ndebug = 0\n",
		"src/main.sbas": defSbas,
	}})
	r.init()
	lines := r.ok("listing", map[string]any{"target": "main"})["lines"].([]any)
	cost := r.ok("basic_cost", map[string]any{"target": "main"})["lines"].([]any)
	if len(cost) != len(lines) {
		t.Errorf("basic_cost has %d lines, the built program %d", len(cost), len(lines))
	}
}

// A define with no const in the source is a const: the profile's defines
// fold the debug blocks, and basic_cost sees the same program.
func TestProfileDefinesWithoutConst(t *testing.T) {
	toml := func(def string) string {
		return "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/main.sbas\"]\n" +
			"[profiles.debug.defines]\ndebug = 1\n[profiles.release.defines]\ndebug = 0\n" + def
	}
	r := newRig(t, opts{files: map[string]string{
		"pagezero.toml": toml(""),
		"src/main.sbas": "if debug then print \"dbg\"\nprint \"hi\"\n",
	}})
	r.init()
	dbg := listingText(t, r, map[string]any{"profile": "debug"})
	rel := listingText(t, r, map[string]any{"profile": "release"})
	if !strings.Contains(dbg, "dbg") || strings.Contains(rel, "dbg") {
		t.Errorf("debug:\n%s\nrelease:\n%s", dbg, rel)
	}
	if strings.Contains(dbg, "before it gets a value") {
		t.Errorf("warning kept:\n%s", dbg)
	}
	// A call define of a name the program uses works; a typo is an error.
	if got := listingText(t, r, map[string]any{"defines": map[string]any{"debug": 0}}); strings.Contains(got, "dbg") {
		t.Errorf("call define:\n%s", got)
	}
	res, _, text := r.tool("build", map[string]any{"target": "main", "defines": map[string]any{"debgu": 1}})
	if res["ok"] != false {
		t.Errorf("typo accepted: %v %s", res, text)
	}
}
