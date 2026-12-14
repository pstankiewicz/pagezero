package ui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"pagezero/internal/project"
)

// numbered is the one style of a free name made from a taken one: the number
// goes on the stem, before the extension (hero.prg, hero-2.prg, hero-3.prg;
// n below 2 gives the name itself).
func numbered(stem, ext string, n int) string {
	if n < 2 {
		return stem + ext
	}
	return stem + "-" + strconv.Itoa(n) + ext
}

// freeName returns the first of name-2, name-3, ... (before the extension)
// that does not exist, or "" when the first 99 are taken.
func freeName(abs string) string {
	ext := filepath.Ext(abs)
	stem := strings.TrimSuffix(abs, ext)
	for i := 2; i < 100; i++ {
		c := numbered(stem, ext, i)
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
		s.status = s.tr.TF("error_save", map[string]any{"Name": text, "Err": s.osErrText(err)})
		return
	}
	s.confirmReplace(abs, own, do)
}

// confirmReplace is withOutPath for a path that is resolved already.
func (s *state) confirmReplace(abs, own string, do func(abs string)) {
	// run writes the file and then refreshes a tab that shows it.
	run := func(p string) {
		if msg := s.writeBlocked(p); msg != "" {
			s.status = msg
			return
		}
		do(p)
		s.docReloaded(p)
	}
	if own != "" && sameFile(abs, own) {
		do(abs)
		return
	}
	if _, err := os.Lstat(abs); err != nil {
		run(abs)
		return
	}
	btns := []modalBtn{
		{label: s.tr.T("btn_cancel"), cancel: true, def: true},
		{label: s.tr.T("btn_replace"), danger: true, act: func() { run(abs) }},
	}
	if alt := freeName(abs); alt != "" {
		btns = append(btns, modalBtn{label: s.tr.TF("btn_use_name", map[string]any{"Name": filepath.Base(alt)}), act: func() { run(alt) }})
	}
	s.showModal(s.tr.T("modal_replace_title"),
		s.tr.TF("modal_replace_msg", map[string]any{"Name": filepath.Base(abs)}), btns...)
}

// setExists returns the first file of the set base+suffix that exists, or "".
func setExists(base string, suffixes []string) string {
	for _, sf := range suffixes {
		if _, err := os.Lstat(base + sf); err == nil {
			return base + sf
		}
	}
	return ""
}

// freeSetBase returns base-2, base-3, ... (the first for which no file of the
// set exists), or "" when the first 99 are taken. The number goes on the
// stem, so every file keeps its own suffix: hero-2_chars.bin.
func freeSetBase(base string, suffixes []string) string {
	for i := 2; i < 100; i++ {
		c := numbered(base, "", i)
		if setExists(c, suffixes) == "" {
			return c
		}
	}
	return ""
}

// confirmReplaceSet is confirmReplace for a set of files named base+suffix.
// It asks once when any file of the set exists, naming the first one found.
// Use another name picks a base free for the whole set, and do gets the base
// that was chosen.
func (s *state) confirmReplaceSet(base string, suffixes []string, do func(base string)) {
	// run writes the set and then refreshes the tabs that show its files.
	run := func(b string) {
		for _, sf := range suffixes {
			if msg := s.writeBlocked(b + sf); msg != "" {
				s.status = msg
				return
			}
		}
		do(b)
		for _, sf := range suffixes {
			s.docReloaded(b + sf)
		}
	}
	hit := setExists(base, suffixes)
	if hit == "" {
		run(base)
		return
	}
	btns := []modalBtn{
		{label: s.tr.T("btn_cancel"), cancel: true, def: true},
		{label: s.tr.T("btn_replace"), danger: true, act: func() { run(base) }},
	}
	if alt := freeSetBase(base, suffixes); alt != "" {
		btns = append(btns, modalBtn{label: s.tr.TF("btn_use_name", map[string]any{"Name": filepath.Base(alt)}), act: func() { run(alt) }})
	}
	s.showModal(s.tr.T("modal_replace_title"),
		s.tr.TF("modal_replace_set_msg", map[string]any{"Name": filepath.Base(hit)}), btns...)
}

// tileSetSuffixes are the names of every file a tile/charset export can write
// (the raw parts and the include files of both dialect families).
func tileSetSuffixes() []string {
	var out []string
	for _, tp := range project.TileParts {
		out = append(out, tp.Suffix)
	}
	return append(out, project.IncludeExt(""), project.IncludeExt("c"))
}
