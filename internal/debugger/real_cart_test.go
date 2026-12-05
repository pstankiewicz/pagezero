package debugger

// BASIC debugging when a cartridge hides the BASIC ROM. A test cartridge is
// built here, at run time, from the BASIC ROM of the user's VICE install (it
// is never stored in the repository). The cartridge is 16 KiB like Simons'
// BASIC: ROML at $8000 holds a start-up routine and ROMH at $A000 is the BASIC
// ROM with the code that stores CURLIN moved into ROML, so the address $A7D8 of
// the BASIC V2 hook is never run, and the vector IGONE ($0308) points into
// ROML. Only the generic hooks (Options.BasicByCurLin) can stop in such a
// program.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/debugger/ -run RealCart -v

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/vice"
)

// basicROM finds the BASIC ROM of the VICE install, or skips the test.
func basicROM(t *testing.T, exe string) []byte {
	t.Helper()
	var dirs []string
	if d := os.Getenv("PAGEZERO_VICE_DATA"); d != "" {
		dirs = append(dirs, d)
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		dirs = append(dirs, filepath.Join(filepath.Dir(real), "..", "share", "vice", "C64"))
	}
	dirs = append(dirs, "/opt/homebrew/share/vice/C64", "/usr/local/share/vice/C64", "/usr/share/vice/C64", "/usr/lib/vice/C64")
	for _, d := range dirs {
		if b, err := os.ReadFile(filepath.Join(d, "basic-901226-01.bin")); err == nil && len(b) == 0x2000 {
			return b
		}
	}
	t.Skip("the BASIC ROM of the VICE install was not found (set PAGEZERO_VICE_DATA to its C64 folder)")
	return nil
}

// testCartridge returns a .crt file of the cartridge described above.
func testCartridge(t *testing.T, rom []byte) string {
	t.Helper()
	// $A7D6: STA $3A / TYA, then the rest of NEWSTT up to JMP ($0308).
	orig := []byte{0x85, 0x3A, 0x98, 0x65, 0x7A, 0x85, 0x7A, 0x90, 0x02, 0xE6, 0x7B, 0x6C, 0x08, 0x03}
	if !bytes.Equal(rom[0x07D6:0x07D6+len(orig)], orig) {
		t.Skip("this BASIC ROM is not the one the test cartridge is made for")
	}
	romh := append([]byte(nil), rom...)
	copy(romh[0x07D6:], []byte{0x4C, 0x00, 0x82}) // JMP $8200

	roml := make([]byte, 0x2000)
	copy(roml[0:], []byte{0x10, 0x80, 0x10, 0x80, 0xC3, 0xC2, 0xCD, 0x38, 0x30}) // cold, warm start, CBM80
	code := []byte{
		0x20, 0xA3, 0xFD, // JSR $FDA3  IOINIT
		0x20, 0x50, 0xFD, // JSR $FD50  RAMTAS
		0x20, 0x15, 0xFD, // JSR $FD15  RESTOR
		0x20, 0x5B, 0xFF, // JSR $FF5B  CINT
		0x58,             // CLI
		0x20, 0x53, 0xE4, // JSR $E453  vectors
		0x20, 0xBF, 0xE3, // JSR $E3BF  BASIC RAM
		0xA9, 0x00, 0x8D, 0x08, 0x03, // IGONE low  = $00
		0xA9, 0x81, 0x8D, 0x09, 0x03, // IGONE high = $81
		0x20, 0x22, 0xE4, // JSR $E422  banner
		0xA2, 0xFB, 0x9A, // LDX #$FB, TXS
		0x4C, 0x86, 0xE3, // JMP $E386  READY
	}
	copy(roml[0x10:], code)
	copy(roml[0x100:], []byte{0x4C, 0xE4, 0xA7}) // IGONE: JMP $A7E4, the ROM's own routine
	copy(roml[0x200:], orig)                     // the moved code

	var crt bytes.Buffer
	hdr := make([]byte, 0x40)
	copy(hdr, "C64 CARTRIDGE   ")
	binary.BigEndian.PutUint32(hdr[0x10:], 0x40)
	binary.BigEndian.PutUint16(hdr[0x14:], 0x0100)
	copy(hdr[0x20:], "PAGEZERO TEST")
	crt.Write(hdr) // type 0, EXROM 0, GAME 0: 16 KiB
	// one chip of 16 KiB at $8000: ROML and ROMH
	p := make([]byte, 0x10)
	copy(p, "CHIP")
	binary.BigEndian.PutUint32(p[4:], 0x10+0x4000)
	binary.BigEndian.PutUint16(p[12:], 0x8000)
	binary.BigEndian.PutUint16(p[14:], 0x4000)
	crt.Write(p)
	crt.Write(roml)
	crt.Write(romh)
	path := filepath.Join(t.TempDir(), "test.crt")
	if err := os.WriteFile(path, crt.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func startRealCart(t *testing.T, opt Options) *realEnv {
	t.Helper()
	cfg := realConfig(t)
	cfg.Cartridge = vice.Cartridge{Path: testCartridge(t, basicROM(t, cfg.Exe))}
	vs, err := vice.Launch(context.Background(), cfg, vice.Program{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	dbg, err := Attach(ctx, vs.Client(), opt)
	if err != nil {
		vs.Stop()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		dbg.Close()
		if err := vs.Stop(); err != nil {
			t.Errorf("stop: %v", err)
		}
	})
	return &realEnv{t: t, vice: vs, dbg: dbg}
}

func cartProgram(t *testing.T) string {
	const (
		tokEq    = 0xB2
		tokDiv   = 0xAD
		tokGoto  = 0x89
		tokPrint = 0x99
	)
	prg := basicPRG(
		basicLine{10, []byte{'A', tokEq, '1'}},
		basicLine{20, []byte{'B', tokEq, '2'}},
		basicLine{30, []byte{'C', tokEq, '1', tokDiv, '0'}},
		basicLine{40, []byte{tokGoto, '4', '0'}},
	)
	path := filepath.Join(t.TempDir(), "basic.prg")
	if err := os.WriteFile(path, prg, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRealCartBasicByCurLin(t *testing.T) {
	e := startRealCart(t, Options{BasicByCurLin: true})
	ctx := e.ctx()
	path := cartProgram(t)
	e.must(e.dbg.StopOnBasicError(ctx, true))
	bp, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Basic: true, BasicLine: 20})
	e.must(err)
	e.must(e.dbg.Autostart(ctx, path, AutostartOptions{}))
	st, err := e.dbg.WaitStopped(ctx)
	e.must(err)
	if st.Reason != ReasonBreakpoint || st.BasicLine != 20 || len(st.Points) != 1 || st.Points[0] != bp.ID {
		t.Fatalf("%+v", st)
	}
	// Run to the start of the next BASIC line.
	e.must(e.dbg.BasicStep(ctx))
	st, err = e.dbg.WaitStopped(ctx)
	e.must(err)
	if st.Reason != ReasonBasicLine || st.BasicLine != 30 {
		t.Fatalf("%+v", st)
	}
	// ?DIVISION BY ZERO ERROR in line 30.
	e.must(e.dbg.Continue(ctx))
	st, err = e.dbg.WaitStopped(ctx)
	e.must(err)
	if st.Reason != ReasonBasicError || st.BasicError != 20 || st.BasicLine != 30 {
		t.Fatalf("%+v", st)
	}
}

// The premise: with the BASIC V2 hook addresses the same program never
// stops, as the cartridge does not run the code at $A7D8.
func TestRealCartHidesTheRomHook(t *testing.T) {
	e := startRealCart(t, Options{})
	ctx := e.ctx()
	path := cartProgram(t)
	if _, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Basic: true, BasicLine: 20}); err != nil {
		t.Fatal(err)
	}
	e.must(e.dbg.Autostart(ctx, path, AutostartOptions{}))
	wctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if st, err := e.dbg.WaitStopped(wctx); err == nil {
		t.Fatalf("stopped although the hook is hidden: %+v", st)
	}
}

// With the plain ROM the generic hooks find the same lines.
func TestRealBasicByCurLinPlainROM(t *testing.T) {
	e := startReal(t, Options{BasicByCurLin: true})
	ctx := e.ctx()
	path := cartProgram(t)
	e.must(e.dbg.StopOnBasicError(ctx, true))
	_, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Basic: true, BasicLine: 20})
	e.must(err)
	e.must(e.dbg.Autostart(ctx, path, AutostartOptions{}))
	st, err := e.dbg.WaitStopped(ctx)
	e.must(err)
	if st.Reason != ReasonBreakpoint || st.BasicLine != 20 {
		t.Fatalf("%+v", st)
	}
	e.must(e.dbg.BasicStep(ctx))
	st, err = e.dbg.WaitStopped(ctx)
	e.must(err)
	if st.Reason != ReasonBasicLine || st.BasicLine != 30 {
		t.Fatalf("%+v", st)
	}
	e.must(e.dbg.Continue(ctx))
	st, err = e.dbg.WaitStopped(ctx)
	e.must(err)
	if st.Reason != ReasonBasicError || st.BasicError != 20 || st.BasicLine != 30 {
		t.Fatalf("%+v", st)
	}
}
