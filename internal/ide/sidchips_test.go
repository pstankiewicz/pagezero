package ide

import (
	"errors"
	"slices"
	"testing"

	"pagezero/internal/music"
)

// psid4 is a PSID version 4 file with a second and a third SID chip, at the
// given header bytes ($D420 is 0x42).
func psid4(second, third byte) []byte {
	b := make([]byte, 0x7C)
	copy(b, "PSID")
	b[5], b[7] = 4, 0x7C
	b[8], b[9] = 0x10, 0x00 // load $1000
	b[10], b[11] = 0x10, 0x00
	b[12], b[13] = 0x10, 0x03
	b[15], b[17] = 1, 1
	copy(b[0x16:], "Chips")
	b[0x7A], b[0x7B] = second, third
	return append(b, 0x60, 0x60, 0x60, 0x60, 0x60) // init and play: rts
}

const sidProject = "sid_chips = [0xDE00]\n" + basicProject + "\n[[music]]\nfile = \"t.sid\"\n"

// A run starts VICE with the extra chips of the project's setting and of its
// tunes' headers, with no option typed by hand.
func TestRunGivesVICETheProjectsSIDChips(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n", "t.sid": string(psid4(0x42, 0x44))}, sidProject)
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	cfg := <-r.launches
	if want := []uint16{0xDE00, 0xD420, 0xD440}; !slices.Equal(cfg.SIDChips, want) {
		t.Fatalf("chips %x, want %x", cfg.SIDChips, want)
	}
	if len(cfg.ExtraArgs) != 0 {
		t.Errorf("extra args %v", cfg.ExtraArgs)
	}
}

func TestRunWithoutExtraChips(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	if cfg := <-r.launches; len(cfg.SIDChips) != 0 {
		t.Fatalf("chips %x", cfg.SIDChips)
	}
}

func TestRunRefusesMoreChipsThanVICEHas(t *testing.T) {
	toml := "sid_chips = [0xD520, 0xD540]\n" + basicProject + "\n[[music]]\nfile = \"t.sid\"\n"
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n", "t.sid": string(psid4(0x42, 0x44))}, toml)
	r.start(true)
	st := r.wait("refused", idle)
	var ce *music.ChipError
	if st.Kind != KindBadSIDChips || !errors.As(st.Err, &ce) || !ce.Many || ce.Count != 4 {
		t.Fatalf("status %+v", st)
	}
}
