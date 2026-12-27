package mcp

import (
	"bufio"
	"context"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/cli"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
	"pagezero/internal/vice"
)

// realRig is a server with the IDE's real controller and VICE from PATH.
// Sound is the dummy device, as in every test that starts VICE.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/mcp/ -run Real -v
func realRig(t *testing.T, files map[string]string) *rig {
	t.Helper()
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, _ = filepath.Abs(exe)
	root := mkProject(t, files)
	set := settings.Default()
	set.Trust.Folders = []string{root}
	set.Vice = map[string]string{"c64": exe}
	load := func() (settings.Settings, error) { return set, nil }
	env := cli.Env{
		LoadSettings: load,
		NewController: func(wake func()) *ide.Controller {
			deps := ide.DefaultDeps()
			deps.LoadSettings = load
			deps.Launch = func(ctx context.Context, cfg vice.Config, prog vice.Program) (ide.Session, error) {
				cfg.SoundDevice = "dummy"
				cfg.StartTimeout = 60 * time.Second
				cfg.StopTimeout = 10 * time.Second
				return vice.Launch(ctx, cfg, prog)
			}
			return ide.NewController(deps, wake)
		},
	}
	r := &rig{t: t, root: root, slow: 150 * time.Second}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	r.in, r.out = inW, bufio.NewReader(outR)
	r.srv = NewServer(Config{Dir: root, Version: "test", Env: env}, outW)
	r.done = make(chan error, 1)
	go func() {
		err := r.srv.Serve(context.Background(), inR)
		outW.Close()
		r.done <- err
	}()
	t.Cleanup(func() {
		inW.Close()
		select {
		case <-r.done:
		case <-time.After(30 * time.Second):
			t.Error("the server did not end")
		}
	})
	r.init()
	return r
}

const realToml = "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/a.bas\"]\n" +
	"[[targets]]\nname = \"game\"\nsources = [\"src/game.asm\"]\n"

const realGame = `* = $0801
!byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
        lda #1
        sta $0400
loop    jmp loop
`

func TestRealBasicReadyScreenAndType(t *testing.T) {
	r := realRig(t, map[string]string{
		"pagezero.toml": realToml,
		"src/a.bas":     "10 print \"hello\"\n20 input a$\n30 print \"got \";a$\n40 end\n",
		"src/game.asm":  realGame,
		"tests/one.gametest.toml": "[[assert]]\nframe = 5\nmem = \"$0400\"\neq = \"$01\"\n" +
			"[[assert]]\nframe = 6\nmem = \"$0400\"\neq = \"$02\"\n",
	})
	if run := r.ok("run", map[string]any{"stop_at_ready": true}); run["started"] != true {
		t.Fatalf("run %v", run)
	}
	if got := r.ok("wait_for_screen", map[string]any{"text": "hello", "timeout_seconds": 60}); got["found"] != true {
		t.Fatalf("hello %v", got)
	}
	if got := r.ok("wait_for_screen", map[string]any{"text": "? ", "timeout_seconds": 30}); got["found"] != true {
		t.Fatalf("prompt %v", got)
	}
	if got := r.ok("type", map[string]any{"text": "abc\n"}); got["typed"].(float64) != 4 {
		t.Fatalf("type %v", got)
	}
	ws := r.ok("wait_stop", map[string]any{"timeout_seconds": 30})
	if ws["reason"] != "BASIC ready" || ws["ended"] != "END" || ws["basic_line"].(float64) != 40 || ws["ready"] != true {
		t.Fatalf("wait_stop %v", ws)
	}
	sc := r.ok("screen", map[string]any{"png": "build/shot.png"})
	text := ""
	for _, l := range sc["lines"].([]any) {
		text += l.(string) + "\n"
	}
	if !strings.Contains(text, "GOT ABC") || !strings.Contains(text, "READY.") || sc["address"] != "$0400" {
		t.Fatalf("screen\n%s%v", text, sc)
	}
	if sc["source"] != "memory" || !strings.Contains(sc["note"].(string), "raster splits") {
		t.Fatalf("stopped picture source %v note %v", sc["source"], sc["note"])
	}
	if st, err := os.Stat(filepath.Join(r.root, "build", "shot.png")); err != nil || st.Size() < 100 {
		t.Fatalf("png %v", err)
	}
	// stopped at READY: the picture is drawn from memory, full display size
	if f, err := os.Open(filepath.Join(r.root, "build", "shot.png")); err != nil {
		t.Fatal(err)
	} else {
		img, err := png.Decode(f)
		f.Close()
		if err != nil || img.Bounds().Dx() != 384 || img.Bounds().Dy() != 272 {
			t.Fatalf("stopped png %v %v", err, img.Bounds())
		}
	}
	if s := r.ok("stop", nil); s["stopped"] != true {
		t.Fatalf("stop %v", s)
	}
	gt := r.ok("game_test", map[string]any{"target": "game"})
	rows := gt["tests"].([]any)
	if gt["failed"].(float64) != 1 || len(rows) != 1 {
		t.Fatalf("game_test %v", gt)
	}
	f := rows[0].(map[string]any)["failures"].([]any)
	if len(f) != 1 || f[0].(map[string]any)["frame"].(float64) != 6 {
		t.Fatalf("failures %v", rows[0])
	}
}

// A test file's own target is built and used, labels name memory, comparisons
// and pokes work.
func TestRealGameTestTargetLabelsPoke(t *testing.T) {
	r := realRig(t, map[string]string{
		"pagezero.toml": realToml,
		"src/a.bas":     "10 goto 10\n",
		"src/game.asm":  realGame + "counter !byte 5,0\n",
		"tests/walk.gametest.toml": "target = \"game\"\n" +
			"[[assert]]\nframe = 3\nmem = \"counter\"\nsize = 2\neq = \"5\"\n" +
			"[[poke]]\nframe = 4\nmem = \"counter\"\nbytes = [9, 1]\n" +
			"[[assert]]\nframe = 4\nmem = \"counter\"\nsize = 2\nbetween = [260, 270]\n" +
			"[[assert]]\nframe = 4\nmem = \"counter\"\nge = 9\n" +
			"[[read]]\nframe = 4\nmem = \"counter\"\nlength = 2\n" +
			"[[assert]]\nframe = 5\nmem = \"counter\"\nsize = 2\nle = 100\n",
	})
	gt := r.ok("game_test", nil)
	rows := gt["tests"].([]any)
	if len(rows) != 1 || gt["passed"].(float64) != 0 {
		t.Fatalf("game_test %v", gt)
	}
	row := rows[0].(map[string]any)
	f, _ := row["failures"].([]any)
	if len(f) != 1 || f[0].(map[string]any)["frame"].(float64) != 5 || !strings.Contains(f[0].(map[string]any)["what"].(string), "counter") ||
		!strings.Contains(f[0].(map[string]any)["got"].(string), "265") || row["asserts"].(float64) != 4 {
		t.Fatalf("row %v", row)
	}
	rd, _ := row["reads"].([]any)
	if len(rd) != 1 || rd[0].(map[string]any)["hex"] != "$09 $01" || rd[0].(map[string]any)["word"].(float64) != 265 {
		t.Fatalf("reads %v", row["reads"])
	}
}

// The screen assertion reads the screen where $DD00 and $D018 put it.
func TestRealGameTestMovedScreen(t *testing.T) {
	r := realRig(t, map[string]string{
		"pagezero.toml": realToml,
		"src/a.bas":     "10 goto 10\n",
		"src/game.asm": realGame[:strings.Index(realGame, "        lda #1")] +
			"        lda $dd00\n        and #$fc\n        ora #2\n        sta $dd00\n" +
			"        lda #$40\n        sta $d018\n        lda #8\n        sta $5000\n        lda #9\n        sta $5001\n" +
			"loop    jmp loop\n",
		"tests/moved.gametest.toml": "target = \"game\"\n[[assert]]\nframe = 5\nscreen = \"hi\"\n",
	})
	gt := r.ok("game_test", nil)
	if gt["passed"].(float64) != 1 || gt["failed"].(float64) != 0 {
		t.Fatalf("game_test %v", gt)
	}
}

// A pure BASIC program (no SYS line) is a game test target: it is loaded as
// LOAD does and started with RUN, as in the IDE.
func TestRealGameTestPureBasic(t *testing.T) {
	r := realRig(t, map[string]string{
		"pagezero.toml": realToml,
		"src/a.bas":     "10 poke 2,7\n20 print \"hi there\"\n30 goto 30\n",
		"src/game.asm":  realGame,
		"tests/basic.gametest.toml": "[[assert]]\nframe = 120\nmem = \"$02\"\neq = \"7\"\n" +
			"[[assert]]\nframe = 120\nscreen = \"hi there\"\n",
		"tests/forced.gametest.toml": "entry = \"basic\"\n[[assert]]\nframe = 120\nscreen = \"hi there\"\n",
	})
	gt := r.ok("game_test", map[string]any{"target": "main"})
	if gt["passed"].(float64) != 2 || gt["failed"].(float64) != 0 {
		t.Fatalf("game_test %v", gt)
	}
}

// Right after run, wait_for_screen does not match the boot screen (the
// BASIC banner has READY.): it matches once the program has started, and the
// graphics characters show as look-alikes.
func TestRealWaitForScreenAfterBoot(t *testing.T) {
	r := realRig(t, map[string]string{
		"pagezero.toml": realToml,
		"src/a.bas":     "10 print chr$(147);\"hello\";chr$(13);chr$(192);chr$(221);chr$(123)\n20 goto 20\n",
		"src/game.asm":  realGame,
	})
	if run := r.ok("run", nil); run["started"] != true {
		t.Fatalf("run %v", run)
	}
	// run returns once the program has started (RUN taken), so the banner may
	// still be on the screen here; the program's own output is what to wait for.
	got := r.ok("wait_for_screen", map[string]any{"text": "hello", "timeout_seconds": 30})
	if got["found"] != true {
		t.Fatalf("hello %v", got)
	}
	sc := r.ok("screen", nil)
	if l := sc["lines"].([]any)[1].(string); !strings.HasPrefix(l, "─│") {
		t.Fatalf("graphics %q", l)
	}
	if got := r.ok("wait_for_screen", map[string]any{"text": "─│", "timeout_seconds": 5}); got["found"] != true {
		t.Fatalf("unicode text %v", got)
	}
	sc = r.ok("screen", map[string]any{"graphics": "shade"})
	if l := sc["lines"].([]any)[1].(string); !strings.HasPrefix(l, "▒▒") {
		t.Fatalf("shade %q", l)
	}
}

// write_memory against a real VICE: a running program is poked and goes on,
// and the bytes come back.
func TestRealWriteMemory(t *testing.T) {
	r := realRig(t, map[string]string{
		"pagezero.toml": realToml,
		"src/a.bas":     "10 print \"hello\"\n20 goto 20\n",
		"src/game.asm":  realGame,
	})
	if run := r.ok("run", nil); run["started"] != true {
		t.Fatalf("run %v", run)
	}
	if got := r.ok("wait_for_screen", map[string]any{"text": "hello", "timeout_seconds": 60}); got["found"] != true {
		t.Fatalf("hello %v", got)
	}
	got := r.ok("write_memory", map[string]any{"address": "$C000", "bytes": "12 34 56"})
	if got["hex"] != "123456" || got["matches"] != true {
		t.Fatalf("write_memory %v", got)
	}
	// the program still runs: a second write works, and pause then reads it
	r.ok("write_memory", map[string]any{"address": 0xC001, "bytes": "ab"})
	r.ok("pause", nil)
	mem := r.ok("read_memory", map[string]any{"address": "$C000", "length": 3})
	if mem["hex"] != "12ab56" {
		t.Fatalf("read_memory %v", mem)
	}
	r.ok("stop", nil)
}

// basic_heap stack part against a real VICE: the FOR and GOSUB frames of a
// program parked inside two loops and a GOSUB, and the mark.
func TestRealBasicHeapStack(t *testing.T) {
	r := realRig(t, map[string]string{
		"pagezero.toml": realToml,
		"src/a.bas":     "10 for i=1 to 5\n20 for j=5 to 1 step -1\n30 gosub 100\n40 next j\n50 next i\n60 end\n100 poke 49152,peek(49152)+1:goto 100\n",
		"src/game.asm":  realGame,
	})
	if run := r.ok("run", nil); run["started"] != true {
		t.Fatalf("run %v", run)
	}
	time.Sleep(3 * time.Second)
	r.ok("pause", nil)
	out := r.ok("basic_heap", map[string]any{"mark": true})
	st, _ := out["stack"].(map[string]any)
	if st == nil || st["frames_found"] != true || st["for_frames"] != 2.0 || st["gosub_frames"] != 1.0 {
		t.Fatalf("stack %v", out["stack"])
	}
	fr := st["frames"].([]any)
	if len(fr) != 3 || fr[2].(map[string]any)["variable"] != "I" || fr[1].(map[string]any)["variable"] != "J" || fr[0].(map[string]any)["line"] != 30.0 {
		t.Fatalf("frames %v", fr)
	}
	r.ok("resume", nil)
	time.Sleep(time.Second)
	r.ok("pause", nil)
	out = r.ok("basic_heap", nil)
	st, _ = out["stack"].(map[string]any)
	if st["low_water"] == nil {
		t.Fatalf("low water %v", st)
	}
	r.ok("stop", nil)
}
