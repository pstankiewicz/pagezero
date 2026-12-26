package mcp

import (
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
