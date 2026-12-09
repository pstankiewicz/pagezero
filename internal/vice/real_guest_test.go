package vice

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/guest"
	"pagezero/internal/lang/forth"
	"pagezero/internal/vice/binmon"
)

// A durexForth program runs inside the emulator: the cartridge is the
// interpreter, the built disk is unit 8, and "include pzstart" is typed once
// the banner shows. Needs a real VICE (PAGEZERO_VICE_TESTS=1, see
// real_test.go) and the user's own copy of the cartridge:
//
//	PAGEZERO_DUREXFORTH=/path/to/durexforth-v5_0_0.crt
//
// It is skipped when the variable is not set; the cartridge is never part of
// the repository.
func TestRealVICEDurexForth(t *testing.T) {
	crt := os.Getenv("PAGEZERO_DUREXFORTH")
	if crt == "" {
		t.Skip("PAGEZERO_DUREXFORTH is not set")
	}
	cfg := realConfig(t)
	cfg.Cartridge = Cartridge{Path: crt}
	src := guest.Source{Path: "main.fs", Data: []byte("\\ sets the border to green\n: flash 5 $d020 c! ;\n")}
	img, run, probs := guest.BuildDisk(forth.Guest, "test", []guest.Source{src}, "flash")
	if len(probs) > 0 {
		t.Fatal(probs)
	}
	if run.Keys != "include PZSTART\n" {
		t.Fatalf("keys %q", run.Keys)
	}
	d64 := filepath.Join(t.TempDir(), "test.d64")
	if err := os.WriteFile(d64, img, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg.Disk8 = d64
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
	for {
		v, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0xD020, End: 0xD020})
		_ = s.Client().Resume(ctx)
		if err == nil && v[0]&0x0F == 5 {
			return
		}
		select {
		case <-ctx.Done():
			mem, _ := s.Client().MemoryGet(context.Background(), binmon.MemoryRange{Space: binmon.MemMain, Start: screenStart, End: screenStart + screenSize - 1})
			t.Logf("raw line 2: % x", mem[40:56])
			t.Fatalf("the border never turned green (banner seen %v); screen:\n%s", seen, ScreenText(mem))
		case <-time.After(300 * time.Millisecond):
		}
	}
}
