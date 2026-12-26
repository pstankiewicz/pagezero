package mcp

import (
	"strings"
	"testing"

	"pagezero/internal/settings"
	"pagezero/internal/vice"
)

func (r *rig) lastCfg() vice.Config {
	r.cfgMu.Lock()
	defer r.cfgMu.Unlock()
	return r.cfgs[len(r.cfgs)-1]
}

func TestRunVideo(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	if _, isErr, text := r.tool("run", map[string]any{"video": "secam"}); !isErr || !strings.Contains(text, "pal") {
		t.Fatalf("bad video: %v %q", isErr, text)
	}
	run := r.ok("run", map[string]any{"video": "NTSC"})
	if run["started"] != true || run["video"] != "ntsc" || r.lastCfg().Video != vice.NTSC {
		t.Fatalf("ntsc: %v %v", run, r.lastCfg().Video)
	}
	r.ok("stop", nil)
	run = r.ok("run", map[string]any{"video": "pal"})
	if run["video"] != "pal" || r.lastCfg().Video != vice.PAL {
		t.Fatalf("pal: %v %v", run, r.lastCfg().Video)
	}
	r.ok("stop", nil)
	// without the argument the setting counts, and the answer says which
	run = r.ok("run", nil)
	if run["video"] != "pal" {
		t.Fatalf("default: %v", run)
	}
}

func TestRunVideoFromSetting(t *testing.T) {
	r := newRig(t, opts{set: func(s *settings.Settings) { s.Emulator.Video = "ntsc" }})
	r.init()
	run := r.ok("run", nil)
	if run["video"] != "ntsc" || r.lastCfg().Video != vice.NTSC {
		t.Fatalf("setting: %v", run)
	}
}

func TestProfileArgument(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	for _, tl := range []string{"build", "test", "run", "game_test"} {
		_, isErr, text := r.tool(tl, map[string]any{"profile": "fast"})
		if !isErr || !strings.Contains(text, `unknown profile "fast"`) || !strings.Contains(text, "debug, release") {
			t.Errorf("%s: %v %q", tl, isErr, text)
		}
	}
	if b := r.ok("build", map[string]any{"profile": "release"}); b["profile"] != "release" || b["ok"] != true {
		t.Fatalf("release build %v", b)
	}
	if b := r.ok("build", map[string]any{"profile": "debug", "rebuild": true}); b["profile"] != "debug" {
		t.Fatalf("debug build %v", b)
	}
	r.ok("test", map[string]any{"profile": "release"})
	run := r.ok("run", map[string]any{"profile": "release", "debug": false})
	if run["profile"] != "release" || run["started"] != true {
		t.Fatalf("run %v", run)
	}
}
