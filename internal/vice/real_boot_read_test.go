package vice

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/vice/binmon"
)

// A monitor command stops the emulated CPU and it stays stopped until the
// client sends "exit" (Client.Resume). A program that only runs (no debugger)
// whose memory is read while VICE boots and starts it never starts when the
// reader does not resume: the machine sits at the power-on screen. The reads
// that go on while a program runs (the tutorial checks, panels) therefore
// read and resume as a pair. This test reads from the first moment of the
// session, with and without the warp of the boot, and the program must still
// run (it pokes 77 into 828).
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/vice/ -run RealVICEReadsDuringBoot -v
func TestRealVICEReadsDuringBoot(t *testing.T) {
	cfg := realConfig(t)
	// 10 POKE828,77:GOTO10
	body := []byte{0x97, '8', '2', '8', ',', '7', '7', ':', 0x89, '1', '0', 0x00}
	end := 0x0801 + 4 + len(body)
	prg := append([]byte{0x01, 0x08, byte(end), byte(end >> 8), 10, 0}, body...)
	prg = append(prg, 0, 0)
	path := filepath.Join(t.TempDir(), "poke.prg")
	if err := os.WriteFile(path, prg, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, warp := range []bool{true, false} {
		cfg := cfg
		cfg.WarpUntilStart = warp
		func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			s, err := Launch(ctx, cfg, Program{Path: path})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Stop()
			c := s.Client()
			r := binmon.MemoryRange{Space: binmon.MemMain, Start: 828, End: 828}
			for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(30 * time.Millisecond) {
				if _, err := c.MemoryGet(ctx, r); err != nil {
					t.Fatal(err)
				}
				if err := c.Resume(ctx); err != nil {
					t.Fatal(err)
				}
			}
			time.Sleep(3 * time.Second)
			b, err := c.MemoryGet(ctx, r)
			if err != nil {
				t.Fatal(err)
			}
			_ = c.Resume(ctx)
			if len(b) != 1 || b[0] != 77 {
				t.Errorf("warp %v: the program did not start after reads during the boot: %v", warp, b)
			}
		}()
	}
}
