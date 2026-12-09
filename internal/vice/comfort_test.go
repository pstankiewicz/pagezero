package vice

import (
	"context"
	"slices"
	"testing"
	"time"
)

func TestArgsComfort(t *testing.T) {
	// The default: closing the window does not ask.
	if got := (Config{}).args(1, 0, Program{}); !slices.Contains(got, "+confirmonexit") || slices.Contains(got, "-confirmonexit") {
		t.Fatalf("default: %q", got)
	}
	// VICE's own question back.
	if got := (Config{ConfirmOnExit: true}).args(1, 0, Program{}); slices.Contains(got, "+confirmonexit") {
		t.Fatalf("confirm on exit: %q", got)
	}
	// Sound is left alone unless muted.
	if got := (Config{}).args(1, 0, Program{}); slices.Contains(got, "+sound") || slices.Contains(got, "-sound") {
		t.Fatalf("sound untouched: %q", got)
	}
	if got := (Config{Mute: true}).args(1, 0, Program{}); !slices.Contains(got, "+sound") {
		t.Fatalf("muted: %q", got)
	}
	// The remembered window, before the user's own options so those win.
	c := Config{Window: Geometry{X: -20, Y: 40, W: 720, H: 638}, ExtraArgs: []string{"-windowxpos", "5"}}
	got := c.args(1, 0, Program{})
	i := slices.Index(got, "-windowxpos")
	if i < 0 || got[i+1] != "-20" {
		t.Fatalf("window: %q", got)
	}
	for _, w := range [][2]string{{"-windowypos", "40"}, {"-windowwidth", "720"}, {"-windowheight", "638"}} {
		if j := slices.Index(got, w[0]); j < 0 || got[j+1] != w[1] {
			t.Fatalf("window %s: %q", w[0], got)
		}
	}
	if j := slices.Index(got[i+1:], "-windowxpos"); j < 0 {
		t.Fatalf("user option not after: %q", got)
	}
	if got := (Config{Window: Geometry{X: 1, Y: 1, W: 0, H: 0}}).args(1, 0, Program{}); slices.Contains(got, "-windowxpos") {
		t.Fatalf("invalid window passed: %q", got)
	}
}

func TestGeometryValid(t *testing.T) {
	for g, want := range map[Geometry]bool{
		{}:                                  false,
		{X: 0, Y: 0, W: 720, H: 576}:        true,
		{X: -1900, Y: 20, W: 64, H: 64}:     true,
		{X: 0, Y: 0, W: 63, H: 576}:         false,
		{X: 0, Y: 0, W: 720, H: 99999}:      false,
		{X: 1 << 20, Y: 0, W: 720, H: 576}:  false,
		{X: 0, Y: -(1 << 20), W: 720, H: 5}: false,
	} {
		if g.Valid() != want {
			t.Errorf("%+v valid = %v, want %v", g, g.Valid(), want)
		}
	}
}

// A real VICE closes without asking, takes the remembered window and can be
// muted through the monitor.
func TestRealVICEComfort(t *testing.T) {
	cfg := realConfig(t)
	cfg.Window = Geometry{X: 120, Y: 300, W: 720, H: 638}
	s, err := Launch(context.Background(), cfg, Program{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	time.Sleep(2 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c := s.Client()
	if n, err := c.ResourceInt(ctx, "ConfirmOnExit"); err != nil || n != 0 {
		t.Errorf("ConfirmOnExit = %d, %v", n, err)
	}
	g, err := ReadGeometry(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if g.X != 120 || g.W != 720 {
		t.Errorf("geometry %+v does not follow the start options", g)
	}
	if err := SetSound(ctx, c, false); err != nil {
		t.Fatal(err)
	}
	if n, _ := c.ResourceInt(ctx, "Sound"); n != 0 {
		t.Errorf("Sound = %d after mute", n)
	}
	if err := SetSound(ctx, c, true); err != nil {
		t.Fatal(err)
	}
	if n, _ := c.ResourceInt(ctx, "Sound"); n != 1 {
		t.Errorf("Sound = %d after unmute", n)
	}
}
