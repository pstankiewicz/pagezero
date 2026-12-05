package sid

import (
	"os"
	"os/exec"
	"reflect"
	"testing"
)

// useBootCache sets the cache on or off for a test, empty, and puts it back.
func useBootCache(t *testing.T, on bool) {
	t.Helper()
	bootCache.clear()
	bootCache.mu.Lock()
	old, oldBoots := bootCache.off, bootCache.boots
	bootCache.off, bootCache.boots = !on, 0
	bootCache.mu.Unlock()
	t.Cleanup(func() {
		bootCache.clear()
		bootCache.mu.Lock()
		bootCache.off, bootCache.boots = old, oldBoots
		bootCache.mu.Unlock()
	})
}

func bootsRun() int {
	bootCache.mu.Lock()
	defer bootCache.mu.Unlock()
	return bootCache.boots
}

// machineAfterStart is everything of the machine that a boot decides, with the
// bus left out (it points at the machine).
func machineAfterStart(e *Engine) *bootSnap {
	s := e.takeBoot()
	s.cpu.Bus = nil
	return s
}

type startResult struct {
	machine *bootSnap
	base    uint64
	wait    waitLoop
	writes  [][]fakeWrite
	regs    [][32]byte
}

func startBASICEngine(t *testing.T, roms *ROMs, f sidFile, song int, video VideoStandard) (*Engine, *[]*fakeChip) {
	t.Helper()
	factory, chips := fakeFactory()
	e, err := NewEngine(mustParse(t, f), Config{ROMs: roms, NewChip: factory, Video: video})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	if err := e.Start(song); err != nil {
		t.Fatal(err)
	}
	return e, chips
}

func resultOf(e *Engine, chips *[]*fakeChip) startResult {
	r := startResult{machine: machineAfterStart(e), base: e.base, wait: e.wait}
	for i, c := range *chips {
		r.writes = append(r.writes, append([]fakeWrite(nil), c.writes...))
		r.regs = append(r.regs, c.regs)
		_ = i
	}
	r.wait.mark, r.wait.changes, r.wait.ios = 0, 0, 0
	return r
}

// A machine restored from the snapshot is the machine of a fresh boot, and
// goes on the same way.
func checkBootSnapshot(t *testing.T, roms *ROMs, f sidFile) {
	t.Helper()
	for _, video := range []VideoStandard{VideoPAL, VideoNTSC} {
		for _, song := range []int{1, 3} {
			useBootCache(t, false) // every Start boots
			fresh, freshChips := startBASICEngine(t, roms, f, song, video)
			want := resultOf(fresh, freshChips)
			freshBoots := bootsRun()
			if freshBoots != 1 {
				t.Fatalf("a fresh start ran %d boots", freshBoots)
			}

			useBootCache(t, true)
			first, _ := startBASICEngine(t, roms, f, song, video) // boots and fills the cache
			_ = first
			if bootsRun() != 1 {
				t.Fatalf("%d boots for the first start", bootsRun())
			}
			again, againChips := startBASICEngine(t, roms, f, song, video) // restores
			if bootsRun() != 1 {
				t.Fatalf("the second start booted again (%d boots)", bootsRun())
			}
			got := resultOf(again, againChips)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("video %v song %d: the machine after a restored start differs from a fresh boot (base %d and %d, cycles %d and %d)",
					video, song, got.base, want.base, got.machine.cpu.Cycles, want.machine.cpu.Cycles)
			}
			// And the same audio and register writes over the next frames.
			for i := 0; i < 60; i++ {
				a, errA := fresh.RunFrame()
				b, errB := again.RunFrame()
				if errA != nil || errB != nil {
					t.Fatal(errA, errB)
				}
				if len(a) != len(b) {
					t.Fatalf("frame %d: %d and %d samples", i, len(a), len(b))
				}
			}
			for i := range *freshChips {
				if !reflect.DeepEqual((*freshChips)[i].writes, (*againChips)[i].writes) {
					t.Fatalf("video %v song %d: chip %d got other writes after the restore", video, song, i)
				}
			}
			if !reflect.DeepEqual(machineAfterStart(fresh), machineAfterStart(again)) {
				t.Errorf("video %v song %d: the machines differ after 60 frames", video, song)
			}
		}
	}
}

func bootProbeTune() sidFile {
	// The program writes the song number and sets up a CIA 1 interrupt.
	code := cat(
		ldaAbs(0x030C), sta(0xD402),
		sei(), lda(0x7F), sta(0xDC0D),
		lda(0x00), sta(0xDC04), lda(0x10), sta(0xDC05),
		lda(0x81), sta(0xDC0D), lda(0x11), sta(0xDC0E),
		cli(), rts(),
	)
	f := basicProgram(code)
	f.songs = 4
	return f
}

func TestBootSnapshotEqualsAFreshBoot(t *testing.T) {
	checkBootSnapshot(t, fakeROMs(), bootProbeTune())
}

func TestBootSnapshotIsPerROMSetAndStandard(t *testing.T) {
	useBootCache(t, true)
	f := bootProbeTune()
	startBASICEngine(t, fakeROMs(), f, 1, VideoPAL)
	startBASICEngine(t, fakeROMs(), f, 2, VideoPAL)
	if bootsRun() != 1 {
		t.Fatalf("%d boots for two starts of one ROM set", bootsRun())
	}
	startBASICEngine(t, fakeROMs(), f, 1, VideoNTSC)
	if bootsRun() != 2 {
		t.Errorf("a new video standard did not boot: %d", bootsRun())
	}
	other := fakeROMs()
	other.Kernal[0x1000] ^= 0x01 // another KERNAL image (an unused byte)
	startBASICEngine(t, other, f, 1, VideoPAL)
	if bootsRun() != 3 {
		t.Errorf("another ROM set did not boot: %d", bootsRun())
	}
	// A restart of the same engine, a seek and a second engine all restore.
	e, _ := startBASICEngine(t, fakeROMs(), f, 1, VideoPAL)
	runFrames(t, e, 3)
	if err := e.Start(2); err != nil {
		t.Fatal(err)
	}
	if err := e.SeekFrame(5); err != nil {
		t.Fatal(err)
	}
	if bootsRun() != 3 {
		t.Errorf("restarts booted again: %d", bootsRun())
	}
}

// Two engines on two goroutines share the cache safely.
func TestBootSnapshotIsSafeToShare(t *testing.T) {
	useBootCache(t, true)
	f := bootProbeTune()
	done := make(chan struct{})
	for i := 0; i < 4; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			factory, _ := fakeFactory()
			e, err := NewEngine(mustParse(t, f), Config{ROMs: fakeROMs(), NewChip: factory})
			if err != nil {
				t.Error(err)
				return
			}
			defer e.Close()
			for s := 1; s <= 3; s++ {
				if err := e.Start(s); err != nil {
					t.Error(err)
					return
				}
				for k := 0; k < 3; k++ {
					if _, err := e.RunFrame(); err != nil {
						t.Error(err)
						return
					}
				}
			}
		}()
	}
	for i := 0; i < 4; i++ {
		<-done
	}
}

// The same with the real KERNAL and BASIC of the local VICE.
func TestRealROMsBootSnapshotEqualsAFreshBoot(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") == "" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run with the ROMs of the local VICE")
	}
	exe, err := exec.LookPath("x64sc")
	if err != nil {
		t.Skip("VICE (x64sc) is not installed")
	}
	roms, err := LoadROMs(exe)
	if err != nil {
		t.Skip("ROMs:", err)
	}
	checkBootSnapshot(t, roms, bootProbeTune())
}
