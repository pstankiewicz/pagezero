package vice

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/disk"
	"pagezero/internal/guest"
	"pagezero/internal/lang/logo"
	"pagezero/internal/vice/binmon"
)

// A Logo program runs inside the emulator: the Language Disk is unit 8 (read
// only), the built disk unit 9, and Logo READs the sources. The boot runs in
// warp mode and the start line runs at normal speed. Needs a real VICE
// (PAGEZERO_VICE_TESTS=1, see real_test.go) and the user's own Language Disk:
//
//	PAGEZERO_LOGO=/path/to/logo-language-disk.d64
//
// Skipped when the variable is not set; the disk is never part of the
// repository. PAGEZERO_LOGO_SLOW=1 boots without warp (for timings).
func TestRealVICELogo(t *testing.T) {
	langDisk := os.Getenv("PAGEZERO_LOGO")
	if langDisk == "" {
		t.Skip("PAGEZERO_LOGO is not set")
	}
	cfg := realConfig(t)
	cfg.Warp = os.Getenv("PAGEZERO_LOGO_SLOW") == ""
	// silent boot, as in the IDE; the sound comes back with the speed
	src := guest.Source{Path: "main.lgo", Data: []byte("; a square, in lower case\nto square :s\n  repeat 4 [fd :s rt 90] ; four sides\nend\nmake \"startup [print [startup ran]]\n")}
	img, run, probs := guest.BuildDisk(logo.Guest, "test", []guest.Source{src}, "draw square 40")
	if len(probs) > 0 {
		t.Fatal(probs)
	}
	if run.Last != "DRAW SQUARE 40\n" {
		t.Fatalf("last %q", run.Last)
	}
	work := filepath.Join(t.TempDir(), "work.d64")
	if err := os.WriteFile(work, img, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg.Disk8, cfg.Disk8RO, cfg.Disk9 = langDisk, true, work
	began := time.Now()
	s, err := Launch(context.Background(), cfg, Program{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	// The fast boot is silent: the volume goes to 0 (the Sound resource at 0
	// made VICE hang now and then at this speed) and comes back with the speed.
	userVolume, err := Volume(ctx, s.Client())
	_ = s.Client().Resume(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Warp {
		if err := SetVolume(ctx, s.Client(), 0); err != nil {
			t.Fatal(err)
		}
		_ = s.Client().Resume(ctx)
	}
	dump := func(label string) string {
		mem, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: screenStart, End: screenStart + screenSize - 1})
		_ = s.Client().Resume(ctx)
		if err != nil {
			t.Fatal(err)
		}
		text := ScreenText(mem)
		t.Logf("%s (%v):\n%s", label, time.Since(began).Round(time.Second), text)
		return text
	}
	warp := func() int {
		v, err := Speed(ctx, s.Client())
		_ = s.Client().Resume(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, st := range run.Boot {
		if _, err := s.TypeWhenReady(ctx, st.Ready, st.Keys, st.Timeout); err != nil {
			t.Fatalf("%v\nemulator output:\n%s", err, s.Output())
		}
	}
	seen, err := s.TypeWhenReady(ctx, run.Ready, run.Keys, 60*time.Second)
	if err != nil {
		t.Fatalf("%v\nemulator output:\n%s", err, s.Output())
	}
	if !seen {
		t.Fatal("the Logo banner never showed")
	}
	t.Logf("banner and keys typed after %v, Speed %d", time.Since(began).Round(time.Second), warp())
	if err := s.WaitSettled(ctx, 90*time.Second); err != nil {
		t.Fatal(err)
	}
	t.Logf("program read after %v", time.Since(began).Round(time.Second))
	volume := func() int {
		v, err := Volume(ctx, s.Client())
		_ = s.Client().Resume(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if cfg.Warp {
		if v := volume(); v != 0 {
			t.Errorf("volume %d during the fast boot, want 0 (muted)", v)
		}
		if err := SetWarp(ctx, s.Client(), false); err != nil {
			t.Fatal(err)
		}
		if err := SetVolume(ctx, s.Client(), userVolume); err != nil {
			t.Fatal(err)
		}
		_ = s.Client().Resume(ctx)
	}
	if v := volume(); v != userVolume || v == 0 {
		t.Errorf("volume %d when the start line runs, want the user's %d", v, userVolume)
	}
	if w := warp(); w != 100 {
		t.Fatalf("Speed %d when the start line runs, want 100", w)
	}
	if _, err := s.TypeWhenReady(ctx, "", run.Last, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Second)
	text := dump("after the start line")
	for _, want := range []string{"square defined", "startup ran", "draw square 40"} {
		if !strings.Contains(text, want) {
			t.Errorf("the screen lacks %q", want)
		}
	}
	if strings.Contains(text, "don't know") {
		t.Errorf("Logo reported a problem")
	}
	_ = s.Stop()
	if raw, err := os.ReadFile(work); err == nil {
		if d, err := disk.Read(raw); err == nil {
			for _, e := range d.Entries {
				t.Logf("work disk file %q type %v", disk.ASCII(e.Name), e.Type)
			}
		}
	}
}
