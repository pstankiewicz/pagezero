package debugger

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/vice/binmon"
)

// Reset, Autostart (also injected) and Load Snapshot from a stop in drive
// code enable the parked drive checkpoints again before the machine runs
// (R67B-B1).
func TestResumingCommandsUnparkDriveCheckpoints(t *testing.T) {
	prg := filepath.Join(t.TempDir(), "p.prg")
	if err := os.WriteFile(prg, []byte{0x01, 0x08, 0x00, 0x00}, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		run  func(ctx context.Context, s *Session) error
	}{
		{"reset", func(ctx context.Context, s *Session) error { return s.Reset(ctx, false) }},
		{"autostart", func(ctx context.Context, s *Session) error { return s.Autostart(ctx, "p.prg", AutostartOptions{}) }},
		{"inject", func(ctx context.Context, s *Session) error {
			if err := s.WriteMemory(ctx, BankCPU, 0x2B, []byte{0x01, 0x08}); err != nil {
				return err
			}
			return s.Autostart(ctx, prg, AutostartOptions{Inject: true})
		}},
		{"snapshot", func(ctx context.Context, s *Session) error { return s.LoadSnapshot(ctx, "s.vsf") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			drv := &fakeDrive{regs: Registers{PC: 0x0500, SP: 0x45}}
			s, f, _ := attach(t, Options{Drive: drv, DriveLines: driveLinesMap{}})
			f.mu.Lock()
			f.res = map[string]int{"Drive8Type": 1541, "Drive8TrueEmulation": 1}
			f.mu.Unlock()
			ctx := ctxT(t, 10e9)
			if _, err := s.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0500, Space: binmon.MemDrive8}); err != nil {
				t.Fatal(err)
			}
			num := f.cpAt(0x0500)[0]
			f.hit(0xE5CF, num)
			if _, err := s.WaitStopped(ctx); err != nil {
				t.Fatal(err)
			}
			if err := tc.run(ctx, s); err != nil {
				t.Fatal(err)
			}
			if s.State() != Running {
				t.Fatalf("state %v", s.State())
			}
			want, enabled := fmt.Sprintf("enable %d", num), false
			for _, c := range drv.commands() {
				enabled = enabled || c == want
			}
			if !enabled {
				t.Fatalf("commands %v", drv.commands())
			}
		})
	}
}
