package debugger

// A music tune of the project against a real VICE (opt-in, see real_test.go):
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/debugger/ -run RealProfileTune -v
//
// A raster interrupt on line 100 calls the play routine of a tune that lies
// at $1000 and that the build knows nothing about (a [[music]] entry loaded
// as binary data). The tune is read with music.Read, the tunes go to the
// profiler as the project gives them (music.PlayerTunes), and the profile and
// the raster timeline attribute the time of the play routine to the tune.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/machine"
	"pagezero/internal/music"
	"pagezero/internal/profiler"
	"pagezero/internal/zpasm"
)

// tuneMain is the program of profSrc up to the interrupt handler, which now
// calls the tune's play routine at $1003.
func tuneMain(t *testing.T) string {
	t.Helper()
	i := strings.Index(profSrc, "irq:\n")
	if i < 0 {
		t.Fatal("no irq in profSrc")
	}
	return profSrc[:i] + "irq:\n  lda #$ff\n  sta $d019\n  jsr $1003\n  jmp $ea81\n"
}

// tuneCode is the tune: init at $1000 is an RTS, play at $1003 is a busy loop
// that takes 2 + 999 + 6 cycles.
const tuneCode = `*=$1000
  rts
  nop
  nop
play:
  ldx #200
.w
  dex
  bne .w
  rts
`

const playCycles = 2 + 999 + 6

// psid makes a PSID file of the tune's bytes at load.
func psid(load uint16, init, play uint16, data []byte) []byte {
	b := make([]byte, 0x7C, 0x7C+len(data))
	copy(b, "PSID")
	put := func(o, v int) { b[o], b[o+1] = byte(v>>8), byte(v) }
	put(4, 2)
	put(6, 0x7C)
	put(8, int(load))
	put(10, int(init))
	put(12, int(play))
	put(14, 1)
	put(16, 1)
	copy(b[0x16:], "Synthetic Tune")
	return append(b, data...)
}

// tuneRig builds the program and the profiler's source with the tune of the
// project, which the build does not know.
func tuneRig(t *testing.T) (profProgram, *profiler.InfoSource) {
	t.Helper()
	main := tuneMain(t)
	p := buildProfProgramFrom(t, main+tuneCode, main)
	// The tune's bytes: the tune alone, assembled at $1000.
	const code = 0x1000
	tr := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "t.asm", Files: zpasm.MapSource{"t.asm": tuneCode}})
	if !tr.OK() {
		t.Fatalf("assembling the tune: %v", tr.Diagnostics)
	}
	bytes := tr.PRG()[2:]
	if len(bytes) != 9 {
		t.Fatalf("the tune has %d bytes", len(bytes))
	}
	tune := filepath.Join(t.TempDir(), "song.sid")
	if err := os.WriteFile(tune, psid(code, code, code+3, bytes), 0o600); err != nil {
		t.Fatal(err)
	}
	in, err := music.Read(tune)
	if err != nil {
		t.Fatal(err)
	}
	tunes := music.PlayerTunes([]*music.Info{in}, []string{"Song"})
	if len(tunes) != 1 || tunes[0].Range.Start != code || tunes[0].Play != code+3 {
		t.Fatalf("%+v", tunes)
	}
	pt := tunes[0]
	src := profiler.NewInfoSource(p.info, nil).WithTunes([]profiler.Tune{
		{Name: pt.Name, Start: pt.Range.Start, End: pt.Range.End, Init: pt.Init, Play: pt.Play},
	})
	if _, ok := profiler.NewInfoSource(p.info, nil).RoutineAt(0x1004); ok {
		t.Fatal("the build must not know the tune")
	}
	return p, src
}

func TestRealProfileTune(t *testing.T) {
	const code = 0x1000
	p, src := tuneRig(t)
	e, _, _ := startProfRealFrom(t, p)
	ctx := e.ctx()
	e.must(e.dbg.ProfileStart(ctx))
	time.Sleep(3 * time.Second)
	prof, err := e.dbg.ProfileCollect(ctx, true)
	e.must(err)
	a := profiler.Analyze(prof, src)
	var song *profiler.Hot
	for i := range a.Hot {
		h := a.Hot[i]
		t.Logf("hot[%d] %s $%04X %d cycles calls %d player=%v tune=%q", i, h.Name, h.Addr, h.Cycles, h.Calls, h.Player, h.Tune)
		if h.Tune == "Song" {
			song = &a.Hot[i]
		}
	}
	if song == nil || !song.Player || song.Name != "Song" || song.Addr != code+3 {
		t.Fatalf("no routine of the tune: %s", topNames(a.Hot, 5))
	}
	if song.Calls < 100 {
		t.Fatalf("play ran %d times in 3 s", song.Calls)
	}
	if d := int64(song.Cycles) - int64(playCycles)*int64(song.Calls); d < -playCycles || d > playCycles {
		t.Fatalf("play took %d cycles in %d calls (want %d each)", song.Cycles, song.Calls, playCycles)
	}
}

// The raster timeline: the play routine is the player, about 1007 cycles per
// frame, 16 raster lines.
func TestRealProfileTuneTimeline(t *testing.T) {
	p, src := tuneRig(t)
	e, _, _ := startProfRealFrom(t, p)
	ctx := e.ctx()
	timing := machine.C64.PAL
	if _, err := e.dbg.PrepareHistory(ctx, MinHistory); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	tl := profiler.NewTimeline(timing)
	for i := 0; i < 3; i++ {
		hc, err := e.dbg.CaptureHistory(ctx, MinHistory)
		e.must(err)
		_, err = tl.Add(hc.Entries, hc.Stop, src)
		e.must(err)
		time.Sleep(100 * time.Millisecond)
	}
	cycles, lines, ok := tl.PlayerTime(profiler.Merged)
	t.Logf("player time %v: %.1f cycles, %.2f lines", ok, cycles, lines)
	if !ok || cycles < 0.8*playCycles || cycles > 1.2*playCycles {
		t.Fatalf("player time %v cycles %.1f", ok, cycles)
	}
}

// A profile and then a raster timeline capture in one session, then the
// emulator must quit in time: the cleanup of startReal fails the test when
// vice.Session.Stop had to kill VICE (ErrKilled). Before the text monitor was
// synced in every hold, the last hold's unread stop banner made VICE ignore
// the quit (see Session.syncText).
func TestRealProfileThenTimelineQuitsCleanly(t *testing.T) {
	e, _, p := startProfReal(t)
	ctx := e.ctx()
	e.must(e.dbg.ProfileStart(ctx))
	time.Sleep(2 * time.Second)
	_, err := e.dbg.ProfileCollect(ctx, true)
	e.must(err)
	if _, err := e.dbg.PrepareHistory(ctx, MinHistory); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	tl := profiler.NewTimeline(machine.C64.PAL)
	src := profiler.NewInfoSource(p.info, nil)
	for i := 0; i < 2; i++ {
		hc, err := e.dbg.CaptureHistory(ctx, MinHistory)
		e.must(err)
		_, err = tl.Add(hc.Entries, hc.Stop, src)
		e.must(err)
	}
}
