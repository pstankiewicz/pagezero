package vice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/disk"
	"pagezero/internal/vice/binmon"
)

// loadProbe is machine code at $C000 that runs a KERNAL LOAD of "*" from
// device 8 and leaves the result at $C200: the status register after LOAD,
// READST, a done marker ($FF) and the A register (the error code). The file
// name is at $C100.
var loadProbe = []byte{
	0xA9, 0x01, 0xA2, 0x00, 0xA0, 0xC1, 0x20, 0xBD, 0xFF, // SETNAM "*"
	0xA9, 0x01, 0xA2, 0x08, 0xA0, 0x00, 0x20, 0xBA, 0xFF, // SETLFS 1,8,0
	0xA9, 0x00, 0xA2, 0x00, 0xA0, 0x50, 0x20, 0xD5, 0xFF, // LOAD to $5000
	0x8D, 0x03, 0xC2, 0x08, 0x68, 0x8D, 0x00, 0xC2, // A, then P
	0x20, 0xB7, 0xFF, 0x8D, 0x01, 0xC2, // READST
	0xA9, 0xFF, 0x8D, 0x02, 0xC2, // done
	0x4C, 0x2E, 0xC0, // loop
}

// probeLoad runs loadProbe and returns the carry flag of LOAD and its error
// code (5 is DEVICE NOT PRESENT).
func probeLoad(ctx context.Context, t *testing.T, c *binmon.Client) (carry bool, code byte) {
	t.Helper()
	mr := binmon.MemoryRange{Space: binmon.MemMain, Start: 0xC200, End: 0xC203}
	for _, w := range []struct {
		a uint16
		d []byte
	}{{0xC000, loadProbe}, {0xC100, []byte{'*'}}, {0xC200, make([]byte, 4)}} {
		if err := c.MemorySet(ctx, binmon.MemMain, 0, w.a, w.d, false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.RegistersSet(ctx, binmon.MemMain, []binmon.RegisterValue{{ID: 3, Value: 0xC000}}); err != nil {
		t.Fatal(err)
	}
	if err := c.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-time.After(250 * time.Millisecond):
		}
		m, err := c.MemoryGet(ctx, mr)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Resume(ctx); err != nil {
			t.Fatal(err)
		}
		if len(m) == 4 && m[2] == 0xFF {
			return m[0]&1 != 0, m[3]
		}
	}
	t.Fatal("the LOAD did not finish")
	return
}

// A running VICE: LOAD fails with DEVICE NOT PRESENT while drive 8 is off,
// and finds the file on the same disk again after it is switched on.
func TestRealVICESetDrive8(t *testing.T) {
	cfg := realConfig(t)
	w, err := disk.New(disk.Options{Name: "T", ID: "01"})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Add("X", disk.PRG, []byte{0x00, 0x40, 1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	img, err := w.Image()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Disk8 = filepath.Join(t.TempDir(), "t.d64")
	if err := os.WriteFile(cfg.Disk8, img, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Launch(context.Background(), cfg, Program{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	c := s.Client()
	time.Sleep(3 * time.Second) // the KERNAL is up
	if carry, code := probeLoad(ctx, t, c); carry {
		t.Fatalf("LOAD before off failed: error %d", code)
	}
	if err := SetDrive8(ctx, c, true); err != nil {
		t.Fatal(err)
	}
	if err := c.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	if carry, code := probeLoad(ctx, t, c); !carry || code != 5 {
		t.Fatalf("LOAD while off: carry %v error %d, want carry and 5 (DEVICE NOT PRESENT)", carry, code)
	}
	if err := SetDrive8(ctx, c, true); !errors.Is(err, ErrDrive8Off) {
		t.Fatalf("off twice: %v", err)
	}
	if err := SetDrive8(ctx, c, false); err != nil {
		t.Fatal(err)
	}
	if err := c.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	if carry, code := probeLoad(ctx, t, c); carry {
		t.Fatalf("LOAD after on failed: error %d", code)
	}
	if err := SetDrive8(ctx, c, false); !errors.Is(err, ErrDrive8On) {
		t.Fatalf("on twice: %v", err)
	}
}

// Without drive 8 there is nothing to switch.
func TestRealVICESetDrive8None(t *testing.T) {
	cfg := realConfig(t)
	cfg.NoDrive8 = true
	s, err := Launch(context.Background(), cfg, Program{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := SetDrive8(ctx, s.Client(), true); !errors.Is(err, ErrNoDrive8) {
		t.Fatalf("got %v", err)
	}
	_ = s.Client().Resume(ctx)
}
