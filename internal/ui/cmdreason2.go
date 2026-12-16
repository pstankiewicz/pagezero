package ui

import "pagezero/internal/ide"

// moreReason is the specific reason of the commands whose gate is a plain
// yes or no: the debug panels, the undo commands, the reference list, the
// settings-bound toggles, the PETSCII and format commands and Debug to Here.
func (s *state) moreReason(c ide.Command) string {
	t := s.fgroup().cur()
	code := t != nil && t.od != nil
	switch c {
	case ide.CmdPanelGroup1, ide.CmdPanelGroup2, ide.CmdPanelGroup3, ide.CmdPanelGroup4, ide.CmdPanelGroup5:
		return s.tr.T("why_panel_nodebug")
	case ide.CmdPanelVariables, ide.CmdPanelRegs, ide.CmdPanelStack, ide.CmdPanelDisasm, ide.CmdPanelLocals, ide.CmdPanelVars, ide.CmdPanelWatch,
		ide.CmdPanelMemory, ide.CmdPanelScreen, ide.CmdPanelGfx, ide.CmdPanelHeat, ide.CmdPanelIO, ide.CmdPanelSID, ide.CmdPanelVIC,
		ide.CmdPanelProfile, ide.CmdPanelTimeline, ide.CmdPanelCoverage, ide.CmdPanelHistory, ide.CmdPanelRewind,
		ide.CmdPanelSnapshots, ide.CmdPanelPoints:
		if s.dbg == nil {
			return s.tr.T("why_panel_nodebug")
		}
		return s.tr.T("why_panel_machine")
	case ide.CmdEditUndoBulk:
		return s.tr.T("why_no_bulk_undo")
	case ide.CmdEditUndoDelete:
		return s.tr.T("why_no_trash")
	case ide.CmdGoRefNext, ide.CmdGoRefPrev:
		return s.tr.T("why_no_refs")
	case ide.CmdLivePreview, ide.CmdApplyOnSave:
		return s.tr.T("why_no_settings")
	case ide.CmdEditPetsciiKeys, ide.CmdEditPetsciiPicker:
		if !code {
			return s.tr.T("palette_why_file")
		}
		return s.tr.T("why_petscii_lang")
	case ide.CmdEditFormat:
		if !code {
			return s.tr.T("palette_why_file")
		}
		return s.tr.T("why_format_lang")
	case ide.CmdDebugToCursor:
		if !(s.wsLoaded && s.ws.Project != nil) {
			return s.tr.T("palette_why_project")
		}
		if !s.canDebugToHere() {
			return s.tr.T("why_debug_busy")
		}
		return s.tr.T("palette_why_file")
	}
	return ""
}
