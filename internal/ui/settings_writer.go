package ui

import (
	"time"

	"pagezero/internal/settings"
)

// saveSetting is the one way the UI changes the settings file (ux-principles
// 3.3: the UI thread never waits on the disk). It runs on the UI thread:
//
//   - patch changes the in-memory snapshot at once, so every reader (menu
//     check marks, cmdState, the dialogs) shows the new value in this frame;
//   - write runs on a goroutine, after the writes queued before it, so the
//     file gets the changes in the order they were made;
//   - when write fails, revert puts the caller's own state back, the snapshot
//     is read from the file again and the error is shown in the status line.
//
// patch, revert and done may be nil. done runs on the UI thread when the
// write has ended, with its error.
func (s *state) saveSetting(patch func(*settings.Settings), write func() error, revert func(), done func(error)) {
	h := &s.hw
	h.mu.Lock()
	if patch != nil {
		patch(&h.snap)
		h.snapOK = true
		h.ntsc, h.livePrev = h.snap.Emulator.NTSC(), h.snap.Debug.LivePreview
		h.hotReload = h.snap.Run.HotReloadOnSave
		on := h.snap.Debug
		on.LivePreview = true
		h.liveHzOn = on.LiveHz()
	}
	h.gen++
	h.pend++
	prev, fin := h.wlast, make(chan struct{})
	h.wlast = fin
	h.mu.Unlock()
	s.bg(func() func() {
		if prev != nil {
			<-prev
		}
		err := func() error {
			defer close(fin)
			return write()
		}()
		return func() {
			h.mu.Lock()
			h.pend--
			h.mu.Unlock()
			if err != nil {
				if revert != nil {
					revert()
				}
				s.status = s.tr.TF("error_settings", map[string]any{"Err": s.fileEditErr(err)})
			}
			s.hwInvalidate() // tool checks follow the file; a failed write is read back
			if done != nil {
				done(err)
			}
		}
	})
}

// snapshotSet makes set, read from the file after an edit by hand, the
// snapshot. A queued write of our own is newer than the file and wins.
func (s *state) snapshotSet(set settings.Settings) {
	h := &s.hw
	h.mu.Lock()
	if h.pend == 0 {
		h.snap, h.snapOK = set, true
		h.ntsc, h.livePrev = set.Emulator.NTSC(), set.Debug.LivePreview
		h.hotReload = set.Run.HotReloadOnSave
	}
	h.at = time.Time{}
	h.gen++
	h.mu.Unlock()
}
