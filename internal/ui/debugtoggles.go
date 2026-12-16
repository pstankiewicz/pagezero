package ui

import (
	"pagezero/internal/ide"
	"pagezero/internal/settings"
)

// The Live preview and Auto-apply on save toggles: commands of the Debug
// menu and the palette that write the setting (the Settings dialog shows
// the same keys).

// undoLastStep goes back to the stop before the current one.
func (s *state) undoLastStep() {
	if why := s.rewindRefusal(); why != "" {
		s.status = why
		return
	}
	if err := s.ctl.Debug().UndoLastStep(); err != nil {
		s.status = s.rewindErrText(err)
	}
}

// toggleLivePreview turns the live preview of the Memory and Screen tabs on
// or off and says what it does.
func (s *state) toggleLivePreview() {
	if s.cfg == nil {
		return
	}
	_, was := s.uiFlags()
	on := !was
	if err := settings.SetDebugLivePreview(s.cfg.SettingsPath(), on); err != nil {
		s.status = s.tr.TF("settings_failed", map[string]any{"Err": s.errText(err)})
		return
	}
	s.uiFlagsSet(nil, &on)
	if s.dbg != nil {
		s.dbg.liveHz = s.userSettings().Debug.LiveHz()
		s.dbg.memMoved = true
	}
	if on {
		s.status = s.tr.T("status_live_preview_on")
	} else {
		s.status = s.tr.T("status_live_preview_off")
	}
}

// toggleApplyOnSave turns Apply Changes on every save on or off.
func (s *state) toggleApplyOnSave() {
	if s.cfg == nil {
		return
	}
	on := !s.userSettings().Run.HotReloadOnSave
	if err := settings.SetRunHotReloadOnSave(s.cfg.SettingsPath(), on); err != nil {
		s.status = s.tr.TF("settings_failed", map[string]any{"Err": s.errText(err)})
		return
	}
	s.sbar.autoApply, s.sbar.autoApplyRead = on, true
	if on {
		s.status = s.tr.T("status_apply_on_save_on")
	} else {
		s.status = s.tr.T("status_apply_on_save_off")
	}
}

// autoApplyOn says [run] hot_reload_on_save is on. The settings file is read
// once and again whenever a session starts or the toggle changes it, not in
// every frame.
func (s *state) autoApplyOn() bool {
	if !s.sbar.autoApplyRead {
		s.sbar.autoApply, s.sbar.autoApplyRead = s.userSettings().Run.HotReloadOnSave, true
	}
	return s.sbar.autoApply
}

// autoApplySeg is the status bar's chip while Apply Changes runs on every
// save; ok is false when it is off.
func (s *state) autoApplySeg() (sbSeg, bool) {
	if s.ws.Project == nil || !s.autoApplyOn() {
		return sbSeg{}, false
	}
	return sbSeg{
		id: "autoapply", text: s.tr.T("sb_auto_apply"), keep: 3,
		tip: s.tr.T("sb_auto_apply_tip"), keys: s.shortcut(ide.CmdApplyOnSave),
		act: func() { s.disp.Do(ide.CmdApplyOnSave) },
	}, true
}
