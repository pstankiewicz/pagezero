package templates_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// TestRealVICECartridgeTemplates starts the cartridge templates in VICE and
// reads their messages from screen memory through the binary monitor. Opt in
// with PAGEZERO_VICE_TESTS=1 (x64sc on PATH; sound is the dummy device, ROMs
// come from the VICE install).
func TestRealVICECartridgeTemplates(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		id   string
		want map[uint16][]byte // screen address -> screen codes
	}{
		{"cart-8k", map[uint16][]byte{0x0400 + 40*11 + 9: screen("hello from a cartridge")}},
		{"cart-easyflash", map[uint16][]byte{
			0x0400 + 40*11 + 9: screen("hello from easyflash"),
			0x0400 + 40*12 + 9: []byte("B"), // the first byte of bank 1, read through the bank switch
		}},
	}
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			res, _ := buildCart(t, c.id)
			cfg := vice.Config{Exe: exe, SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second}
			s, err := vice.Launch(context.Background(), cfg, vice.Program{Path: res.Output})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Stop()
			// A command to the binary monitor stops the emulation, and it runs
			// again only after Resume: a poll that does not resume freezes the
			// machine at the first read, in the middle of the KERNAL start-up.
			// So every poll is read, resume, wait a little; the deadline bounds it.
			deadline := time.Now().Add(60 * time.Second)
			for {
				ok := true
				var last []byte
				for addr, want := range c.want {
					ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
					got, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: addr, End: addr + uint16(len(want)) - 1})
					cancel()
					last = got
					if err != nil || !bytes.Equal(got, want) {
						ok = false
					}
				}
				if err := s.Client().Resume(context.Background()); err != nil {
					t.Fatal(err)
				}
				if ok {
					return
				}
				if time.Now().After(deadline) {
					t.Fatalf("the screen never showed the message; last read % x", last)
				}
				<-time.After(50 * time.Millisecond)
			}
		})
	}
}
