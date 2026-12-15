package ui

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"

	"pagezero/internal/editor/view"
	"pagezero/internal/ide"
	"pagezero/internal/search"
	"pagezero/internal/symidx"
)

// renameJob is a project-wide search for a rename, running in a goroutine; the
// frame picks the result up. step 1 asks for the new name afterwards, step 2
// asks to confirm.
type renameJob struct {
	step         int
	line         int // the line of the caret (0-based), where a local label is looked for
	off          int // the byte offset of the caret, where a BASIC variable is looked for
	rel, lang    string
	old, newName string
	label        string // the New-name prompt, to ask again after a refusal
	ch           chan renameResult
}

type renameResult struct {
	plan *ide.RenamePlan
	err  error
}

// askRename is the command Rename Symbol: it checks the name at the caret,
// asks for the new name in the strip below the editor, shows how many uses in
// how many files change, and applies the rename after a confirmation.
func (s *state) askRename() {
	t := s.fgroup().cur()
	if t == nil || t.od == nil {
		return
	}
	od := t.od
	lang := symidx.LangOf(od.doc.Path)
	word := symWordAt(od, t.ed.CaretOffset())
	basicRename := lang == symidx.LangBasic && od.doc.Buf.Len() <= symidx.MaxFileBytes
	if basicRename {
		_, basicRename = ide.BasicRenameDialect(od.doc.Path, od.doc.Buf.Bytes(), s.machineProfile())
	}
	if !ide.RenameSupported(lang) && !basicRename {
		s.renameUnsupported(lang, word)
		return
	}
	if word == "" && !basicRename {
		s.status = s.tr.T("rename_no_name")
		return
	}
	x := s.symIndex()
	rel := s.symRel(od.doc.Path)
	if x == nil || rel == "" {
		s.status = s.tr.T("rename_err_project")
		return
	}
	if done, _ := x.Done(); !done {
		s.status = s.tr.T("palette_indexing")
		return
	}
	line, _ := od.doc.Buf.LineOf(t.ed.CaretOffset())
	s.startRename(&renameJob{step: 1, line: line, off: t.ed.CaretOffset(), rel: rel, lang: lang, old: word})
}

// renameSources are the files of the program of rel; the text of an open
// buffer stands in for its file.
func (s *state) renameSources(x *ide.SymbolIndex, rel, lang string) []ide.RefSource {
	files := x.Component(rel)
	if lang == symidx.LangBasic {
		// BASIC has no includes: every BASIC file of the project, with the
		// one of the caret first.
		files = []string{rel}
		for _, f := range x.FilesOfLang(lang) {
			if foldRel(f) != foldRel(rel) {
				files = append(files, f)
			}
		}
	}
	open := map[string][]byte{}
	for _, d := range s.docs {
		if r := s.symRel(d.doc.Path); r != "" && d.doc.Buf.Len() <= symidx.MaxFileBytes {
			open[foldRel(r)] = d.doc.Buf.Bytes()
		}
	}
	srcs := make([]ide.RefSource, 0, len(files))
	for _, f := range files {
		srcs = append(srcs, ide.RefSource{Rel: f, Data: open[foldRel(f)]})
	}
	return srcs
}

func (s *state) startRename(j *renameJob) {
	x := s.symIndex()
	if x == nil {
		return
	}
	srcs := s.renameSources(x, j.rel, j.lang)
	j.ch = make(chan renameResult, 1)
	s.renJob = j
	wake := s.wake
	mach := s.machineProfile()
	go func() {
		defer func() {
			if r := recover(); r != nil {
				j.ch <- renameResult{err: errors.New("rename failed")}
				if wake != nil {
					wake()
				}
			}
		}()
		var p *ide.RenamePlan
		var err error
		if j.lang == symidx.LangBasic {
			p, err = ide.PlanBasicRename(x, srcs, j.rel, mach, j.off, j.newName)
		} else {
			p, err = ide.PlanRenameAt(x, srcs, j.rel, j.lang, j.old, j.newName, j.line)
		}
		j.ch <- renameResult{p, err}
		if wake != nil {
			wake()
		}
	}()
	s.status = s.tr.TF("rename_searching", map[string]any{"Name": j.old})
}

// renameFrame continues a rename when its search is done; it costs a channel
// poll while one is under way.
func (s *state) renameFrame() {
	j := s.renJob
	if j == nil {
		return
	}
	select {
	case r := <-j.ch:
		s.renJob = nil
		if r.err != nil {
			s.refuseRename(r.err, j)
			return
		}
		s.status = ""
		if j.step == 1 {
			s.askRenameName(j, r.plan)
		} else {
			s.confirmRename(r.plan)
		}
	default:
	}
}

// askRenameName opens the strip with the old name filled in.
func (s *state) askRenameName(j *renameJob, p *ide.RenamePlan) {
	old := j.old
	if p.Lang == symidx.LangBasic {
		old = p.Old
	}
	label := s.tr.TF("rename_prompt", map[string]any{"Name": old, "Count": len(p.Refs), "Files": len(p.Files)})
	s.ask(label, old, nil, func(text string) {
		s.startRename(&renameJob{step: 2, line: j.line, off: j.off, rel: j.rel, lang: j.lang, old: old, newName: text, label: label})
	})
}

// confirmRename shows what the rename changes and waits for a yes.
func (s *state) confirmRename(p *ide.RenamePlan) {
	closed := 0
	for _, f := range p.Files {
		if s.docByPath(s.renameAbs(f)) == nil {
			closed++
		}
	}
	msg := s.tr.TF("rename_confirm", map[string]any{"Old": p.Old, "New": p.New, "Count": len(p.Refs), "Files": len(p.Files), "Closed": closed})
	if len(p.Aliases) > 0 {
		msg += " " + s.tr.TF("rename_basic_aliases", map[string]any{"Old": p.Old, "Others": strings.Join(p.Aliases, ", "), "New": p.New})
	}
	s.showModalList(s.tr.T("rename_confirm_title"), msg,
		s.renameRows(p),
		modalBtn{label: s.tr.T("rename_btn"), act: func() { s.applyRename(p) }, def: true},
		modalBtn{label: s.tr.T("btn_cancel"), cancel: true})
}

// renamePreviewMax is how many uses the confirmation lists; the rest is
// summed up in one line.
const renamePreviewMax = 200

// renameRows lists the uses a rename changes: file:line, then the line with
// the old name marked. At most renamePreviewMax rows, then "and K more".
func (s *state) renameRows(p *ide.RenamePlan) []modalRow {
	n := min(len(p.Refs), renamePreviewMax)
	rows := make([]modalRow, 0, n+1)
	for _, r := range p.Refs[:n] {
		row := modalRow{prefix: r.File + ":" + strconv.Itoa(r.Line+1) + "  ", text: r.Text}
		if i := wordIndex(r.Text, p.Old); i >= 0 {
			row.hl = [2]int{i, i + len(p.Old)}
		}
		rows = append(rows, row)
	}
	if more := len(p.Refs) - n; more > 0 {
		rows = append(rows, modalRow{text: s.tr.TF("rename_more", map[string]any{"Count": more})})
	}
	return rows
}

// wordIndex is the byte index of the first whole-word use of name in line
// (ASCII case folded: BASIC names ignore case), or -1. It is linear.
func wordIndex(line, name string) int {
	isw := func(c byte) bool {
		return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	if name == "" {
		return -1
	}
	for i := 0; i+len(name) <= len(line); i++ {
		if !strings.EqualFold(line[i:i+len(name)], name) {
			continue
		}
		if i > 0 && isw(line[i-1]) || i+len(name) < len(line) && isw(line[i+len(name)]) {
			continue
		}
		return i
	}
	return -1
}

func (s *state) renameAbs(rel string) string {
	x := s.symIndex()
	if x == nil {
		return ""
	}
	return filepath.Join(x.Root(), filepath.FromSlash(rel))
}

// applyRename changes the open buffers (one undo step each) and writes the
// other files.
func (s *state) applyRename(p *ide.RenamePlan) {
	x := s.symIndex()
	if x == nil {
		return
	}
	n, files, skipped := 0, 0, 0
	u := s.beginBulk("rename", x.Root(), false)
	for _, f := range p.Files {
		abs := s.renameAbs(f)
		if od := s.docByPath(abs); od != nil {
			if c := renameBuffer(od.ed, p, f); c > 0 {
				n, files = n+c, files+1
				u.addDoc(od)
			} else {
				skipped++
			}
			continue
		}
		before, _ := search.ReadRaw(x.Root(), f)
		c, err := p.RewriteFile(x.Root(), f)
		if err != nil {
			skipped++
			continue
		}
		if after, e := search.ReadRaw(x.Root(), f); e == nil && before != nil {
			u.addFile(f, before, search.Sum(after))
		} else {
			u.lost++
		}
		x.UpdateFile(f)
		n, files = n+c, files+1
	}
	args := map[string]any{"Old": p.Old, "New": p.New, "Count": n, "Files": files, "Skipped": skipped}
	if skipped > 0 {
		s.bulkToast(s.tr.TF("rename_done_skipped", args))
		return
	}
	s.bulkToast(s.tr.TF("rename_done", args))
}

// renameBuffer replaces the uses in an open buffer as one undo step. It
// returns 0 when the buffer no longer holds the old name where it was found.
func renameBuffer(ed *view.Editor, p *ide.RenamePlan, file string) int {
	data := ed.Buf.Bytes()
	spans, ok := p.Spans(file, data)
	if !ok {
		return 0
	}
	rs := make([]search.Replacement, len(spans))
	for i, sp := range spans {
		rs[i] = search.Replacement{Start: sp[0], End: sp[1], Text: []byte(p.New)}
	}
	return ed.ReplaceSpans(rs)
}

// renameReplaceAct is the toast action that opens Replace in Files with the
// word already in the Find field; nil when there is no project or no word.
func (s *state) renameReplaceAct(lang, word string) []toastAct {
	if word == "" || s.exp.rootPath() == "" {
		return nil
	}
	return []toastAct{{label: s.tr.T("rename_open_replace"), primary: true, act: func() {
		s.openFind(true, true)
		// Whole word, so renaming I or A leaves the keywords and the
		// other names alone; BASIC ignores case.
		if lang == symidx.LangBasic {
			s.fb.opts.Word, s.fb.opts.Case = true, false
		}
		s.fb.find.SetText(word)
		s.findChanged()
	}}}
}

// renameUnsupported says Rename Symbol does not work in this language (BASIC
// has its own message) and offers Replace in Files with the word at the caret
// already in the Find field.
func (s *state) renameUnsupported(lang, word string) {
	if lang == symidx.LangBasic {
		s.status = s.tr.T("rename_err_basic_dialect")
	} else {
		s.status = s.tr.T("rename_err_lang")
	}
	s.notify(notice{kind: toastInfo, key: "rename_lang", text: s.status, acts: s.renameReplaceAct(lang, word)})
}

// refuseRename shows why a rename was refused. A refusal of the typed name
// opens the New-name strip again with the name kept and the reason under it;
// otherwise the reason is a toast, with Replace in Files where that is the
// way out.
func (s *state) refuseRename(err error, j *renameJob) {
	msg := s.renameRefusal(err, j)
	s.status = msg
	if j.step == 2 && j.label != "" && !errors.Is(err, ide.ErrRenameDialect) && !errors.Is(err, ide.ErrRenameUnknown) && !errors.Is(err, ide.ErrRenameLang) {
		s.ask(j.label, j.newName, nil, func(text string) {
			s.startRename(&renameJob{step: 2, line: j.line, off: j.off, rel: j.rel, lang: j.lang, old: j.old, newName: text, label: j.label})
		})
		s.gfx.ask.hint = msg
		return
	}
	var acts []toastAct
	if j.lang == symidx.LangBasic && (errors.Is(err, ide.ErrRenameDialect) || errors.Is(err, ide.ErrRenameSigChars)) {
		acts = s.renameReplaceAct(j.lang, j.old)
	}
	s.notify(notice{kind: toastWarning, key: "rename_refused", text: msg, acts: acts})
}

// renameRefusal is the message for a refused rename.
func (s *state) renameRefusal(err error, j *renameJob) string {
	a := map[string]any{"Name": j.old, "New": j.newName, "Max": ide.MaxWordRefs}
	if j.lang == symidx.LangBasic && errors.Is(err, ide.ErrRenameUnknown) {
		return s.tr.T("rename_err_basic_unknown")
	}
	switch {
	case errors.Is(err, ide.ErrRenameDialect):
		return s.tr.T("rename_err_basic_dialect")
	case errors.Is(err, ide.ErrRenameReserved):
		return s.tr.TF("rename_err_basic_reserved", a)
	case errors.Is(err, ide.ErrRenameKeyword):
		return s.tr.TF("rename_err_basic_keyword", a)
	case errors.Is(err, ide.ErrRenameSigChars):
		return s.tr.TF("rename_err_basic_sigchars", a)
	case errors.Is(err, ide.ErrRenameUnsure):
		return s.tr.TF("rename_err_basic_unsure", a)
	case errors.Is(err, ide.ErrRenameMerges):
		return s.tr.TF("rename_err_basic_merges", a)
	case errors.Is(err, ide.ErrRenameLang):
		return s.tr.T("rename_err_lang")
	case errors.Is(err, ide.ErrRenameLocal):
		return s.tr.TF("rename_err_local", a)
	case errors.Is(err, ide.ErrRenameScope):
		return s.tr.TF("rename_err_scope", a)
	case errors.Is(err, ide.ErrRenameUnknown):
		return s.tr.TF("rename_err_unknown", a)
	case errors.Is(err, ide.ErrRenameAmbiguous):
		return s.tr.TF("rename_err_ambiguous", a)
	case errors.Is(err, ide.ErrRenameBadName):
		return s.tr.TF("rename_err_badname", a)
	case errors.Is(err, ide.ErrRenameExists):
		return s.tr.TF("rename_err_exists", a)
	case errors.Is(err, ide.ErrRenameSame):
		return s.tr.T("rename_err_same")
	case errors.Is(err, ide.ErrRenameTooMany):
		return s.tr.TF("rename_err_toomany", a)
	case errors.Is(err, ide.ErrRenameQualified):
		return s.tr.TF("rename_err_qualified", a)
	}
	return s.tr.T("rename_err_failed")
}
