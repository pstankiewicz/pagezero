package vice

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/guest"
	"pagezero/internal/lang/pascal"
	"pagezero/internal/vice/binmon"
)

// An Oxford Pascal program runs inside the emulator: the Oxford Pascal disk
// is unit 8 (read only), the built disk unit 9, and the source is typed into
// the system's editor. Needs a real VICE (PAGEZERO_VICE_TESTS=1, see
// real_test.go) and the user's own copy of the commercial disk:
//
//	PAGEZERO_PASCAL=/path/to/oxford-pascal.d64
//
// Skipped when the variable is not set; the disk is never part of the
// repository. Written from the manual without a disk at hand: if it fails,
// the screen is logged to see what the system answered.
func TestRealVICEPascal(t *testing.T) {
	langDisk := os.Getenv("PAGEZERO_PASCAL")
	if langDisk == "" {
		t.Skip("PAGEZERO_PASCAL is not set")
	}
	cfg := realConfig(t)
	src := guest.Source{Path: "main.pas", Data: []byte("begin\n  poke($d020, 5)\nend.\n")}
	img, run, probs := guest.BuildDisk(pascal.Guest, "test", []guest.Source{src}, "")
	if len(probs) > 0 {
		t.Fatal(probs)
	}
	work := filepath.Join(t.TempDir(), "work.d64")
	if err := os.WriteFile(work, img, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg.Disk8, cfg.Disk8RO, cfg.Disk9 = langDisk, true, work
	s, err := Launch(context.Background(), cfg, Program{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	for _, st := range run.Boot {
		if _, err := s.TypeWhenReady(ctx, st.Ready, st.Keys, st.Timeout); err != nil {
			t.Fatal(err)
		}
	}
	seen, err := s.TypeWhenReady(ctx, run.Ready, run.Keys, run.Timeout)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("ready seen: %v", seen)
	for {
		v, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0xD020, End: 0xD020})
		_ = s.Client().Resume(ctx)
		if err == nil && v[0]&0x0F == 5 {
			return
		}
		select {
		case <-ctx.Done():
			mem, _ := s.Client().MemoryGet(context.Background(), binmon.MemoryRange{Space: binmon.MemMain, Start: screenStart, End: screenStart + screenSize - 1})
			t.Fatalf("the border never turned green (ready seen %v); screen:\n%s", seen, strings.TrimRight(ScreenText(mem), " \n"))
		case <-time.After(300 * time.Millisecond):
		}
	}
}
