package gfx

import "testing"

// Lines 197-199: the machine shows the screen of line 196, the editors'
// view the screens the file holds for them.
func TestFLIViews(t *testing.T) {
	for _, mode := range []FLIMode{AFLI, FLIMulti} {
		scr := make([]byte, 8000)
		for s := 0; s < 8; s++ {
			for c := 0; c < 1000; c++ {
				scr[s*1000+c] = byte(s+1)<<4 | byte(s+1) // both colours s+1
			}
		}
		bmp := make([]byte, 8000)
		for i := range bmp {
			bmp[i] = 0x55 // every pixel value used
		}
		m, err := NewFLIFrom(mode, FLIData{Bitmap: bmp, Screens: scr, Colour: make([]byte, 1000)})
		if err != nil {
			t.Fatal(err)
		}
		x := 160 // a pixel showing a screen colour in both modes
		mach, ed := m.Render(0), m.RenderView(0, ViewEditor)
		for y := 190; y < 200; y++ {
			want := y%8 + 1
			if y > FLILastBadLine {
				if int(mach[y*320+x]) != 196%8+1 {
					t.Errorf("%v machine line %d: %d", mode, y, mach[y*320+x])
				}
			} else if int(mach[y*320+x]) != want {
				t.Errorf("%v machine line %d: %d", mode, y, mach[y*320+x])
			}
			if int(ed[y*320+x]) != want {
				t.Errorf("%v editor line %d: %d", mode, y, ed[y*320+x])
			}
		}
	}
}
