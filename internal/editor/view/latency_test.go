package view

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/vim"
)

// source1MB builds about 1 MB of assembly like tools/bench does.
func source1MB() string {
	var b strings.Builder
	for i := 0; b.Len() < 1<<20; i++ {
		switch i % 16 {
		case 0:
			fmt.Fprintf(&b, "routine%d:\n", i)
		case 5:
			fmt.Fprintf(&b, "        !byte $%02x, %%01010101, 'a', \"text %d\"\n", i%256, i)
		case 9:
			b.WriteString("/* a block comment\n   over two lines */\n")
		default:
			fmt.Fprintf(&b, "        lda table+%d,x     ; fetch entry %d\n        sta $d020\n", i%256, i)
		}
	}
	return b.String()
}

// TestKeyLatency1MB measures a typed key in a 1 MB file the way tools/bench
// does (window 1024x720 at scale 2, no GPU): input, re-colouring and layout.
// The budget is 8 ms at the 99th percentile. Tests run in parallel with
// those of other packages on shared machines, so the test only enforces 30 ms
// (300 ms under the race detector) unless PAGEZERO_STRICT_LATENCY is set; the
// numbers are logged either way.
func TestKeyLatency1MB(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	src := source1MB()
	for _, tc := range []struct {
		name    string
		minimap bool
		carets  int
		folds   bool
		info    bool
		vim     string // Vim mode on, with these keys typed first ("i": insert mode)
	}{
		{"one caret", false, 1, false, false, ""},
		{"minimap", true, 1, false, false, ""},
		{"minimap and folds", true, 1, true, false, ""},
		{"minimap and 100 carets", true, 100, false, false, ""},
		{"100 carets", false, 100, false, false, ""},
		{"gutter info columns", true, 1, false, true, ""},
		{"vim insert", true, 1, false, true, "i"},
		{"vim normal x", true, 1, false, true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, src)
			h.ed.HL.LexAll(h.ed.Buf)
			h.size.X, h.size.Y, h.scale = 2048, 1440, 2
			h.ed.SetMinimap(tc.minimap)
			h.ed.SetLanguage("asm")
			if tc.info {
				// What the IDE's gutter does per visible line: a lookup.
				h.ed.Info = func(line int) InfoCell {
					return InfoCell{OK: line%3 != 0, Addr: 0x801 + line, Bytes: line%3 + 1, Cycles: 4, Plus: line%2 == 0}
				}
			}
			if tc.folds {
				h.ed.FoldAll()
			}
			mid := h.ed.Buf.Lines() / 2
			if tc.carets == 1 {
				h.ed.SetCaret(h.ed.Buf.LineStart(mid))
			} else {
				var sels []buffer.Sel
				for i := 0; i < tc.carets; i++ {
					// Spread around the middle, within and beyond the viewport.
					off := h.ed.Buf.LineStart(mid + (i-tc.carets/2)*40)
					sels = append(sels, sel(off, off))
				}
				h.ed.SetCarets(sels)
			}
			if strings.HasPrefix(tc.name, "vim") {
				h.ed.SetVim(vim.NewShared())
				if tc.vim != "" {
					h.router.Queue(key.EditEvent{Text: tc.vim})
				}
			}
			h.frame()
			h.frame()
			p50, p99, max := measureKeys(h)
			t.Logf("key to layout: p50 %.2f ms, p99 %.2f ms, max %.2f ms", p50, p99, max)
			if limit := latencyLimit(); p99 > limit {
				t.Errorf("p99 %.2f ms is over the %.0f ms budget", p99, limit)
			}
		})
	}
}

// measureKeys types 300 keys and returns the 50th and 99th percentile and
// the slowest of the time from a key to the end of the layout, in ms. Other
// test packages run at the same time, and a pause of the machine hits a few
// of the keys. A slow editor is slow in every round, so the best of a few
// rounds is the editor's own p99.
func measureKeys(h *harness) (p50, p99, max float64) {
	const keys = 300
	for round := 0; round < 4; round++ {
		times := make([]float64, 0, keys)
		for i := 0; i < keys; i++ {
			start := time.Now()
			h.router.Queue(key.EditEvent{Text: "x"})
			h.frame()
			times = append(times, float64(time.Since(start))/float64(time.Millisecond))
		}
		sort.Float64s(times)
		r50, r99 := times[len(times)/2], times[len(times)*99/100]
		if round == 0 || r99 < p99 {
			p50, p99, max = r50, r99, times[len(times)-1]
		}
		if r99 <= 8 {
			break
		}
	}
	return p50, p99, max
}

// latencyLimit is the p99 a test enforces: the 8 ms budget with
// PAGEZERO_STRICT_LATENCY set, else 30 ms (300 ms under the race detector).
func latencyLimit() float64 {
	switch {
	case os.Getenv("PAGEZERO_STRICT_LATENCY") != "":
		return 8
	case raceEnabled:
		return 300
	}
	return 30
}

// TestFirstFrame1MBWithMinimap checks that the minimap adds little to the
// first frame of a big file: it colours only what is on screen.
func TestFirstFrame1MBWithMinimap(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	h := newHarness(t, source1MB())
	h.size.X, h.size.Y, h.scale = 2048, 1440, 2
	h.ed.SetMinimap(true)
	h.ed.SetCaret(h.ed.Buf.LineStart(h.ed.Buf.Lines() - 5))
	start := time.Now()
	h.frame()
	d := time.Since(start)
	t.Logf("first frame at the end of a 1 MB file, minimap on, colouring from the start: %v", d)
	limit := 200 * time.Millisecond
	if raceEnabled {
		limit *= 10
	}
	if d > limit {
		t.Errorf("first frame took %v", d)
	}
}
