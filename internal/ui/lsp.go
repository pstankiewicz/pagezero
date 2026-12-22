package ui

import (
	"errors"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"pagezero/internal/editor/view"
	"pagezero/internal/ide"
	"pagezero/internal/lsp"
	"pagezero/internal/problems"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// The C language server (clangd). Nothing here runs until a C file is open:
// the manager is made when the first one is, and stops the server itself
// some time after the last one closed. The window keeps no timer for that: it
// looks at the server in the frames that other events cause. The one timer is
// the one-shot time.AfterFunc of lspFollowTrust (lspTrustDebounce), which only
// asks for a frame when a change of trust has to be settled.

// maxSquiggleLines bounds how many lines one multi-line diagnostic underlines.
const maxSquiggleLines = 50

type lspState struct {
	// load reads the user's settings; nil keeps the language server off
	// (tests, and runs without a config folder).
	load func() (settings.Settings, error)
	set  settings.Settings
	// mk makes the manager; nil means ide.NewClangd. Tests replace it.
	mk func(settings.Settings, ide.Workspace, func()) (*lsp.Manager, error)

	mgr *lsp.Manager
	// A change of trust of the shown file's folder waits for lspTrustDebounce.
	trustPend  bool
	trustWant  bool
	trustSince time.Time
	tried      bool // a manager was tried for the current workspace
	forRoot    string
	forProj    *project.Project

	docs    map[*openDoc]*lspDoc
	diagSeq uint64
	stat    lsp.Status
	// fail is what the server last said about its failure, as info rows of the
	// Problems panel (the raw text and the tail of its standard error); it is
	// cleared when the server is ready again.
	fail  []problems.Problem
	flags map[string]bool // project folders whose compile_flags.txt was dealt with

	reqID uint64 // the last completion request
	res   atomic.Pointer[complRes]
}

// lspDoc is what the window knows about a document the server has.
type lspDoc struct {
	path  string
	ver   uint64                  // buffer version the server was last given
	lines map[int][]view.Squiggle // 0-based line -> underlines
	probs []problems.Problem
}

type complReq struct {
	id     uint64
	od     *openDoc
	ed     *view.Editor
	ver    uint64
	caret  int
	anchor int
	auto   bool
}

type complRes struct {
	req   *complReq
	items []lsp.Item
	err   error
}

// lspEnabled reports whether the language server may be used at all.
func (s *state) lspEnabled() bool {
	return s.lsp.load != nil && s.cfg != nil && s.wsLoaded
}

// lspEnsure makes the manager when there is none; it reports whether there
// is one. A failure (no clangd found) is remembered until the workspace
// changes.
func (s *state) lspEnsure() bool {
	l := &s.lsp
	if l.mgr != nil {
		return true
	}
	if l.tried {
		return false
	}
	l.tried = true
	l.forRoot, l.forProj = s.ws.Root, s.ws.Project
	set, err := l.load()
	if err != nil {
		return false
	}
	mk := l.mk
	if mk == nil {
		mk = ide.NewClangd
	}
	m, err := mk(set, s.ws, s.wake)
	if err != nil {
		// Without a configured program a missing clangd is no news.
		if set.Tools.Clangd != "" && !errors.Is(err, ide.ErrLSPDisabled) {
			s.status = s.tr.TF("lsp_msg_cannot_start", map[string]any{"Err": s.osErrText(err)})
		}
		return false
	}
	t, _ := s.lspTrusted()
	m.SetTrusted(t)
	l.set, l.mgr = set, m
	return true
}

// lspShutdown stops the server; it runs when the process exits.
func (s *state) lspShutdown() {
	if m := s.lsp.mgr; m != nil {
		s.lsp.mgr = nil
		m.Shutdown()
	}
}

// lspPoll keeps the server in step with the open documents and takes in what
// it has said. It runs every frame and costs a look at the open documents
// when there is no C file.
func (s *state) lspPoll() {
	if !s.lspEnabled() {
		return
	}
	l := &s.lsp
	if (l.mgr != nil || l.tried) && (l.forRoot != s.ws.Root || l.forProj != s.ws.Project) {
		s.lspReset()
	}
	if l.mgr != nil {
		s.lspFollowTrust() // restarts the server when the trust changed
	}
	for _, od := range s.docs {
		path := od.doc.Path
		d := l.docs[od]
		want := path != "" && ide.IsCFile(path)
		if d != nil && (!want || d.path != path) {
			s.lspDrop(od, d)
			d = nil
		}
		if !want {
			continue
		}
		if d == nil {
			if od.doc.Buf.Len() > lsp.MaxDocBytes || !s.lspEnsure() {
				continue
			}
			if !l.mgr.Open(path, string(od.doc.Buf.Bytes())) {
				continue
			}
			if l.docs == nil {
				l.docs = map[*openDoc]*lspDoc{}
			}
			l.docs[od] = &lspDoc{path: path, ver: od.doc.Buf.Version()}
			s.lspProjectFlags(path)
			continue
		}
		if v := od.doc.Buf.Version(); v != d.ver {
			d.ver = v
			if od.doc.Buf.Len() <= lsp.MaxDocBytes {
				l.mgr.SetText(path, string(od.doc.Buf.Bytes()))
			}
		}
	}
	for od, d := range l.docs {
		if !s.hasDoc(od) {
			s.lspDrop(od, d)
		}
	}
	if l.mgr == nil {
		return
	}
	if seq := l.mgr.DiagSeq(); seq != l.diagSeq {
		l.diagSeq = seq
		s.lspRefreshDiags()
	}
	s.lspPollStatus()
	if r := l.res.Swap(nil); r != nil {
		s.lspShowCompletion(r)
	}
}

// lspDrop tells the server a document is gone and forgets its diagnostics.
func (s *state) lspDrop(od *openDoc, d *lspDoc) {
	l := &s.lsp
	delete(l.docs, od)
	if l.mgr != nil {
		l.mgr.Close(d.path)
	}
	if len(d.probs) > 0 || len(d.lines) > 0 {
		s.lspRefreshDiags()
	}
}

// lspReset forgets the manager of an earlier workspace (the server stops in
// the background); documents are opened afresh in the next one.
func (s *state) lspReset() {
	l := &s.lsp
	if m := l.mgr; m != nil {
		go m.Shutdown()
	}
	l.mgr, l.tried, l.docs, l.diagSeq = nil, false, nil, 0
	s.probs.SetExtra(nil)
}

// lspProjectFlags writes compile_flags.txt into the project, once per
// project, when the user asked for it in the settings.
func (s *state) lspProjectFlags(path string) {
	l := &s.lsp
	if !l.set.LSP.FlagsInProject || s.ws.Project == nil || l.flags[s.ws.Project.Root] {
		return
	}
	if l.flags == nil {
		l.flags = map[string]bool{}
	}
	l.flags[s.ws.Project.Root] = true
	if wrote, err := ide.WriteProjectFlags(l.set, s.ws, path); wrote && err == nil {
		s.status = s.tr.TF("lsp_flags_written", map[string]any{"Path": "compile_flags.txt"})
	}
}

// lspRefreshDiags rebuilds the underlines and the problems of every document
// from what the server last said.
func (s *state) lspRefreshDiags() {
	l := &s.lsp
	var all []problems.Problem
	for od, d := range l.docs {
		diags := l.mgr.Diagnostics(d.path)
		d.lines, d.probs = nil, nil
		rel := s.relPath(od)
		for _, x := range diags {
			sev, sq := toolchain.Info, view.SquiggleInfo
			switch x.Severity {
			case lsp.SevError:
				sev, sq = toolchain.Error, view.SquiggleError
			case lsp.SevWarning:
				sev, sq = toolchain.Warning, view.SquiggleWarning
			}
			if d.lines == nil {
				d.lines = map[int][]view.Squiggle{}
			}
			for ln := x.Line; ln <= min(x.EndLine, x.Line+maxSquiggleLines); ln++ {
				start, end := 0, -1
				if ln == x.Line {
					start = x.Col - 1
				}
				if ln == x.EndLine {
					end = x.EndCol - 1
				}
				d.lines[ln-1] = append(d.lines[ln-1], view.Squiggle{Start: start, End: end, Severity: sq})
			}
			if rel != "" {
				d.probs = append(d.probs, problems.Problem{
					File: rel, Line: x.Line, Col: x.Col, Severity: sev, Message: x.Message, Tool: "clangd",
				})
			}
		}
		all = append(all, d.probs...)
	}
	all = append(all, l.fail...)
	all = s.csProblems(all)
	all = s.assistProblems(all)
	all = append(all, s.lint...)
	all = append(all, s.asmt.probs...)
	all = append(all, s.gt.probs...)
	all = s.scriptProblems(all)
	all = append(all, s.snip.probs...)
	all = append(all, s.mac.probs...)
	all = append(all, s.varsProblems()...)
	sort.SliceStable(all, func(i, j int) bool { return all[i].File < all[j].File })
	s.probs.SetExtra(all)
	s.panel.top = min(s.panel.top, max(s.probs.Len()-panelRows, 0))
}

// lspSquiggles gives the underlines of a line of a document to its views.
func (s *state) lspSquiggles(od *openDoc, line int, dst []view.Squiggle) []view.Squiggle {
	if d := s.lsp.docs[od]; d != nil {
		dst = append(dst, d.lines[line]...)
	}
	dst = s.csSquiggles(od, line, dst)
	dst = s.buildSq.squiggles(s, od, line, dst)
	return s.assistSquiggles(od, line, dst)
}

// lspPollStatus turns a change of the server's state into a message.
func (s *state) lspPollStatus() {
	l := &s.lsp
	st := l.mgr.Status()
	if st.Seq == l.stat.Seq {
		return
	}
	l.stat = st
	switch st.State {
	case lsp.StateRestarting:
		s.status = s.tr.TF("lsp_msg_restarting", map[string]any{"Reason": s.lspReasonText(st.Reason)})
		s.lspShowFailure(st)
	case lsp.StateFailed:
		s.status = s.tr.TF("lsp_msg_failed", map[string]any{"Reason": s.lspReasonText(st.Reason)})
		s.lspShowFailure(st)
		s.notify(notice{kind: toastWarning, key: "lsp-failed", text: s.status,
			acts: []toastAct{{label: s.tr.T("lsp_restart"), primary: true, act: func() { s.runCommand(ide.CmdLSPRestart) }}}})
	case lsp.StateReady:
		if len(l.fail) > 0 {
			l.fail = nil
			s.lspRefreshDiags()
		}
	}
}

// lspReasonText is the short, translated reason a server stopped.
func (s *state) lspReasonText(r lsp.Reason) string {
	switch r {
	case lsp.ReasonCannotRun:
		return s.tr.T("lsp_reason_cannot_run")
	case lsp.ReasonInitFailed:
		return s.tr.T("lsp_reason_init")
	case lsp.ReasonNoAnswer:
		return s.tr.T("lsp_reason_no_answer")
	case lsp.ReasonInternal:
		return s.tr.T("lsp_reason_internal")
	}
	return s.tr.T("lsp_reason_stopped")
}

// maxLSPFailLines bounds the lines of a failure shown in the Problems panel.
const maxLSPFailLines = 8

// lspShowFailure puts the raw reason and the tail of the server's standard
// error into the Problems panel as info rows (once per failure: the status
// has a new sequence number), so the status line can stay short.
func (s *state) lspShowFailure(st lsp.Status) {
	l := &s.lsp
	l.fail = nil
	for i, ln := range strings.Split(st.Detail, "\n") {
		if i >= maxLSPFailLines {
			break
		}
		if ln = cutText(cleanToolText(ln), 300); ln != "" {
			l.fail = append(l.fail, problems.Problem{Severity: toolchain.Info, Message: ln, Tool: "clangd"})
		}
	}
	s.lspRefreshDiags()
}

// lspRestartReason says why Restart C Language Server cannot run now: ""
// when it can.
func (s *state) lspRestartReason() string {
	if !s.lspEnabled() {
		return s.tr.T("why_lsp_off")
	}
	for _, od := range s.docs {
		if p := od.doc.Path; p != "" && ide.IsCFile(p) {
			return ""
		}
	}
	return s.tr.T("why_lsp_no_c")
}

// lspRestart stops the language server and lets the next frame start it
// again with the open C files; it forgets a failure.
func (s *state) lspRestart() {
	if r := s.lspRestartReason(); r != "" {
		s.status = s.cmdTitle(ide.CmdLSPRestart) + ": " + r
		return
	}
	l := &s.lsp
	s.lspReset()
	l.fail, l.stat = nil, lsp.Status{}
	s.lspRefreshDiags()
	s.status = s.tr.T("lsp_msg_restart_now")
	s.touch()
}

// lspStatusText is the language server's note in the status bar while a C
// file is shown; "" when there is nothing to say.
func (s *state) lspStatusText() string {
	l := &s.lsp
	if l.mgr == nil || l.docs[s.cur] == nil {
		return ""
	}
	switch l.stat.State {
	case lsp.StateStarting:
		return s.tr.T("lsp_status_starting")
	case lsp.StateReady:
		return s.tr.T("lsp_status_ready")
	case lsp.StateRestarting:
		return s.tr.T("lsp_status_restarting")
	case lsp.StateFailed:
		return s.tr.T("lsp_status_failed")
	}
	return ""
}

// storeResult keeps the answer of the newest request. Answers come in any
// order; an older one must not replace a newer one that has not been shown yet.
func (l *lspState) storeResult(r *complRes) {
	for {
		old := l.res.Load()
		if old != nil && old.req.id > r.req.id {
			return
		}
		if l.res.CompareAndSwap(old, r) {
			return
		}
	}
}

// lspComplete asks the server for completions at the caret of a view. auto
// is true when typing asked for it: failures are then silent.
func (s *state) lspComplete(od *openDoc, ed *view.Editor, auto bool) {
	l := &s.lsp
	d := l.docs[od]
	if l.mgr == nil || d == nil {
		// No server: the headers' index still knows the library.
		s.csComplete(od, ed, auto)
		return
	}
	// The server must have the text the caret is in.
	if v := od.doc.Buf.Version(); v != d.ver {
		d.ver = v
		l.mgr.SetText(d.path, string(od.doc.Buf.Bytes()))
	}
	caret := ed.CaretOffset()
	l.reqID++
	req := &complReq{id: l.reqID, od: od, ed: ed, ver: od.doc.Buf.Version(), caret: caret, anchor: ed.WordStart(caret), auto: auto}
	err := l.mgr.Complete(d.path, caret, func(items []lsp.Item, err error) {
		if err == nil || !auto {
			l.storeResult(&complRes{req: req, items: items, err: err})
		}
		s.wake()
	})
	if err != nil && !s.csComplete(od, ed, auto) && !auto {
		s.status = s.tr.T("lsp_not_ready")
	}
}

// lspShowCompletion opens the popup for an answer, unless the user has moved
// on since asking.
func (s *state) lspShowCompletion(r *complRes) {
	req := r.req
	if req.id != s.lsp.reqID || !s.hasDoc(req.od) {
		return
	}
	ed := req.ed
	caret := ed.CaretOffset()
	if req.od.doc.Buf.Version() != req.ver && ed.WordStart(caret) != req.anchor {
		return // the text before the word changed: the answer no longer fits
	}
	if r.err != nil || len(r.items) == 0 {
		// The server failed or knows nothing here: the headers' index may.
		if s.csComplete(req.od, ed, req.auto) {
			return
		}
		if r.err != nil {
			s.status = s.tr.TF("lsp_complete_failed", map[string]any{"Err": s.osErrText(r.err)})
		} else {
			s.status = s.tr.T("lsp_no_completions")
		}
		return
	}
	items := make([]view.CompletionItem, len(r.items))
	for i, it := range r.items {
		items[i] = view.CompletionItem{Label: it.Label, Detail: it.Detail, Insert: it.Insert}
	}
	ed.ShowCompletion(items, req.anchor)
}
