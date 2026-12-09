package ui

import (
	"path/filepath"
	"strings"

	"pagezero/internal/lang/rascal"
	"pagezero/internal/langedit"
	"pagezero/internal/toolchain"
)

// rascalCheckOnSave runs the light syntax check of Turbo Rascal on a saved
// .ras or .tru file. It is PageZero's own check (no TRSE runs), so it needs
// no trusted folder; its messages join the problems like the check of C.
func (s *state) rascalCheckOnSave(od *openDoc) {
	ext := strings.ToLower(filepath.Ext(od.doc.Path))
	if ext != ".ras" && ext != ".tru" {
		return
	}
	if od.doc.Buf.Len() > langedit.MaxLiveChars {
		s.csShowCheck(od, nil)
		return
	}
	var diags []toolchain.Diagnostic
	for _, d := range rascal.Check(od.doc.Buf.Bytes()) {
		sev := toolchain.Error
		if d.Warning {
			sev = toolchain.Warning
		}
		msg := s.rascalMessage(d)
		diags = append(diags, toolchain.Diagnostic{Line: d.Line, Col: d.Col, Severity: sev, Message: msg, Tool: "rascal"})
	}
	s.csShowCheck(od, diags)
}

// rascalMessage translates a finding of the check.
func (s *state) rascalMessage(d rascal.Diag) string {
	args := map[string]any{"Value": d.Arg}
	switch d.Key {
	case rascal.KeyUnterminatedString:
		return s.tr.T("rascal_unterminated_string")
	case rascal.KeyUnterminatedComment:
		return s.tr.T("rascal_unterminated_comment")
	case rascal.KeyEndWithoutBegin:
		return s.tr.T("rascal_end_without_begin")
	case rascal.KeyMissingEnd:
		return s.tr.TF("rascal_missing_end", args)
	case rascal.KeyMissingSemicolon:
		return s.tr.T("rascal_missing_semicolon")
	case rascal.KeyUnknownDirective:
		return s.tr.TF("rascal_unknown_directive", args)
	}
	return d.Message
}
