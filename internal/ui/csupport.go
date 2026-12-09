package ui

import (
	"context"
	"errors"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	pzbuild "pagezero/internal/build"
	"pagezero/internal/cheaders"
	"pagezero/internal/editor/view"
	"pagezero/internal/ide"
	"pagezero/internal/problems"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// C support that does not need clangd: the index of the toolchain's headers
// (hover and completion fall back to it when the server is absent, not ready
// or has nothing to say) and the check on save with cc65. Nothing here runs
// until a C file is shown or saved: no timer, and the worker goroutines end
// when their work is done.

const (
	// indexRetry is how long after a failed read of the headers a C file
	// shown again tries once more (cc65 may have been installed meanwhile).
	indexRetry = 30 * time.Second
	// checkDelay is the pause after a save before cc65 runs, so that a burst
	// of saves makes one check.
	checkDelay = 300 * time.Millisecond
	// maxQualifier bounds the name looked for before a '.'.
	maxQualifier = 64
)

type hoverReq struct {
	id         uint64
	od         *openDoc
	ed         *view.Editor
	ver        uint64
	start, end int
}

type hoverRes struct {
	req  *hoverReq
	text string
}

type checkRes struct {
	od     *openDoc
	path   string
	token  uint64
	diags  []toolchain.Diagnostic
	err    error
	failed bool
}

type cState struct {
	// The user's settings and the programs they name, read once per workspace.
	loaded  bool
	set     settings.Settings
	tc      func(string) (toolchainInfo, bool)
	forRoot string
	forProj *project.Project

	idx      *cheaders.Index // nil until read
	idxHome  string          // the include folder idx was read from
	loading  bool
	failedAt time.Time
	idxRes   atomic.Pointer[indexRes]

	hoverID  uint64
	hoverRes atomic.Pointer[hoverRes]

	checkTok map[string]uint64 // per saved file: the newest check
	checks   map[*openDoc]*lspDoc
	said     map[string]bool // reasons told once
	mu       sync.Mutex
	results  []*checkRes // from the workers
}

type indexRes struct {
	home string
	idx  *cheaders.Index
}

// toolchainInfo is what the header index needs of ide.ClangdToolchain.
type toolchainInfo struct {
	kind string
	home string
}

// cSettings loads the settings once per workspace.
func (s *state) cSettings() bool {
	c := &s.cs
	if c.loaded && c.forRoot == s.ws.Root && c.forProj == s.ws.Project {
		return true
	}
	if s.lsp.load == nil {
		return false
	}
	set, err := s.lsp.load()
	if err != nil {
		return false
	}
	progs := pzbuild.ResolvePrograms(set)
	fn := ide.ClangdToolchain(set, progs, s.ws)
	c.set, c.loaded, c.forRoot, c.forProj = set, true, s.ws.Root, s.ws.Project
	c.idx, c.idxHome, c.loading, c.failedAt = nil, "", false, time.Time{}
	c.tc = func(path string) (toolchainInfo, bool) {
		tc, ok := fn(path)
		return toolchainInfo{kind: tc.Kind, home: tc.CC65Home}, ok
	}
	return true
}

// csPoll takes in the answers of the workers and starts reading the headers
// when a C file is shown. It runs every frame and costs a look at the shown
// document when it is not C.
func (s *state) csPoll() {
	if !s.lspEnabled() {
		return
	}
	c := &s.cs
	if r := c.idxRes.Swap(nil); r != nil && c.loaded && r.home == c.idxHome {
		c.loading = false
		if r.idx.Headers == 0 {
			c.failedAt = time.Now()
		} else {
			c.idx = r.idx
		}
	}
	if r := c.hoverRes.Swap(nil); r != nil {
		s.csHoverAnswer(r)
	}
	s.csTakeChecks()
	s.csDrop()
	od := s.cur
	if od == nil || od.doc.Path == "" || !ide.IsCFile(od.doc.Path) {
		return
	}
	if !s.cSettings() {
		return
	}
	s.csEnsureIndex(od.doc.Path)
}

// csEnsureIndex starts reading the headers of the toolchain that builds path,
// once; after a failure again when indexRetry has passed.
func (s *state) csEnsureIndex(path string) {
	c := &s.cs
	if c.idx != nil || c.loading || c.tc == nil {
		return
	}
	if !c.failedAt.IsZero() && time.Since(c.failedAt) < indexRetry {
		return
	}
	tc, ok := c.tc(path)
	if !ok || tc.kind != "cc65" || tc.home == "" {
		return
	}
	home := filepath.Join(tc.home, "include")
	c.loading, c.idxHome = true, home
	wake := s.wake
	go func() {
		x := cheaders.Build(home)
		c.idxRes.Store(&indexRes{home: home, idx: x})
		if wake != nil {
			wake()
		}
	}()
}

// ---- hover -----------------------------------------------------------------

// csHover answers a HoverEvent on a word of a C file (called by hover when
// the document has no language provider): clangd's hover
// when the server is ready, else (or when it knows nothing) the header index.
func (s *state) csHover(od *openDoc, ed *view.Editor, off int) {
	path := od.doc.Path
	if path == "" || !ide.IsCFile(path) {
		return
	}
	start, end, ok := ed.WordAt(off)
	if !ok {
		return
	}
	c := &s.cs
	c.hoverID++
	req := &hoverReq{id: c.hoverID, od: od, ed: ed, ver: od.doc.Buf.Version(), start: start, end: end}
	l := &s.lsp
	if d := l.docs[od]; l.mgr != nil && d != nil {
		if v := od.doc.Buf.Version(); v != d.ver {
			d.ver = v
			l.mgr.SetText(d.path, string(od.doc.Buf.Bytes()))
		}
		err := l.mgr.Hover(d.path, start, func(text string, err error) {
			c.hoverRes.Store(&hoverRes{req: req, text: text})
			s.wake()
		})
		if err == nil {
			return
		}
	}
	s.csHeaderHover(req)
}

// csHoverAnswer shows clangd's answer, or the index's when it had none.
func (s *state) csHoverAnswer(r *hoverRes) {
	req := r.req
	if req.id != s.cs.hoverID || !s.hasDoc(req.od) || req.od.doc.Buf.Version() != req.ver {
		return
	}
	if r.text != "" {
		req.ed.ShowHoverText(r.text, req.start, req.end)
		return
	}
	s.csHeaderHover(req)
}

// csHeaderHover shows what the header index knows about the word.
func (s *state) csHeaderHover(req *hoverReq) {
	x := s.cs.idx
	if x == nil || req.od.doc.Buf.Version() != req.ver {
		return
	}
	buf := req.od.doc.Buf
	if req.end-req.start > 128 || req.end > buf.Len() {
		return
	}
	line, col := buf.LineOf(req.start)
	text := buf.Line(line, nil)
	if inCommentOrString(text, col) {
		return
	}
	word := string(buf.Slice(req.start, req.end, nil))
	var h cheaders.Hover
	var ok bool
	if v, isNum := cheaders.Number(word); isNum {
		h, ok = cheaders.NumberHover(v), true
	} else {
		h, ok = x.Describe(qualifierBefore(text, col), word)
	}
	if !ok {
		return
	}
	t := h.Text
	if h.HasAddr && h.Addr >= 0 && h.Addr <= 0xFFFF {
		m := s.machineProfile()
		if name, desc := m.DescribeAddr(uint16(h.Addr)); desc != "" {
			t += "\n\n" + s.tr.TF("c_hover_c64", map[string]any{"Machine": m.ShortName, "Name": name, "Desc": desc})
		}
	}
	req.ed.ShowHoverText(t, req.start, req.end)
}

// qualifierBefore returns the identifier before a '.' that ends at col of
// line ("VIC" for the word of VIC.bordercolor starting at col), or "".
func qualifierBefore(line []byte, col int) string {
	if col < 1 || col > len(line) || line[col-1] != '.' {
		return ""
	}
	end := col - 1
	start := end
	for start > 0 && end-start < maxQualifier && isIdentByte(line[start-1]) {
		start--
	}
	return string(line[start:end])
}

func isIdentByte(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// inCommentOrString reports whether column col of a line is after a "//" or
// inside a string (an odd number of quotes before it). A block comment that
// began on an earlier line is not noticed.
func inCommentOrString(line []byte, col int) bool {
	col = min(col, len(line))
	quotes := 0
	for i := 0; i < col; i++ {
		switch line[i] {
		case '"':
			quotes++
		case '/':
			if quotes%2 == 0 && i+1 < len(line) && (line[i+1] == '/' || line[i+1] == '*') {
				return true
			}
		}
	}
	return quotes%2 == 1
}

// ---- completion ------------------------------------------------------------

// csComplete offers the header index's names at the caret: the members of a
// register block after "VIC.", else the functions and macros starting with the
// word. It reports whether a popup was opened.
func (s *state) csComplete(od *openDoc, ed *view.Editor, auto bool) bool {
	if s.csCompleteHeaders(od, ed, auto) {
		return true
	}
	// No language server and nothing from the headers: the project's own
	// functions, variables and macros (see indexComplete).
	return s.indexComplete(od, ed, auto)
}

// csCompleteHeaders is csComplete for the names of the header index only.
func (s *state) csCompleteHeaders(od *openDoc, ed *view.Editor, auto bool) bool {
	x := s.cs.idx
	if x == nil || od.doc.Path == "" || !ide.IsCFile(od.doc.Path) {
		return false
	}
	caret := ed.CaretOffset()
	anchor := ed.WordStart(caret)
	buf := od.doc.Buf
	prefix := string(buf.Slice(anchor, caret, nil))
	var items []view.CompletionItem
	if anchor > 0 && buf.ByteAt(anchor-1) == '.' {
		line, col := buf.LineOf(anchor)
		q := qualifierBefore(buf.Line(line, nil), col)
		for _, m := range x.Members(q, prefix) {
			items = append(items, view.CompletionItem{Label: m.Name, Detail: addrHex(m.Addr), Insert: m.Name})
		}
	} else if prefix != "" && (!auto || len(prefix) >= 2) {
		for _, e := range x.Complete(prefix) {
			d := e.Header
			if e.Kind == cheaders.KindMacro && e.HasValue {
				d = addrHex(e.Value)
			}
			items = append(items, view.CompletionItem{Label: e.Name, Detail: d, Insert: e.Name})
		}
	}
	if len(items) == 0 {
		return false
	}
	ed.ShowCompletion(items, anchor)
	return ed.CompletionOpen()
}

func addrHex(v int64) string {
	const digits = "0123456789ABCDEF"
	if v < 0 || v > 0xFFFF {
		return ""
	}
	return string([]byte{'$', digits[v>>12&15], digits[v>>8&15], digits[v>>4&15], digits[v&15]})
}

// ---- check on save ---------------------------------------------------------

// csCheckOnSave starts the check of a C file that was just saved: cc65
// compiles it into a temporary folder and its messages join the problems. A
// burst of saves makes one check. It is a user setting (lsp.check_on_save);
// a project cannot turn it on.
func (s *state) csCheckOnSave(od *openDoc) {
	path := od.doc.Path
	if path == "" || strings.ToLower(filepath.Ext(path)) != ".c" || !filepath.IsAbs(path) {
		return
	}
	if !s.lspEnabled() || !s.cSettings() {
		return
	}
	c := &s.cs
	if !c.set.LSP.CheckOnSave {
		return
	}
	// The check runs cc65 on the file by itself: only in a trusted folder.
	if !s.docTrusted(od) {
		s.csSayOnce(s.tr.T("c_check_needs_trust"))
		return
	}
	if c.checkTok == nil {
		c.checkTok = map[string]uint64{}
	}
	c.checkTok[path]++
	token := c.checkTok[path]
	opts := pzbuild.CheckOptions{Settings: c.set}
	if p := s.ws.Project; p != nil {
		if _, inside := p.Rel(path); inside {
			opts.Project = p
			opts.Target, _ = p.Target(ide.PickTarget(p, path))
		}
	}
	wake := s.wake
	go func() {
		time.Sleep(checkDelay)
		c.mu.Lock()
		current := c.checkTok[path] == token // saved again meanwhile: that check runs instead
		c.mu.Unlock()
		if !current {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), pzbuild.CheckTimeout+5*time.Second)
		defer cancel()
		diags, err := pzbuild.CheckC(ctx, path, opts)
		c.mu.Lock()
		c.results = append(c.results, &checkRes{od: od, path: path, token: token, diags: diags, err: err})
		c.mu.Unlock()
		if wake != nil {
			wake()
		}
	}()
}

// csTakeChecks takes in the finished checks.
func (s *state) csTakeChecks() {
	c := &s.cs
	c.mu.Lock()
	rs := c.results
	c.results = nil
	c.mu.Unlock()
	for _, r := range rs {
		c.mu.Lock()
		current := c.checkTok[r.path] == r.token
		c.mu.Unlock()
		if !current || !s.hasDoc(r.od) || r.od.doc.Path != r.path {
			continue
		}
		switch {
		case errors.Is(r.err, pzbuild.ErrCheckSkipped):
		case r.err != nil:
			if errors.Is(r.err, pzbuild.ErrCompilerMissing) {
				s.csSayOnce(s.compilerErrText(r.err))
			}
		default:
			s.csShowCheck(r.od, r.diags)
		}
	}
}

// csSayOnce tells why the check did not run, once per reason.
func (s *state) csSayOnce(why string) {
	c := &s.cs
	if c.said[why] {
		return
	}
	if c.said == nil {
		c.said = map[string]bool{}
	}
	c.said[why] = true
	s.status = s.tr.TF("c_check_unavailable", map[string]any{"Err": why})
}

// csShowCheck keeps the messages of a check as underlines and problems.
func (s *state) csShowCheck(od *openDoc, diags []toolchain.Diagnostic) {
	c := &s.cs
	if c.checks == nil {
		c.checks = map[*openDoc]*lspDoc{}
	}
	d := &lspDoc{path: od.doc.Path}
	rel := s.relPath(od)
	for _, x := range diags {
		sev, sq := toolchain.Info, view.SquiggleInfo
		switch x.Severity {
		case toolchain.Error:
			sev, sq = toolchain.Error, view.SquiggleError
		case toolchain.Warning:
			sev, sq = toolchain.Warning, view.SquiggleWarning
		}
		if x.Line < 1 {
			continue
		}
		tool := "cc65"
		if x.Tool != "" {
			tool = x.Tool
		}
		if d.lines == nil {
			d.lines = map[int][]view.Squiggle{}
		}
		start, end := 0, -1 // cc65 gives no column: the whole line
		if x.Col > 0 {
			start = x.Col - 1
		}
		d.lines[x.Line-1] = append(d.lines[x.Line-1], view.Squiggle{Start: start, End: end, Severity: sq})
		if rel != "" {
			d.probs = append(d.probs, problems.Problem{File: rel, Line: x.Line, Col: x.Col, Severity: sev, Message: x.Message, Tool: tool})
		}
	}
	if len(d.probs) == 0 && len(d.lines) == 0 {
		delete(c.checks, od)
	} else {
		c.checks[od] = d
	}
	s.lspRefreshDiags()
}

// csDrop forgets the check messages of a document that is gone.
func (s *state) csDrop() {
	c := &s.cs
	changed := false
	for od := range c.checks {
		if !s.hasDoc(od) {
			delete(c.checks, od)
			changed = true
		}
	}
	if changed {
		s.lspRefreshDiags()
	}
}

// csSquiggles adds the underlines of the check on save.
func (s *state) csSquiggles(od *openDoc, line int, dst []view.Squiggle) []view.Squiggle {
	if d := s.cs.checks[od]; d != nil {
		return append(dst, d.lines[line]...)
	}
	return dst
}

// csProblems lists the problems of the checks, for lspRefreshDiags.
func (s *state) csProblems(all []problems.Problem) []problems.Problem {
	var ods []*openDoc
	for od := range s.cs.checks {
		ods = append(ods, od)
	}
	sort.Slice(ods, func(i, j int) bool { return s.cs.checks[ods[i]].path < s.cs.checks[ods[j]].path })
	for _, od := range ods {
		all = append(all, s.cs.checks[od].probs...)
	}
	return all
}
