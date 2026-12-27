package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestPetsciiKeys(t *testing.T) {
	got, err := petsciiKeys("Run\n{f1}{UP}{right}{2 down}{$93}{147}x")
	want := []byte{'R', 'U', 'N', 0x0d, 0x85, 0x91, 0x1d, 0x11, 0x11, 0x93, 0x93, 'X'}
	if err != nil || string(got) != string(want) {
		t.Fatalf("got % x, %v", got, err)
	}
	for _, bad := range []string{"{nokey}", "{f1", "a~", "é", strings.Repeat("a", maxTypeKeys+1)} {
		if _, err := petsciiKeys(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestTypeTool(t *testing.T) {
	r := liveRig(t)
	r.dbg.Mem[keyBufLen] = 10
	got := r.ok("type", map[string]any{"text": "list\n"})
	if got["typed"].(float64) != 5 || got["left"].(float64) != 0 {
		t.Fatalf("%v", got)
	}
	if b := r.dbg.MemBytes(keyBuf, 5); string(b) != "LIST\r" || r.dbg.MemBytes(keyCount, 1)[0] != 5 {
		t.Fatalf("buffer % x count %d", b, r.dbg.MemBytes(keyCount, 1)[0])
	}
	// the program empties the buffer: a long text goes in as it does
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(20 * time.Millisecond):
				r.dbg.WriteMemory(context.Background(), "", keyCount, []byte{0})
			}
		}
	}()
	got = r.ok("type", map[string]any{"text": strings.Repeat("a", 35), "timeout_seconds": 5})
	if got["typed"].(float64) != 35 {
		t.Fatalf("long %v", got)
	}
	if _, isErr, _ := r.tool("type", map[string]any{"text": "{bogus}"}); !isErr {
		t.Error("bad key accepted")
	}
}

func TestGameTestTool(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	got := r.ok("game_test", nil)
	if got["passed"].(float64) != 0 || !strings.Contains(got["message"].(string), "No tests") {
		t.Fatalf("no files %v", got)
	}
	r = newRig(t, opts{files: map[string]string{
		"pagezero.toml": tomlOne, "src/main.asm": goodSrc,
		"tests/a-bad.gametest.toml":  "[[assert]]\nframe = 1\n",
		"tests/b-snap.gametest.toml": "snapshot = \"../x.vsf\"\n[[assert]]\nframe = 1\nscreen = \"x\"\n",
		"tests/notes.txt":            "x",
	}})
	r.init()
	got = r.ok("game_test", nil)
	rows := got["tests"].([]any)
	if got["failed"].(float64) != 2 || len(rows) != 2 {
		t.Fatalf("rows %v", got)
	}
	for _, row := range rows {
		m := row.(map[string]any)
		if m["passed"] != false || m["error"] == "" {
			t.Errorf("row %v", m)
		}
	}
	if got := r.ok("game_test", map[string]any{"pattern": "SNAP"}); len(got["tests"].([]any)) != 1 {
		t.Errorf("pattern %v", got)
	}
	if !strings.Contains(rows[1].(map[string]any)["error"].(string), "inside the project") {
		t.Errorf("snapshot outside: %v", rows[1])
	}
}

func TestGameTestTimeLimit(t *testing.T) {
	old := gameTestLimit
	gameTestLimit = time.Nanosecond
	defer func() { gameTestLimit = old }()
	r := newRig(t, opts{files: map[string]string{
		"pagezero.toml": tomlOne, "src/main.asm": goodSrc,
		"tests/a.gametest.toml": "[[assert]]\nframe = 1\n",
		"tests/b.gametest.toml": "[[assert]]\nframe = 1\n",
	}})
	r.init()
	got := r.ok("game_test", nil)
	if got["timed_out"] != true || len(got["tests"].([]any)) > 1 {
		t.Fatalf("limit %v", got)
	}
}

func TestGameTestTargetAndLabels(t *testing.T) {
	two := tomlOne + "[[targets]]\nname = \"alt\"\nsources = [\"src/main.asm\"]\n"
	r := newRig(t, opts{files: map[string]string{
		"pagezero.toml": two, "src/main.asm": goodSrc,
		"tests/a-label.gametest.toml":  "[[assert]]\nframe = 1\nmem = \"strat\"\nge = 1\n",
		"tests/b-alt.gametest.toml":    "target = \"alt\"\n[[assert]]\nframe = 1\nmem = \"strat\"\nge = 1\n",
		"tests/c-nosuch.gametest.toml": "target = \"nosuch\"\n[[assert]]\nframe = 1\nscreen = \"x\"\n",
		"tests/d-badcmp.gametest.toml": "[[assert]]\nframe = 1\nmem = \"$10\"\nge = 1\nle = 2\n",
	}})
	r.init()
	errOf := func(got map[string]any, i int) string {
		return got["tests"].([]any)[i].(map[string]any)["error"].(string)
	}
	got := r.ok("game_test", nil)
	if got["failed"].(float64) != 4 {
		t.Fatalf("%v", got)
	}
	if e := errOf(got, 0); !strings.Contains(e, `unknown label "strat" (closest: "start")`) || !strings.Contains(e, "line 3, mem") {
		t.Errorf("label: %s", e)
	}
	if e := errOf(got, 1); !strings.Contains(e, `unknown label "strat"`) {
		t.Errorf("alt target built and used: %s", e)
	}
	if e := errOf(got, 2); !strings.Contains(e, "Cannot use target nosuch") {
		t.Errorf("nosuch: %s", e)
	}
	if e := errOf(got, 3); !strings.Contains(e, "a-badcmp") && !strings.Contains(e, "tests/d-badcmp.gametest.toml: bad game test: assert 1 (line 5, le)") {
		t.Errorf("badcmp: %s", e)
	}
	// A call that names a target refuses the files of another one.
	got = r.ok("game_test", map[string]any{"target": "main", "pattern": "b-alt"})
	if e := errOf(got, 0); !strings.Contains(e, `target "alt" differs from the target of the call, "main"`) {
		t.Errorf("explicit target: %s", e)
	}
}

// A later target that does not build keeps the rows already run and adds a
// failed row; the result has the real wall time.
func TestGameTestBuildFailureKeepsRows(t *testing.T) {
	two := tomlOne + "[[targets]]\nname = \"broken\"\nsources = [\"src/bad.asm\"]\n"
	r := newRig(t, opts{files: map[string]string{
		"pagezero.toml": two, "src/main.asm": goodSrc, "src/bad.asm": "  bogus_opcode $zz\n",
		"tests/a.gametest.toml": "[[assert]]\nframe = 1\nmem = \"nosuch\"\nge = 1\n",
		"tests/b.gametest.toml": "target = \"broken\"\n[[assert]]\nframe = 1\nscreen = \"x\"\n",
	}})
	r.init()
	_, isErr, text := r.tool("game_test", nil)
	var got map[string]any
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatal(err, text)
	}
	rows, _ := got["tests"].([]any)
	if !isErr || got["built"] != false || len(rows) != 2 || got["failed"].(float64) != 2 || got["problems"] == nil {
		t.Fatalf("%v", got)
	}
	if _, ok := got["duration_ms"]; !ok {
		t.Errorf("no duration_ms: %v", got)
	}
}
