package mcp

import (
	"strings"
	"testing"

	"pagezero/internal/vice"
)

func TestParseVICIIModel(t *testing.T) {
	for _, c := range []struct{ model, video, wantM, wantV, msg string }{
		{"", "", "", "", ""},
		{"", "ntsc", "", "ntsc", ""},
		{"8565", "", "8565", "pal", ""},
		{" 8565 ", "pal", "8565", "pal", ""},
		{"6572", "pal", "6572", "pal", ""},
		{"8562", "", "8562", "ntsc", ""},
		{"6567R56A", "ntsc", "6567r56a", "ntsc", ""},
		{"8562", "pal", "", "pal", "NTSC chip"},
		{"6569", "ntsc", "", "ntsc", "PAL chip"},
		{"6581", "", "", "", "vicii_model is one of"},
		{"6569 -x", "", "", "", "vicii_model is one of"},
	} {
		m, v, msg := parseVICIIModel(c.model, c.video)
		if m != c.wantM || v != c.wantV || (c.msg == "") != (msg == "") || !strings.Contains(msg, c.msg) {
			t.Errorf("%+v: got %q %q %q", c, m, v, msg)
		}
	}
}

func TestRunVICIIModel(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	for _, bad := range []map[string]any{{"vicii_model": "6581"}, {"vicii_model": "8562", "video": "pal"}} {
		if _, isErr, text := r.tool("run", bad); !isErr || !strings.Contains(text, "vicii_model") {
			t.Fatalf("%v: %v %q", bad, isErr, text)
		}
	}
	run := r.ok("run", map[string]any{"vicii_model": "8565"})
	if run["vicii_model"] != "8565" || run["video"] != "pal" || r.lastCfg().VICIIModel != "8565" {
		t.Fatalf("8565: %v %q", run, r.lastCfg().VICIIModel)
	}
	r.ok("stop", nil)
	run = r.ok("run", map[string]any{"vicii_model": "6567"})
	if run["video"] != "ntsc" || r.lastCfg().VICIIModel != "6567" || r.lastCfg().Video != vice.NTSC {
		t.Fatalf("6567: %v %+v", run, r.lastCfg())
	}
	r.ok("stop", nil)
	run = r.ok("run", nil)
	if _, has := run["vicii_model"]; has || r.lastCfg().VICIIModel != "" {
		t.Fatalf("default: %v %q", run, r.lastCfg().VICIIModel)
	}
}

func TestGameTestVICIIModelRefused(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	if _, isErr, text := r.tool("game_test", map[string]any{"vicii_model": "nope"}); !isErr || !strings.Contains(text, "vicii_model") {
		t.Fatalf("%v %q", isErr, text)
	}
}

func TestScreenBorderNeedsPNG(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	if _, isErr, text := r.tool("screen", map[string]any{"border": true}); !isErr || !strings.Contains(text, "border needs png") {
		t.Fatalf("%v %q", isErr, text)
	}
}
