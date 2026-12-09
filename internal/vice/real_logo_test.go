package vice

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/guest"
	"pagezero/internal/lang/logo"
	"pagezero/internal/vice/binmon"
)

// A Logo program runs inside the emulator: the Language Disk is unit 8 (read
// only), the built disk unit 9, and the sources are typed into Logo as
// command lines. Needs a real VICE (PAGEZERO_VICE_TESTS=1, see real_test.go)
// and the user's own Language Disk:
//
//	PAGEZERO_LOGO=/path/to/logo-language-disk.d64
//
// Skipped when the variable is not set; the disk is never part of the
// repository. The test only checks that the banner shows and that the typed
// lines end up on the screen without an error text; it cannot know what a
// real copy prints.
func TestRealVICELogo(t *testing.T) {
	langDisk := os.Getenv("PAGEZERO_LOGO")
	if langDisk == "" {
		t.Skip("PAGEZERO_LOGO is not set")
	}
	cfg := realConfig(t)
	src := guest.Source{Path: "main.lgo", Data: []byte("TO SQUARE :S\n  REPEAT 4 [FD :S RT 90]\nEND\n")}
	img, run, probs := guest.BuildDisk(logo.Guest, "test", []guest.Source{src}, "DRAW SQUARE 40")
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
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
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
	if !seen {
		t.Fatal("the Logo banner never showed")
	}
	time.Sleep(10 * time.Second)
	mem, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: screenStart, End: screenStart + screenSize - 1})
	_ = s.Client().Resume(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if text := ScreenText(mem); strings.Contains(text, "don't know") || strings.Contains(text, "error") {
		t.Errorf("Logo reported a problem:\n%s", text)
	}
}
