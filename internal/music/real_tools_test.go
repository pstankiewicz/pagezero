package music

// Tests with the real sidreloc (Linus Akesson's, version 1.0, MIT; built from
// its source). They run only when the program is named:
//
//	PAGEZERO_SIDRELOC=/path/to/sidreloc go test ./internal/music -run RealSidreloc -v
//
// The tune is synthetic. The relocated tune is played in our engine and its
// register writes must equal those of the original, frame by frame.

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/settings"
	"pagezero/internal/sid"
)

type wr struct{ R, V byte }

// wrChip records the writes of a played tune and makes silence.
type wrChip struct {
	clock, rate, frac float64
	writes            []wr
}

func (c *wrChip) SetModel(sid.Model) error { return nil }
func (c *wrChip) SetSampling(clock float64, _ sid.Resample, rate float64) error {
	c.clock, c.rate = clock, rate
	return nil
}
func (c *wrChip) Reset()                 { c.writes = nil }
func (c *wrChip) Write(r, v uint8)       { c.writes = append(c.writes, wr{r & 31, v}) }
func (c *wrChip) Read(uint8) uint8       { return 0 }
func (c *wrChip) Peek(uint8) uint8       { return 0 }
func (c *wrChip) SetVoiceMute(int, bool) {}
func (c *wrChip) VoiceMuted(int) bool    { return false }
func (c *wrChip) EnableFilter(bool)      {}
func (c *wrChip) SetScope(bool) error    { return nil }
func (c *wrChip) ScopeTake(*[3][]int16)  {}
func (c *wrChip) Close()                 {}
func (c *wrChip) Clock(cycles int, dst []int16) ([]int16, error) {
	c.frac += float64(cycles) * c.rate / c.clock
	n := int(c.frac)
	c.frac -= float64(n)
	for i := 0; i < n; i++ {
		dst = append(dst, 0)
	}
	return dst, nil
}

// playedWrites plays the PSID file in the engine and returns the writes of
// each of frames frames.
func playedWrites(t *testing.T, psid []byte, frames int) [][]wr {
	t.Helper()
	tune, err := sid.Parse(psid)
	if err != nil {
		t.Fatal(err)
	}
	rc := &wrChip{}
	e, err := sid.NewEngine(tune, sid.Config{NewChip: func(sid.Model) (sid.Chip, error) { return rc, nil }})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err := e.Start(1); err != nil {
		t.Fatal(err)
	}
	seen := len(rc.writes)
	out := make([][]wr, frames)
	for f := range out {
		if _, err := e.RunFrame(); err != nil {
			t.Fatal(err)
		}
		out[f] = append([]wr(nil), rc.writes[seen:]...)
		seen = len(rc.writes)
	}
	return out
}

// reloctune is a small tune with a table and a zero-page counter that
// sidreloc can relocate:
//
//	$1000 init: lda #0 : sta $fb : rts
//	$1010 play: lda $fb : and #$0f : tax : lda $1030,x : sta $d401
//	            lda #$21 : sta $d404 : lda #$0f : sta $d418 : inc $fb : rts
//	$1030 sixteen frequency bytes
func relocTune() sidSpec {
	data := make([]byte, 0x40)
	copy(data, []byte{0xA9, 0x00, 0x85, 0xFB, 0x60})
	copy(data[0x10:], []byte{
		0xA5, 0xFB, 0x29, 0x0F, 0xAA, 0xBD, 0x30, 0x10, 0x8D, 0x01, 0xD4,
		0xA9, 0x21, 0x8D, 0x04, 0xD4, 0xA9, 0x0F, 0x8D, 0x18, 0xD4, 0xE6, 0xFB, 0x60,
	})
	for i := 0; i < 16; i++ {
		data[0x30+i] = byte(0x10 + 3*i)
	}
	return sidSpec{load: 0x1000, init: 0x1000, play: 0x1010, songs: 1, data: data, title: "Reloc test", author: "PageZero"}
}

func TestRealSidreloc(t *testing.T) {
	exe := os.Getenv("PAGEZERO_SIDRELOC")
	if exe == "" {
		t.Skip("set PAGEZERO_SIDRELOC to the sidreloc program")
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "a.sid")
	orig := relocTune().bytes()
	if err := os.WriteFile(in, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, RelocName("a.sid", 0x20))
	res, err := Relocate(context.Background(), exe, in, out, 0x20)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("sidreloc says: %q", res.Output)
	if res.Info.Load != 0x2000 || res.Info.Init>>8 != 0x20 || res.Info.Play>>8 != 0x20 {
		t.Errorf("%+v", res.Info)
	}
	moved, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(moved[res.Info.Skip:], orig[0x7C:]) {
		t.Error("the program was not changed")
	}
	// The same register writes, frame by frame, 64 frames.
	want := playedWrites(t, orig, 64)
	got := playedWrites(t, moved, 64)
	if len(want[5]) == 0 {
		t.Fatal("the original writes nothing")
	}
	for f := range want {
		if len(got[f]) != len(want[f]) {
			t.Fatalf("frame %d: %v, want %v", f, got[f], want[f])
		}
		for i := range want[f] {
			if got[f][i] != want[f][i] {
				t.Fatalf("frame %d: %v, want %v", f, got[f], want[f])
			}
		}
	}
	// Another page.
	out2 := filepath.Join(dir, "b.sid")
	if res, err := Relocate(context.Background(), exe, in, out2, 0x4A); err != nil || res.Info.Load != 0x4A00 {
		t.Errorf("page $4A: %v", err)
	}
	// A tune that writes outside its range ($0340, $0341) makes sidreloc exit
	// with 32 added: that is a success with a warning, not a failure.
	in3 := filepath.Join(dir, "c.sid")
	if err := os.WriteFile(in3, goodTune().bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	res3, err := Relocate(context.Background(), exe, in3, filepath.Join(dir, "c-2000.sid"), 0x20)
	t.Logf("tune with writes outside its range: err %v, output %q", err, func() string {
		if res3 != nil {
			return res3.Output
		}
		return ""
	}())
	// A file that is not a tune is refused with the reason of the manual.
	bad := filepath.Join(dir, "d.sid")
	if err := os.WriteFile(bad, []byte("not a sid file at all, not a sid file at all"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = Relocate(context.Background(), exe, bad, filepath.Join(dir, "d-2000.sid"), 0x20)
	var rf *RelocFailed
	if !errors.As(err, &rf) {
		t.Fatalf("%v", err)
	}
	t.Logf("bad file: %v, output %q", err, rf.Output)
}

// GoatTracker 2's gt2reloc (built from the 2.77 source without its user
// interface), run through Export with the default arguments, and the tune
// played in the engine:
//
//	PAGEZERO_GT2RELOC=/path/gt2reloc PAGEZERO_GT_SONG=/path/song.sng go test ./internal/music -run RealGT2 -v
func TestRealGT2Reloc(t *testing.T) {
	exe, song := os.Getenv("PAGEZERO_GT2RELOC"), os.Getenv("PAGEZERO_GT_SONG")
	if exe == "" || song == "" {
		t.Skip("set PAGEZERO_GT2RELOC and PAGEZERO_GT_SONG (a .sng file)")
	}
	s := settings.Default()
	s.Trackers[settings.TrackerGoatTracker] = settings.Tracker{Exporter: exe}
	out := filepath.Join(t.TempDir(), "song.sid")
	text, err := Export(context.Background(), s, settings.TrackerGoatTracker, song, out)
	if err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	in, err := Read(out)
	if err != nil {
		t.Fatal(err)
	}
	if in.Play == 0 || in.Songs < 1 {
		t.Errorf("%+v", in)
	}
	b, _ := os.ReadFile(out)
	n := 0
	for _, f := range playedWrites(t, b, 100) {
		n += len(f)
	}
	if n < 100 {
		t.Errorf("the tune made %d register writes in 100 frames", n)
	}
	t.Logf("%q: load $%04X, init $%04X, play $%04X, %d writes in 100 frames", in.Title, in.Load, in.Init, in.Play, n)
}

// CheeseCutter's ct2util needs a D compiler to build (none here); its command
// line is from its manual page and source. This test runs it when it is built:
//
//	PAGEZERO_CT2UTIL=/path/ct2util PAGEZERO_CT_SONG=/path/song.ct go test ./internal/music -run RealCT2 -v
func TestRealCT2Util(t *testing.T) {
	exe, song := os.Getenv("PAGEZERO_CT2UTIL"), os.Getenv("PAGEZERO_CT_SONG")
	if exe == "" || song == "" {
		t.Skip("set PAGEZERO_CT2UTIL and PAGEZERO_CT_SONG (a .ct file)")
	}
	s := settings.Default()
	s.Trackers[settings.TrackerCheeseCutter] = settings.Tracker{Exporter: exe}
	out := filepath.Join(t.TempDir(), "song.sid")
	text, err := Export(context.Background(), s, settings.TrackerCheeseCutter, song, out)
	if err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	in, err := Read(out)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(out)
	n := 0
	for _, f := range playedWrites(t, b, 100) {
		n += len(f)
	}
	if n < 100 {
		t.Errorf("the tune made %d register writes in 100 frames", n)
	}
	t.Logf("%q: load $%04X, init $%04X, play $%04X, %d songs, %d writes in 100 frames", in.Title, in.Load, in.Init, in.Play, in.Songs, n)
}

// The default arguments of the exporters, as the command line they make.
func TestExporterCommandLines(t *testing.T) {
	for id, want := range map[string]string{
		"goattracker":  "/p/a.sng /p/a.sid",
		"cheesecutter": "sid /p/a.ct -o /p/a.sid",
	} {
		info, ok := TrackerByID(id)
		if !ok {
			t.Fatal(id)
		}
		song := "/p/a.sng"
		out := "/p/a.sid"
		if id == "cheesecutter" {
			song = "/p/a.ct"
		}
		if got := strings.Join(expand(info.ExportArgs, song, out), " "); got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
	if sw, _ := TrackerByID("sidwizard"); len(sw.ExportArgs) != 0 {
		t.Error("SID-Wizard has no command-line exporter")
	}
}
