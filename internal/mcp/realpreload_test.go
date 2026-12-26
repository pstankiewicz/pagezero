package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const realPreloadToml = "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/a.bas\"]\npreload = [\"lib\"]\n" +
	"[[targets]]\nname = \"lib\"\nsources = [\"src/lib.asm\"]\n"

// A BASIC program that reads the machine code another part would load finds
// it at $C200 after the autostart's reset, with and without the debugger.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/mcp/ -run RealPreload -v
func TestRealPreloadAtRun(t *testing.T) {
	for _, debug := range []bool{true, false} {
		r := realRig(t, map[string]string{
			"pagezero.toml": realPreloadToml,
			"src/a.bas":     "10 print \"v=\";peek(49664)\n",
			"src/lib.asm":   "* = $c200\n!byte 77,78\n",
		})
		if run := r.ok("run", map[string]any{"target": "main", "debug": debug}); run["started"] != true {
			t.Fatalf("debug %v: run %v", debug, run)
		}
		got := r.ok("wait_for_screen", map[string]any{"text": "V= 77", "timeout_seconds": 60})
		if got["found"] != true {
			sc := r.ok("screen", nil)
			t.Fatalf("debug %v: %v %v", debug, got, strings.Join(toStrings(sc["lines"]), "\n"))
		}
		r.ok("stop", nil)
	}
}

// A game test of a target with a preload key sees the loaded bytes.
func TestRealPreloadGameTest(t *testing.T) {
	r := realRig(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nname = \"game\"\nsources = [\"src/game.asm\"]\npreload = [\"lib\"]\n" +
			"[[targets]]\nname = \"lib\"\nsources = [\"src/lib.asm\"]\n",
		"src/game.asm":            "* = $0801\n!byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00\n        lda $c200\n        sta $0400\nloop    jmp loop\n",
		"src/lib.asm":             "* = $c200\n!byte 77\n",
		"tests/one.gametest.toml": "[[assert]]\nframe = 5\nmem = \"$0400\"\neq = \"$4d\"\n",
	})
	got := r.ok("game_test", map[string]any{"target": "game"})
	if got["passed"].(float64) != 1 || got["failed"].(float64) != 0 {
		t.Fatalf("game_test %v", got)
	}
}

// Two plain runs in one emulator (the emulator is reused): the second run
// waits for its own load, not for what the first left in $2D/$2E, and still
// finds the preload (audit 74, P1).
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/mcp/ -run RealPreloadReused -v
func TestRealPreloadReusedEmulator(t *testing.T) {
	r := realRig(t, map[string]string{
		"pagezero.toml": realPreloadToml,
		"src/a.bas":     "10 print \"v=\";peek(49664)\n",
		"src/lib.asm":   "* = $c200\n!byte 77,78\n",
	})
	defer r.ok("stop", nil)
	for i, word := range []string{"v", "w"} {
		if i > 0 {
			// the same program length, so $2D/$2E hold the same end as before
			if err := os.WriteFile(filepath.Join(r.root, "src", "a.bas"), []byte("10 print \""+word+"=\";peek(49664)\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if run := r.ok("run", map[string]any{"target": "main", "debug": false}); run["started"] != true {
			t.Fatalf("run %d: %v", i+1, run)
		}
		got := r.ok("wait_for_screen", map[string]any{"text": strings.ToUpper(word) + "= 77", "timeout_seconds": 60})
		if got["found"] != true {
			sc := r.ok("screen", nil)
			t.Fatalf("run %d: %v %v", i+1, got, strings.Join(toStrings(sc["lines"]), "\n"))
		}
	}
}
