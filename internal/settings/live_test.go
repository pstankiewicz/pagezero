package settings

import "testing"

func TestLivePreviewSettings(t *testing.T) {
	for _, c := range []struct {
		d    Debug
		want int
	}{
		{Debug{}, 0},
		{Debug{LivePreviewHz: 10}, 0}, // off wins
		{Debug{LivePreview: true}, DefaultLiveHz},
		{Debug{LivePreview: true, LivePreviewHz: 12}, 12},
		{Debug{LivePreview: true, LivePreviewHz: 999}, MaxLiveHz},
	} {
		if got := c.d.LiveHz(); got != c.want {
			t.Errorf("%+v: %d, want %d", c.d, got, c.want)
		}
	}
	s := Default()
	s.Debug.LivePreviewHz = MaxLiveHz + 1
	if s.Validate() == nil {
		t.Error("a rate above the maximum was accepted")
	}
	s = Default()
	s.Emulator.HotReloadJump = "$0810\n"
	if s.Validate() == nil {
		t.Error("a control character in hot_reload_jump was accepted")
	}
}
