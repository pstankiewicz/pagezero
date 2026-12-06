package ui

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
)

// bigAsm makes assembler source of about n bytes.
func bigAsm(n int) string {
	var b strings.Builder
	b.WriteString("* = $0801\n")
	for i := 0; b.Len() < n; i++ {
		fmt.Fprintf(&b, "l%d\tlda table+%d,x\n\tsta $d020\n\t!byte 1,2,3\n", i, i%200)
	}
	return b.String()
}

// TestAsmInfoKeyPath types into a big assembler file while the gutter
// assembles in the background. The assembly runs in the worker goroutine and
// is started after the debounce time, so the frame of a key press never waits
// for it; a file over the size the gutter takes is not assembled at all.
func TestAsmInfoKeyPath(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	for _, tc := range []struct {
		name   string
		size   int
		tooBig bool
	}{
		{"200 KB, assembled while typing", 200 << 10, false},
		{"1 MB, too big for the gutter", 1 << 20, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := writeProject(t, map[string]string{
				"pagezero.toml": "name = \"big\"\n[[targets]]\nname = \"main\"\nsources = [\"main.asm\"]\n",
				"main.asm":      bigAsm(tc.size),
			})
			h := newHarnessOpts(t, Options{Path: root})
			h.s.gut.SetDebounce(5 * time.Millisecond)
			// The project loads in the background; keys need a document.
			h.waitFor("the file", func() bool { return h.s.doc.Path != "" })
			h.press(key.NameEnd, key.ModShortcut)
			var times []float64
			for i := 0; i < 300; i++ {
				start := time.Now()
				h.router.Queue(key.EditEvent{Text: "x"})
				h.frame()
				times = append(times, float64(time.Since(start))/float64(time.Millisecond))
				if i%20 == 0 {
					time.Sleep(10 * time.Millisecond) // a pause: the debounce fires
				}
			}
			sort.Float64s(times)
			p99 := times[len(times)*99/100]
			t.Logf("key frame: p50 %.2f ms, p99 %.2f ms, max %.2f ms", times[len(times)/2], p99, times[len(times)-1])
			limit := 30.0
			if os.Getenv("PAGEZERO_STRICT_LATENCY") != "" {
				limit = 8
			} else if raceEnabled {
				limit = 300
			}
			if p99 > limit {
				t.Errorf("p99 %.2f ms is over the %.0f ms budget", p99, limit)
			}
			// Let the last job finish and look at what it published.
			h.waitFor("a snapshot", func() bool { return h.s.gut.Latest() != nil })
			if tooBig := h.s.gut.Latest().TooBig; tooBig != tc.tooBig {
				t.Errorf("TooBig is %v, want %v", tooBig, tc.tooBig)
			}
		})
	}
}
