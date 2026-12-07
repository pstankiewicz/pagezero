package display

import (
	"os"
	"strconv"

	"pagezero/internal/gfx"
)

// explorePRG is the displayer of a synthetic AFLI picture, for experiments.
func explorePRG() ([]byte, error) {
	m := syntheticFLI(gfx.FLIMode(envInt("PZ_MODE", 0)))
	t := pal
	t.Lead = envInt("PZ_LEAD", t.Lead)
	t.SyncLoop = envInt("PZ_LOOP", t.SyncLoop)
	t.SyncNops = envInt("PZ_NOPS", t.SyncNops)
	return fliWith(m, t)
}

// syntheticFLI is a picture that uses every line and column: no personal
// data, just a pattern.
func syntheticFLI(mode gfx.FLIMode) *gfx.FLI {
	m := gfx.NewFLI(mode)
	_ = m.SetBorder(14)
	if mode.Multi() {
		_ = m.SetBackground(6)
	}
	w, h := m.Size()
	cw := 8
	if mode.Multi() {
		cw = 4
	}
	for f := 0; f < m.Frames(); f++ {
		m.SetFrame(f)
		for y := 0; y < h; y++ {
			for x := cw * gfx.FLIBugCols; x < w; x++ {
				v := (x/(2+y%5) + y/3 + f*5) % 16
				if mode.Multi() {
					// at most 3 colours besides the background per line
					v = []int{6, 1 + (y/8)%15, 2 + (y/5+x/16)%13, 9}[(x/2+y)%4]
					if v == 6 && (x+y)%3 == 0 {
						v = 6
					}
				} else {
					v = []int{(y + f) % 16, (y*3 + 5 + x/32) % 16}[(x/2+y/2)%2]
				}
				_ = m.Set(x, y, v)
			}
		}
	}
	m.SetFrame(0)
	m.ClearHistory()
	return m
}

func envInt(name string, def int) int {
	if v := os.Getenv(name); v != "" {
		n, err := strconv.Atoi(v)
		if err == nil {
			return n
		}
	}
	return def
}
