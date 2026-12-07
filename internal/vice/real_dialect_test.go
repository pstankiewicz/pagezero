package vice

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/lang/basic"
	"pagezero/internal/vice/binmon"
)

// A program in a BASIC dialect runs only with the extension attached. These
// tests need a real VICE (PAGEZERO_VICE_TESTS=1, see real_test.go) and the
// user's own image of the extension, which is never part of the repository:
//
//	PAGEZERO_SIMONS_IMAGE=/path/to/simons.crt   (a .crt, or a raw 16 KiB image)
//	PAGEZERO_TSB_IMAGE=/path/to/tsb.crt
//
// Each test is skipped when its variable is not set.
func TestRealVICEDialectImages(t *testing.T) {
	cfg := realConfig(t)
	for _, c := range []struct {
		env     string
		dialect *basic.Dialect
		raw     bool
	}{
		{"PAGEZERO_SIMONS_IMAGE", basic.Simons, true},
		{"PAGEZERO_TSB_IMAGE", basic.TSB, false},
	} {
		img := os.Getenv(c.env)
		if img == "" {
			t.Logf("%s is not set: skipping %s", c.env, c.dialect.Name)
			continue
		}
		t.Run(c.dialect.ID, func(t *testing.T) {
			cfg := cfg
			cfg.Cartridge = Cartridge{Path: img}
			if c.raw {
				cfg.Cartridge.RawOption, cfg.Cartridge.RawSize = "-cartsimon", 16384
			}
			// HIRES 0,1 switches the VIC-II to bitmap mode ($D011 bit 5): only the
			// extension knows the word.
			prg, _, diags := basic.Tokenize([]byte("10 hires 0,1\n20 goto 20\n"), basic.Options{Dialect: c.dialect})
			if prg == nil || basic.HasErrors(diags) {
				t.Fatal(diags)
			}
			path := filepath.Join(t.TempDir(), "hires.prg")
			if err := os.WriteFile(path, prg, 0o600); err != nil {
				t.Fatal(err)
			}
			s, err := Launch(context.Background(), cfg, Program{Path: path})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Stop()
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			for {
				v, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0xD011, End: 0xD011})
				if err == nil && v[0]&0x20 != 0 {
					return
				}
				select {
				case <-ctx.Done():
					t.Fatalf("the VIC-II never went into bitmap mode (last $D011 %v, error %v)", v, err)
				case <-time.After(500 * time.Millisecond):
				}
			}
		})
	}
}
