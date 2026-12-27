package binmon

import "testing"

func TestDisplayTop(t *testing.T) {
	for _, c := range []struct {
		name string
		d    Display
		want int
	}{
		{"pal", Display{DebugHeight: 312, InnerY: 51, InnerHeight: 200}, 50},
		{"ntsc", Display{DebugHeight: 263, InnerY: 31, InnerHeight: 200}, 31},
		{"small frame", Display{DebugHeight: 10, InnerY: 2, InnerHeight: 6}, 2},
		{"pal no offset", Display{DebugHeight: 312, InnerY: 0, InnerHeight: 200}, 0},
	} {
		if got := c.d.DisplayTop(); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}
