package ui

import (
	"os"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"pagezero/internal/settings"
)

// Two failed writes in a row leave the dialog equal to the file.
func TestSettingsDialogEqualsFileAfterTwoFailedWrites(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	s.openSettings()
	h.settleSettings()
	before := s.setd.set
	path := s.cfg.SettingsPath()
	os.Remove(path)
	if err := os.MkdirAll(path, 0o700); err != nil { // every write now fails
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		s.settingsSelect(settingsRowOf(t, s, setSound))
		s.settingsToggle(s.setd.sel)
	}
	h.settleSettings()
	if !reflect.DeepEqual(s.setd.set, before) {
		t.Fatalf("dialog differs from the file after two failed writes:\n%+v\n%+v", s.setd.set, before)
	}
}

// A write queued before the window closes is finished by the close.
func TestSettingsFlushWaitsForPendingWrite(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	var done atomic.Bool
	s.saveSetting(nil, func() error {
		time.Sleep(150 * time.Millisecond)
		done.Store(true)
		return nil
	}, nil, nil)
	s.settingsFlush(time.Second)
	if !done.Load() {
		t.Fatal("the write had not finished after the flush")
	}
	// A real toggle reaches the file.
	s.toggleLivePreview()
	s.settingsFlush(time.Second)
	set, _, err := settings.Load(s.cfg.SettingsPath())
	if err != nil || !set.Debug.LivePreview {
		t.Fatalf("toggle not in the file: %v %+v", err, set.Debug)
	}
}

// A panic in the write function becomes an error; h.pend stays balanced and
// later writes still run.
func TestSaveSettingRecoversWritePanic(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	var got error
	called := false
	s.saveSetting(nil, func() error { panic("boom") }, nil, func(err error) { got, called = err, true })
	h.waitFor("the failed write", func() bool { h.frame(); return called })
	if got == nil {
		t.Fatal("a panic was not turned into an error")
	}
	if s.hw.pend != 0 {
		t.Fatalf("pend = %d, want 0", s.hw.pend)
	}
	ran := false
	s.saveSetting(nil, func() error { return nil }, nil, func(error) { ran = true })
	h.waitFor("the next write", func() bool { h.frame(); return ran })
}
