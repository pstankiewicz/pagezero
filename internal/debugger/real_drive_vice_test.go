package debugger

// Facts about VICE 3.10 and the 1541's CPU that drive debugging is built on,
// measured against a real x64sc with true drive emulation:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/debugger/ -run RealDriveVICE -v
//
//   - a checkpoint set with memory space 1 (binmon's ninth byte) watches the
//     drive's CPU, and its hit reports space 1; the stopped event and the
//     registers event that come with it are still the computer's;
//   - the hit makes the drive the monitor's default device: the text
//     monitor's prompt becomes "(8:$xxxx)" and "z", "n" and "ret" step the
//     drive's CPU, one of its instructions each;
//   - before every binary monitor command VICE runs the drive up to the
//     computer's clock (drive_cpu_execute_all in monitor_binary.c). After a
//     drive checkpoint the drive is behind, so the first binary command lets
//     it run on, through the checkpoint again (reported as hits, no stop).
//     The text monitor does not do that, so the drive is read and stepped
//     through it.

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

func TestRealDriveVICE(t *testing.T) {
	cfg := realConfig(t)
	cfg.TextMonitor = true
	cfg.ExtraArgs = []string{"-drive8truedrive", "-drive8type", "1541"}
	vs, err := vice.Launch(context.Background(), cfg, vice.Program{})
	if err != nil {
		t.Fatal(err)
	}
	defer vs.Stop()
	c := vs.Client()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	hits := make(chan binmon.Checkpoint, 1<<16)
	go func() {
		for m := range c.Events() {
			if ev, err := binmon.DecodeEvent(m); err == nil {
				if h, ok := ev.(binmon.CheckpointHit); ok {
					select {
					case hits <- h.Checkpoint:
					default:
					}
				}
			}
		}
	}()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(2 * time.Second) // let the drive reach its idle loop
	must(c.Ping(ctx))
	if v, err := c.ResourceInt(ctx, "Drive8TrueEmulation"); err != nil || v != 1 {
		t.Fatalf("Drive8TrueEmulation %d %v", v, err)
	}
	// $0500 INX ; INY ; INC $0300 ; JSR $0510 ; JMP $0500 / $0510 INC $0301 ; RTS
	prog := make([]byte, 0x14)
	copy(prog, []byte{0xE8, 0xC8, 0xEE, 0x00, 0x03, 0x20, 0x10, 0x05, 0x4C, 0x00, 0x05})
	copy(prog[0x10:], []byte{0xEE, 0x01, 0x03, 0x60})
	must(c.MemorySet(ctx, binmon.MemDrive8, 0, 0x0500, prog, false))
	must(c.MemorySet(ctx, binmon.MemDrive8, 0, 0x0300, []byte{0, 0}, false))
	_, err = c.RegistersSet(ctx, binmon.MemDrive8, []binmon.RegisterValue{{ID: 3, Value: 0x0500}})
	must(err)
	cp, err := c.CheckpointSet(ctx, binmon.CheckpointSpec{Start: 0x0502, End: 0x0502, Op: binmon.OpExec, Stop: true, Enabled: true, Space: binmon.MemDrive8})
	must(err)
	tm, err := NewTextMonitor(vs.TextAddr())
	must(err)
	defer tm.Close()
	must(c.Resume(ctx))
	select {
	case h := <-hits:
		if h.MemSpace != binmon.MemDrive8 || h.Start != 0x0502 {
			t.Fatalf("hit %+v", h)
		}
	case <-ctx.Done():
		t.Fatal("no drive hit")
	}
	time.Sleep(300 * time.Millisecond)
	text := func(cmd string) string {
		t.Helper()
		var out []byte
		must(tm.with(ctx, func(conn net.Conn) error {
			if _, err := stopwatchAt(conn); err != nil {
				return err
			}
			if _, err := conn.Write([]byte(cmd + "\n")); err != nil {
				return err
			}
			var err error
			out, err = readUntilPrompt(conn, 1<<16)
			return err
		}))
		return string(out)
	}
	if r := text("r"); !strings.Contains(r, ".;0502 ") || !strings.Contains(r, "(8:$0502)") {
		t.Fatalf("registers at the drive stop: %q", r)
	}
	// One instruction per step, into the JSR and back out of the RTS.
	for _, want := range []string{".8:0505", ".8:0510", ".8:0513", ".8:0508"} {
		if r := text("z"); !strings.Contains(r, want) {
			t.Fatalf("step: %q, want %s", r, want)
		}
	}
	if m := text("m 8:0300 8:0301"); !strings.Contains(m, ">8:0300  01 01") {
		t.Fatalf("drive memory: %q", m)
	}
	for len(hits) > 0 {
		<-hits
	}
	// The first binary command lets the drive catch up: it runs through the
	// checkpoint without stopping.
	_, err = c.Registers(ctx, binmon.MemMain)
	must(err)
	time.Sleep(300 * time.Millisecond)
	t.Logf("checkpoint hits while VICE answered one binary command: %d", len(hits))
	must(c.CheckpointDelete(ctx, cp.Number))
	text("device c:")
	must(c.Resume(ctx))
}
