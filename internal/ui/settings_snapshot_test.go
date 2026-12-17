package ui

import (
	"time"

	"pagezero/internal/settings"
)

// settingsNow reads the settings file and makes it the snapshot at once, as
// the background reload does a moment after a hand edit of the file.
func (s *state) settingsNow() {
	s.hwSubscribe()
	set, _, err := settings.Load(s.cfg.SettingsPath())
	if err != nil {
		return
	}
	s.hw.mu.Lock()
	s.hw.snap, s.hw.snapOK = set, true
	s.hw.ntsc, s.hw.livePrev = set.Emulator.NTSC(), set.Debug.LivePreview
	s.hw.hotReload = set.Run.HotReloadOnSave
	s.hw.at = time.Now()
	s.hw.mu.Unlock()
}

// pumpBg runs the finished background jobs until done reports true or two
// seconds pass (the file recheck reads off the UI thread).
func (s *state) pumpBg(done func() bool, limit ...time.Duration) {
	d := 2 * time.Second
	if len(limit) > 0 {
		d = limit[0]
	}
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(time.Millisecond) {
		s.pollPack()
		if done() {
			return
		}
	}
}

// pumpFor runs the finished background jobs for d.
func (s *state) pumpFor(d time.Duration) {
	s.pumpBg(func() bool { return false }, d)
}

// flushSettings waits until the queued settings writes have reached the file.
func (s *state) flushSettings() { s.settleBg() }

// settleBg runs the UI side of every background job until none is left and
// no settings write is queued or running. Jobs started by a finished job
// (a check that saves a setting, a write that reports back) count too, so
// nothing is read before the chain has ended.
func (s *state) settleBg() {
	s.pumpBg(func() bool {
		s.hw.mu.Lock()
		defer s.hw.mu.Unlock()
		return s.pk.jobs.Load() == 0 && s.hw.pend == 0
	}, 5*time.Second)
}
