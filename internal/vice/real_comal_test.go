package vice

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/guest"
	"pagezero/internal/lang/comal"
	"pagezero/internal/vice/binmon"
)

// A COMAL 80 program runs inside the emulator: the cartridge is the
// interpreter, the built disk is unit 8, and enter "MAIN" and run are typed
// once the banner shows. Needs a real VICE (PAGEZERO_VICE_TESTS=1, see
// real_test.go) and the user's own copy of the commercial cartridge:
//
//	PAGEZERO_COMAL=/path/to/comal80.crt
//
// It is skipped when the variable is not set; the cartridge is never part of
// the repository. The test was written from the manual, without a cartridge
// at hand: if it fails, the screen is logged to see what COMAL answered.
func TestRealVICEComal(t *testing.T) {
	crt := os.Getenv("PAGEZERO_COMAL")
	if crt == "" {
		t.Skip("PAGEZERO_COMAL is not set")
	}
	cfg := realConfig(t)
	cfg.Cartridge = Cartridge{Path: crt}
	src := guest.Source{Path: "main.cml", Data: []byte("// sets the border to green\nPOKE 53280,5\n")}
	img, run, probs := guest.BuildDisk(comal.Guest, "test", []guest.Source{src}, "")
	if len(probs) > 0 {
		t.Fatal(probs)
	}
	if run.Keys != "enter \"MAIN\"\nrun\n" {
		t.Fatalf("keys %q", run.Keys)
	}
	d64 := filepath.Join(t.TempDir(), "test.d64")
	if err := os.WriteFile(d64, img, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg.Disk8 = d64
	cfg.Warp = os.Getenv("PAGEZERO_SLOW_BOOT") == "" // the fast boot of the IDE
	began := time.Now()
	s, err := Launch(context.Background(), cfg, Program{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	seen, err := s.TypeWhenReady(ctx, run.Ready, run.Keys, 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("banner seen: %v", seen)
	if cfg.Warp {
		if err := SetWarp(ctx, s.Client(), false); err != nil {
			t.Fatal(err)
		}
		_ = s.Client().Resume(ctx)
	}
	t.Logf("banner and keys typed after %v (fast boot %v)", time.Since(began).Round(time.Millisecond), cfg.Warp)
	for {
		v, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0xD020, End: 0xD020})
		_ = s.Client().Resume(ctx)
		if err == nil && v[0]&0x0F == 5 {
			t.Logf("border green after %v", time.Since(began).Round(time.Millisecond))
			return
		}
		select {
		case <-ctx.Done():
			mem, _ := s.Client().MemoryGet(context.Background(), binmon.MemoryRange{Space: binmon.MemMain, Start: screenStart, End: screenStart + screenSize - 1})
			t.Fatalf("the border never turned green (banner seen %v); screen:\n%s", seen, ScreenText(mem))
		case <-time.After(300 * time.Millisecond):
		}
	}
}
