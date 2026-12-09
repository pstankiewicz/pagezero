package vice

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/disk"
	"pagezero/internal/vice/binmon"
)

// TestRealVICELoadsWrittenTapes writes a .t64 and a .tap with the built-in
// writers, autostarts them in a real x64sc (dummy sound, warp) and checks that
// the BASIC program on the tape ran: it pokes 77 into 828.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/vice/ -run RealVICELoadsWrittenTapes -v
func TestRealVICELoadsWrittenTapes(t *testing.T) {
	cfg := realConfig(t)
	cfg.WarpUntilStart = true
	// 10 POKE828,77:GOTO10
	body := []byte{0x97, '8', '2', '8', ',', '7', '7', ':', 0x89, '1', '0', 0x00}
	end := 0x0801 + 4 + len(body)
	prg := append([]byte{0x01, 0x08, byte(end), byte(end >> 8), 10, 0}, body...)
	prg = append(prg, 0, 0)
	name, _ := disk.FileName("poke")

	dir := t.TempDir()
	tp, err := disk.NewT64([]byte("TEST"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tp.AddFile(name, prg); err != nil {
		t.Fatal(err)
	}
	tapes := map[string][]byte{"poke.t64": tp.Bytes()}
	for _, ntsc := range []bool{false, true} {
		w := disk.NewTapWriter(disk.TapOptions{NTSC: ntsc})
		if err := w.AddFile(name, prg); err != nil {
			t.Fatal(err)
		}
		b, _ := w.Bytes()
		n := "poke-pal.tap"
		if ntsc {
			n = "poke-ntsc.tap"
		}
		tapes[n] = b
	}
	for n, data := range tapes {
		path := filepath.Join(dir, n)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		t.Run(n, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			c2 := cfg
			if n == "poke-ntsc.tap" {
				c2.Video = NTSC
			}
			s, err := Launch(ctx, c2, Program{Path: path})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Stop()
			r := binmon.MemoryRange{Space: binmon.MemMain, Start: 828, End: 828}
			var got byte
			for dl := time.Now().Add(90 * time.Second); time.Now().Before(dl); time.Sleep(500 * time.Millisecond) {
				b, err := s.Client().MemoryGet(ctx, r)
				if err != nil {
					t.Fatal(err)
				}
				_ = s.Client().Resume(ctx)
				if len(b) == 1 && b[0] == 77 {
					got = 77
					break
				}
			}
			if got != 77 {
				t.Errorf("%s: the program on the tape did not run", n)
			}
		})
	}
}
