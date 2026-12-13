package ui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// freeName returns the first of name-2, name-3, ... (before the extension)
// that does not exist, or "" when the first 99 are taken.
func freeName(abs string) string {
	ext := filepath.Ext(abs)
	stem := strings.TrimSuffix(abs, ext)
	for i := 2; i < 100; i++ {
		c := stem + "-" + strconv.Itoa(i) + ext
		if _, err := os.Lstat(c); err != nil {
			return c
		}
	}
	return ""
}

// withOutPath resolves the typed name of a file about to be written and calls
// do with its path. When the file exists already (and is not own, the file of
// the asset being saved) nothing is written without a question: Replace,
// Use another name (a free numbered one), or Cancel, which is the default.
func (s *state) withOutPath(text, own string, do func(abs string)) {
	abs, err := s.resolveOutPath(text)
	if err != nil {
		s.status = s.tr.TF("error_save", map[string]any{"Name": text, "Err": err})
		return
	}
	s.confirmReplace(abs, own, do)
}

// confirmReplace is withOutPath for a path that is resolved already.
func (s *state) confirmReplace(abs, own string, do func(abs string)) {
	if own != "" && sameFile(abs, own) {
		do(abs)
		return
	}
	if _, err := os.Lstat(abs); err != nil {
		do(abs)
		return
	}
	btns := []modalBtn{
		{label: s.tr.T("btn_cancel"), cancel: true, def: true},
		{label: s.tr.T("btn_replace"), danger: true, act: func() { do(abs) }},
	}
	if alt := freeName(abs); alt != "" {
		btns = append(btns, modalBtn{label: s.tr.TF("btn_use_name", map[string]any{"Name": filepath.Base(alt)}), act: func() { do(alt) }})
	}
	s.showModal(s.tr.T("modal_replace_title"),
		s.tr.TF("modal_replace_msg", map[string]any{"Name": filepath.Base(abs)}), btns...)
}
