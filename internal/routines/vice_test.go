package routines

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
	"pagezero/internal/zpasm"
)

// Opt-in tests against a real VICE (PAGEZERO_VICE_TESTS=1, x64sc on PATH;
// sound on the dummy device, the monitor on 127.0.0.1). Each routine gets a
// tiny demo program: a BASIC stub, a jump to the demo, the routine in ACME
// syntax and the demo code. The demo leaves its results in RAM at $C100 and
// up, and the test reads them with the monitor, while the program runs.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/routines -run VICE -v

// demoPrelude is the code every demo shares: the frame wait (a line where
// nothing else happens), after the BASIC stub and a jump to the demo.
const demoPrelude = `
* = $0801
!byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
        jmp demo_start
`

const demoFrame = `
dm_frame
        lda $d012
        cmp #$80
        bne dm_frame
dm_f2   lda $d012
        cmp #$80
        beq dm_f2
        rts
`

// demoIRQOff is how the demos that read CIA 1 stop the KERNAL's interrupt:
// it would write $DC00 and $DC01 itself.
const demoIRQOff = `
        sei
        lda #$7f
        sta $dc0d
        lda $dc0d
`

type demo struct {
	t    *testing.T
	s    *vice.Session
	c    *binmon.Client
	labs map[string]int
}

func viceExe(t *testing.T) string {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, _ = filepath.Abs(exe)
	return exe
}

// startDemo assembles the demo of routine id (main is the code after the
// label demo_start) and runs it in VICE. The session is stopped when the test
// ends, whatever happens.
func startDemo(t *testing.T, id, main string) *demo {
	return startDemoSound(t, id, main, "dummy", nil)
}

// startDemoSound is startDemo with another sound device. The "dummy" device
// does not clock the SID, so reads of voice 3's oscillator stay the same;
// the SID demo uses the "wav" device writing into a temporary folder, which
// is as silent.
func startDemoSound(t *testing.T, id, main, dev string, extra []string) *demo {
	exe := viceExe(t)
	r, ok := Get(id)
	if !ok {
		t.Fatalf("no routine %s", id)
	}
	src := demoPrelude + Source(r, ACME, r.ZPDefault) + demoFrame + "demo_start\n" + main
	res := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "demo.asm", Files: zpasm.MapSource{"demo.asm": src}})
	if !res.OK() {
		t.Fatalf("demo of %s: %+v", id, res.Diagnostics)
	}
	prg := filepath.Join(t.TempDir(), id+".prg")
	if err := os.WriteFile(prg, res.PRG(), 0o644); err != nil {
		t.Fatal(err)
	}
	labs := map[string]int{}
	for _, l := range res.Labels {
		labs[l.Name] = int(l.Value)
	}
	cfg := vice.Config{Exe: exe, SoundDevice: dev, StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second, WorkDir: t.TempDir(), ExtraArgs: extra}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{Path: prg})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Stop() })
	time.Sleep(5 * time.Second)
	return &demo{t: t, s: s, c: s.Client(), labs: labs}
}

func (d *demo) get(addr, n int) []byte {
	d.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	b, err := d.c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: uint16(addr), End: uint16(addr + n - 1)})
	_ = d.c.Resume(ctx) // a monitor command stops the machine until it is resumed
	if err != nil {
		d.t.Fatal(err)
	}
	return b
}

func (d *demo) set(addr int, b ...byte) {
	d.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	err := d.c.MemorySet(ctx, binmon.MemMain, 0, uint16(addr), b, true)
	_ = d.c.Resume(ctx)
	if err != nil {
		d.t.Fatal(err)
	}
}

func (d *demo) want(addr int, want ...byte) {
	d.t.Helper()
	if got := d.get(addr, len(want)); string(got) != string(want) {
		d.t.Fatalf("$%04X: % X, want % X", addr, got, want)
	}
}

func rasterDemo(setup, handler string) string {
	return fmt.Sprintf(`
        lda #0
        sta $c100
        sta $c101
        sta $c102
%s
        jmp *
%s
`, setup, handler)
}

func TestRasterIRQInVICE(t *testing.T) {
	cases := []struct {
		name, setup, handler string
		line                 int
		high                 byte
	}{
		{"KERNAL on, line 100", "lda #<dm_h\n ldx #>dm_h\n ldy #100\n clc\n jsr irq_set_k",
			"dm_h lda $d012\n sta $c101\n lda $d011\n and #$80\n sta $c102\n inc $c100\n lda #1\n sta $d019\n jmp $ea81", 100, 0},
		{"KERNAL off, line 150", "lda #<dm_h\n ldx #>dm_h\n ldy #150\n clc\n jsr irq_set_ram",
			"dm_h pha\n txa\n pha\n tya\n pha\n lda $d012\n sta $c101\n lda $d011\n and #$80\n sta $c102\n inc $c100\n lda #1\n sta $d019\n pla\n tay\n pla\n tax\n pla\n rti", 150, 0},
		{"KERNAL on, line 260 (bit 8)", "lda #<dm_h\n ldx #>dm_h\n ldy #4\n sec\n jsr irq_set_k",
			"dm_h lda $d012\n sta $c101\n lda $d011\n and #$80\n sta $c102\n inc $c100\n lda #1\n sta $d019\n jmp $ea81", 4, 0x80},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := startDemo(t, "rasterirq", rasterDemo(tc.setup, tc.handler))
			a := d.get(0xc100, 1)[0]
			time.Sleep(time.Second)
			b := d.get(0xc100, 3)
			if diff := int(b[0] - a); diff < 30 || diff > 70 {
				t.Fatalf("the handler ran %d times in a second, want about 50", diff)
			}
			if line := int(b[1]); line < tc.line || line > tc.line+3 {
				t.Fatalf("the handler started at line %d, want %d to %d", line, tc.line, tc.line+3)
			}
			if b[2] != tc.high {
				t.Fatalf("$D011 bit 7 in the handler is $%02X, want $%02X", b[2], tc.high)
			}
		})
	}
}

func TestScrollInVICE(t *testing.T) {
	// Sixteen pixel steps, one per frame, log the fine scroll after each.
	d := startDemo(t, "hscroll", demoIRQOff+`
        ldx #0
dm_fill txa
        clc
        adc #1
        sta SCR_ROW,x
        inx
        cpx #40
        bne dm_fill
        lda #$2a
        sta scr_next
        jsr scr_init
        ldy #0
dm_loop jsr dm_frame
        jsr scr_step
        lda $d016
        and #7
        sta $c100,y
        iny
        cpy #16
        bne dm_loop
        lda #1
        sta $c120
        jmp *
`)
	d.want(0xc120, 1)
	d.want(0xc100, 6, 5, 4, 3, 2, 1, 0, 7, 6, 5, 4, 3, 2, 1, 0, 7)
	row := d.labs["SCR_ROW"]
	want := make([]byte, 40)
	for i := range want {
		switch {
		case i < 38:
			want[i] = byte(i + 3) // two cells shifted left
		default:
			want[i] = 0x2a
		}
	}
	d.want(row, want...)
	if d.get(0xd016, 1)[0]&8 != 0 {
		t.Error("the 38 column bit is not clear")
	}
}

func TestHUDInVICE(t *testing.T) {
	d := startDemo(t, "hudprint", demoIRQOff+`
        ldx #5
        ldy #15
        jsr hud_at
        lda #<dm_msg
        ldx #>dm_msg
        ldy #7
        jsr hud_print
        ldx #39
        ldy #24
        jsr hud_at
        lda #<dm_msg
        ldx #>dm_msg
        ldy #2
        jsr hud_print
        jmp *
dm_msg  !byte $13,$03,$0f,$12,$05,$ff
`)
	d.want(0x0400+15*40+5, 0x13, 0x03, 0x0f, 0x12, 0x05)
	// Colour RAM has 4 bits; the monitor shows the upper nibble as it is on the bus.
	for i, v := range d.get(0xd800+15*40+5, 5) {
		if v&0x0f != 7 {
			t.Fatalf("colour cell %d is $%02X, want 7", i, v)
		}
	}
	d.want(0x0400+24*40+39, 0x13)
	if v := d.get(0xd800+24*40+39, 1)[0]; v&0x0f != 2 {
		t.Fatalf("last colour cell is $%02X, want 2", v)
	}
}

func TestRandomInVICE(t *testing.T) {
	wav := filepath.Join(t.TempDir(), "silent.wav")
	d := startDemoSound(t, "random", demoIRQOff+`
        lda #1
        jsr rnd_seed
        ldy #0
dm_a    jsr rnd8
        sta $c100,y
        iny
        cpy #8
        bne dm_a
        lda #1
        jsr rnd_seed
        ldy #0
dm_b    lda #10
        jsr rnd_below
        sta $c110,y
        iny
        cpy #32
        bne dm_b
        jsr rnd_sid_init
        ldy #0
dm_c    jsr rnd_sid
        sta $c140,y
        ldx #40
dm_w    dex
        bne dm_w
        iny
        cpy #32
        bne dm_c
        lda #1
        sta $c1f0
        jmp *
`, "wav", []string{"-soundarg", wav})
	d.want(0xc1f0, 1)
	var st byte = 1
	var want []byte
	for i := 0; i < 8; i++ {
		c := st&1 != 0
		st >>= 1
		if c {
			st ^= 0xb8
		}
		want = append(want, st)
	}
	d.want(0xc100, want...)
	for i, v := range d.get(0xc110, 32) {
		if v >= 10 {
			t.Fatalf("rnd_below(10) draw %d gave %d", i, v)
		}
	}
	seen := map[byte]bool{}
	for _, v := range d.get(0xc140, 32) {
		seen[v] = true
	}
	if len(seen) < 8 {
		t.Fatalf("the SID noise gave only %d different values in 32 reads: % X", len(seen), d.get(0xc140, 32))
	}
}

func TestJoystickInVICE(t *testing.T) {
	d := startDemo(t, "joystick", demoIRQOff+`
        lda #$ff
        sta $dc02
        sta $dc00
        jsr joy_init
        lda #0
        sta $c100
        sta $c101
dm_loop jsr dm_frame
        jsr joy_read2
        sta $c101
        lda joy_new
        and #JOY_FIRE
        beq dm_loop
        inc $c100
        jmp dm_loop
`)
	pause := func() { time.Sleep(400 * time.Millisecond) }
	d.set(0xdc00, 0xff)
	pause()
	d.want(0xc100, 0, 0)
	d.set(0xdc00, 0xee) // up and fire
	pause()
	d.want(0xc100, 1, 0x11)
	pause() // fire held: no new press
	d.want(0xc100, 1, 0x11)
	d.set(0xdc00, 0xff)
	pause()
	d.want(0xc100, 1, 0)
	d.set(0xdc00, 0xf7) // right
	pause()
	d.want(0xc100, 1, 0x08)
	d.set(0xdc00, 0xef) // fire again
	pause()
	d.want(0xc100, 2, 0x10)
}

func TestKeyboardScanInVICE(t *testing.T) {
	// The matrix cannot be pressed from here, so port B is made an output:
	// then $DC01 reads back what the test writes, for every column. This
	// proves the scan loop and the key lookup on the real CIA, not the
	// wiring of the keys.
	d := startDemo(t, "keyboard", demoIRQOff+`
        lda #$ff
        sta $dc02
        sta $dc03
        sta $dc01
dm_loop jsr dm_frame
        jsr keys_scan
        ldx #KEY_SPACE
        jsr keys_down
        sta $c100
        ldx #KEY_W
        jsr keys_down
        sta $c101
        jmp dm_loop
`)
	pause := func() { time.Sleep(400 * time.Millisecond) }
	d.set(0xdc01, 0xff)
	pause()
	d.want(0xc100, 0, 0)
	d.want(d.labs["keys_zp"], 0, 0, 0, 0, 0, 0, 0, 0)
	d.set(0xdc01, 0xef) // row 4 in every column: SPACE is column 7, row 4
	pause()
	d.want(d.labs["keys_zp"], 0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x10)
	d.want(0xc100, 0x10, 0)
	d.set(0xdc01, 0xfd) // row 1: W is column 1, row 1
	pause()
	d.want(0xc100, 0, 0x02)
}

func TestSpriteMoveInVICE(t *testing.T) {
	d := startDemo(t, "spritemove", demoIRQOff+`
        lda #$20
        sta $d010          ; sprite 5's bit must survive
        lda #254
        sta spr_xl
        lda #0
        sta spr_xh
        sta $c130          ; the step number (spr_place changes Y)
        lda #100
        sta spr_y
dm_loop ldx #3
        jsr spr_place
        ldy $c130
        lda $d006
        sta $c100,y
        lda $d010
        sta $c110,y
        lda $d007
        sta $c120,y
        inc $c130
        lda $c130
        cmp #6
        beq dm_done
        lda #1
        ldy $c130
        cpy #4
        bne dm_s
        lda #$fd           ; -3
dm_s    jsr spr_addx
        jmp dm_loop
dm_done jmp *
`)
	d.want(0xc100, 254, 255, 0, 1, 254, 255)
	d.want(0xc110, 0x20, 0x20, 0x28, 0x28, 0x20, 0x20)
	d.want(0xc120, 100, 100, 100, 100, 100, 100)
}

func TestCollisionInVICE(t *testing.T) {
	d := startDemo(t, "collision", demoIRQOff+`
        ldx #62
        lda #$ff
dm_d    sta $0340,x
        dex
        bpl dm_d
        lda #13
        sta $07f8
        sta $07f9
        sta $07fa
        lda #$a0
        sta $0400+40*10+10     ; a solid character
        lda #1
        sta $d800+40*10+10
        lda #100
        sta $d000              ; sprite 0 and 1 overlap
        sta $d001
        lda #105
        sta $d002
        sta $d003
        lda #104               ; sprite 2 sits on the character
        sta $d004
        lda #130
        sta $d005
        lda #7
        sta $d015
        lda #0
        sta $c100
        sta $c101
        ldx #0
dm_loop jsr dm_frame
        jsr col_read
        lda col_ss
        ora $c100
        sta $c100
        lda col_sb
        ora $c101
        sta $c101
        inx
        cpx #20
        bne dm_loop
        ldx #0
        jsr col_check
        sta $c102
        ldx #2
        jsr col_check
        sta $c103
        ldx #5
        jsr col_check
        sta $c104
        jmp *
`)
	d.want(0xc100, 0x03, 0x04)
	d.want(0xc102, 1, 2, 0) // sprite 0: sprite hit; sprite 2: background; sprite 5: none
}

func TestScoreInVICE(t *testing.T) {
	d := startDemo(t, "score", demoIRQOff+`
        jsr score_clear
        lda #$25
        jsr score_add
        lda #$05
        jsr score_add100
        lda #$99
        jsr score_add
        lda #$10
        jsr score_add100
        php
        pla
        sta $c100
        jsr score_print
        jmp *
`)
	d.want(0x0400+34, 0x30, 0x30, 0x31, 0x36, 0x32, 0x34) // 001624
	if f := d.get(0xc100, 1)[0]; f&0x08 != 0 || f&0x04 == 0 {
		t.Fatalf("flags after the adds are $%02X: decimal must be off, interrupt as before", f)
	}
}

func TestMouseInVICE(t *testing.T) {
	viceExe(t)
	t.Skip("VICE emulates the 1351 from the host mouse only; the binary monitor cannot move it, and the SID POT registers are read-only for the monitor")
}
