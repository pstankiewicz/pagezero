package mcp

import (
	"testing"
	"time"
)

// An 8 KiB cartridge that sets the machine up like the KERNAL does, loads the
// directory of drive 8 ("$") and leaves the end address of the load at $C000
// (low) and $C001 (high), the carry of LOAD at $C002 (0 when a drive and a
// disk answered, 1 when not) and $A5 at $C003 when it is done.
const cartDiskROM = `* = $8000
        !word start, start
        !byte $c3, $c2, $cd, $38, $30
start   sei
        ldx #$ff
        txs
        cld
        jsr $fda3
        jsr $fd50
        jsr $fd15
        jsr $ff5b
        cli
        lda #1
        ldx #<name
        ldy #>name
        jsr $ffbd
        lda #1
        ldx #8
        ldy #0
        jsr $ffba
        lda #0
        ldx #$00
        ldy #$40
        jsr $ffd5
        lda #0
        rol
        sta $c002
        stx $c000
        sty $c001
        lda #$a5
        sta $c003
loop    jmp loop
name    !byte $24
`

func cartDiskFiles(key string) map[string]string {
	return map[string]string{
		"pagezero.toml": `name = "demo"
[[targets]]
name = "rom"
sources = ["src/rom.asm"]
[[targets]]
name = "cart"
language = "cart"
cart_type = "8k"
chips = [{ target = "rom" }]
` + key + `
[[targets]]
name = "hello"
sources = ["src/hello.asm"]
[[targets]]
name = "save"
output = "build/save.d64"
programs = [{ target = "hello", name = "hello" }]
`,
		"src/rom.asm":   cartDiskROM,
		"src/hello.asm": "* = $0801\n        rts\n",
		"tests/withdisk.gametest.toml": "[[assert]]\nframe = 500\nmem = \"$C002\"\neq = \"$00\"\n\n" +
			"[[assert]]\nframe = 500\nmem = \"$C001\"\nge = 64\n",
		"tests/nodisk.gametest.toml": "[[assert]]\nframe = 500\nmem = \"$C002\"\neq = \"$01\"\n",
	}
}

// loadResult runs the cartridge target and returns the carry the cartridge
// stored (0: the directory loaded, 1: no drive or no disk).
func loadResult(t *testing.T, r *rig, args map[string]any) int {
	t.Helper()
	args["target"] = "cart"
	if run := r.ok("run", args); run["started"] != true {
		t.Fatalf("run %v", run)
	}
	defer r.ok("stop", nil)
	for range 60 { // the cartridge stores the result when its load is over
		time.Sleep(500 * time.Millisecond)
		r.ok("pause", nil)
		mem := r.ok("read_memory", map[string]any{"address": "$C000", "length": 4})
		hex, _ := mem["hex"].(string)
		if len(hex) == 8 && hex[6:] == "a5" { // the cartridge is done
			if hex[4:6] == "00" {
				if hex[2:4] < "40" {
					t.Errorf("loaded to %s: not above $4000", hex)
				}
				return 0
			}
			return 1
		}
		r.ok("resume", nil)
	}
	t.Fatal("the cartridge never finished its load")
	return -1
}

// disk8 puts a disk in drive 8 of a cartridge run (the cartridge's LOAD of
// the directory works), and drive8 "none" takes the drive away.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/mcp/ -run RealCartDisk -v
func TestRealCartDiskRun(t *testing.T) {
	r := realRig(t, cartDiskFiles(""))
	if c := loadResult(t, r, map[string]any{"disk8": "save"}); c != 0 {
		t.Errorf("disk8 target: LOAD failed (carry %d)", c)
	}
	if c := loadResult(t, r, map[string]any{"drive8": "none"}); c != 1 {
		t.Errorf("drive8 none: LOAD worked (carry %d)", c)
	}
	// the same disk by its path (built by the first run)
	if c := loadResult(t, r, map[string]any{"disk8": `build\save.d64`}); c != 0 {
		t.Errorf("disk8 path: LOAD failed (carry %d)", c)
	}
}

// The target's disk8 and drive8 keys do the same.
func TestRealCartDiskKeys(t *testing.T) {
	r := realRig(t, cartDiskFiles(`disk8 = "save"`))
	if c := loadResult(t, r, map[string]any{}); c != 0 {
		t.Errorf("disk8 key: LOAD failed (carry %d)", c)
	}
	if c := loadResult(t, r, map[string]any{"drive8": "none"}); c != 1 {
		t.Errorf("drive8 none over the key: LOAD worked (carry %d)", c)
	}
	r2 := realRig(t, cartDiskFiles(`drive8 = "none"`))
	if c := loadResult(t, r2, map[string]any{}); c != 1 {
		t.Errorf("drive8 key: LOAD worked (carry %d)", c)
	}
}

// A game test of a cartridge target counts its frames from the reset and
// honours disk8 and drive8; each test file gets a fresh copy of the disk.
func TestRealCartGameTest(t *testing.T) {
	r := realRig(t, cartDiskFiles(`disk8 = "save"`))
	got := r.ok("game_test", map[string]any{"target": "cart", "pattern": "withdisk"})
	if got["passed"].(float64) != 1 || got["failed"].(float64) != 0 {
		t.Fatalf("with the disk: %v", got)
	}
	got = r.ok("game_test", map[string]any{"target": "cart", "pattern": "nodisk", "drive8": "none"})
	if got["passed"].(float64) != 1 || got["failed"].(float64) != 0 {
		t.Fatalf("no drive: %v", got)
	}
	// without the key and the arguments the cartridge finds no drive 8 disk
	// in the second project: the key is what supplies it
	r2 := realRig(t, cartDiskFiles(""))
	got = r2.ok("game_test", map[string]any{"target": "cart", "pattern": "withdisk"})
	if got["failed"].(float64) != 1 {
		t.Fatalf("no disk8 should fail the test: %v", got)
	}
}
