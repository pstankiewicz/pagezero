package ui

import (
	"context"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"pagezero/internal/editor/view"
	"pagezero/internal/fsutil"
	"pagezero/internal/hvsc"
	"pagezero/internal/ide"
	"pagezero/internal/sid"
	"pagezero/internal/theme"
	"pagezero/internal/ui/kit"
)

// The HVSC browser works on the user's own copy of the High Voltage SID
// Collection; the folder is a user setting ([sid] hvsc_path). Nothing is
// downloaded. The tree is indexed in a worker the first time the tab is shown
// (the index is cached in the user's cache folder and checked against the
// modification times of the folders), STIL.txt and Songlengths.md5 are read in
// another one the first time a tune needs them. When the panel is hidden the
// index and the STIL are let go; the song lengths (a few MB) stay so that a
// tune opened later still has its length.

const hvscListRows = 14

type hvscState int

const (
	hvscIdle hvscState = iota
	hvscNoPath
	hvscBuilding
	hvscReady
	hvscFailed
)

type hvscIndexResult struct {
	ix     *hvsc.Index
	cached bool
	err    error
	gen    int
}

type hvscDocsResult struct {
	stil *hvsc.STIL
	lens *hvsc.Lengths
	gen  int
}

type hvscUI struct {
	state      hvscState
	configured string // the path of the settings the state is for
	err        string
	gen        int // changes when the path changes or the index is let go
	cacheDir   string

	ix       *hvsc.Index
	cached   bool
	cancel   context.CancelFunc
	progress atomic.Int64
	idxCh    chan hvscIndexResult

	stil     *hvsc.STIL
	lens     *hvsc.Lengths
	docsBusy bool
	docsDone bool
	docsCh   chan hvscDocsResult

	search      widget.Editor
	focusSearch bool
	query       string
	results     []int
	more        bool
	sel, top    int

	// The detail of the selected tune.
	detailFor int
	detail    []string

	frames int // progress frames asked for, for tests
}

func (s *state) hvscCacheDir() string {
	if s.sid.hv.cacheDir != "" {
		return s.sid.hv.cacheDir
	}
	d, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "pagezero")
}

// hvscEnter is called when the tab is shown: it reads the setting and starts
// the index if there is a folder.
func (s *state) hvscEnter() {
	h := &s.sid.hv
	path := s.ctl.HVSCPath()
	if path != h.configured || h.state == hvscFailed {
		s.hvscRelease()
		h.configured = path
	}
	if path == "" {
		h.state = hvscNoPath
		return
	}
	h.search.SingleLine, h.search.Submit = true, true
	h.focusSearch = true
	if h.state == hvscIdle {
		s.hvscStartIndex()
	}
	s.hvscWantDocs()
}

func (s *state) hvscStartIndex() {
	h := &s.sid.hv
	h.state = hvscBuilding
	h.err = ""
	h.progress.Store(0)
	h.gen++
	gen := h.gen
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel
	if h.idxCh == nil {
		h.idxCh = make(chan hvscIndexResult, 1)
	}
	path, cache, wake := h.configured, s.hvscCacheDir(), s.wake
	progress := &h.progress
	ch := h.idxCh
	go func() {
		root, err := hvsc.ResolveRoot(path)
		var res hvscIndexResult
		if err == nil {
			var last atomic.Int64
			res.ix, res.cached, res.err = hvsc.Load(ctx, root, hvsc.Options{CacheDir: cache}, func(n int) {
				progress.Store(int64(n))
				if now := time.Now().UnixMilli(); now-last.Load() > 100 {
					last.Store(now)
					wake()
				}
			})
		} else {
			res.err = err
		}
		res.gen = gen
		select {
		case ch <- res:
		default:
		}
		wake()
	}()
}

// hvscWantDocs reads STIL.txt and Songlengths.md5 once, in a worker, when a
// folder is set.
func (s *state) hvscWantDocs() {
	h := &s.sid.hv
	if h.docsBusy || h.docsDone {
		return
	}
	path := s.ctl.HVSCPath()
	if path == "" {
		return
	}
	h.configured = path
	h.docsBusy = true
	if h.docsCh == nil {
		h.docsCh = make(chan hvscDocsResult, 1)
	}
	gen, wake, ch := h.gen, s.wake, h.docsCh
	go func() {
		res := hvscDocsResult{gen: gen}
		if root, err := hvsc.ResolveRoot(path); err == nil {
			docs := filepath.Join(root, "DOCUMENTS")
			if f, err := fsutil.OpenRegular(filepath.Join(docs, "STIL.txt")); err == nil {
				res.stil, _ = hvsc.ParseSTIL(f)
				f.Close()
			}
			if f, err := fsutil.OpenRegular(filepath.Join(docs, "Songlengths.md5")); err == nil {
				res.lens, _ = hvsc.ParseSonglengths(f)
				f.Close()
			}
		}
		select {
		case ch <- res:
		default:
		}
		wake()
	}()
}

// hvscPoll takes in what the workers finished; it runs every frame.
func (s *state) hvscPoll() {
	h := &s.sid.hv
	if h.idxCh != nil {
		select {
		case r := <-h.idxCh:
			if r.gen == h.gen && h.state == hvscBuilding {
				switch {
				case r.err != nil:
					h.state, h.err = hvscFailed, s.hvscErrorText(r.err)
				default:
					h.state, h.ix, h.cached = hvscReady, r.ix, r.cached
					h.query = "\x00" // search again for the text of the field
					s.hvscSearch()
				}
			}
		default:
		}
	}
	if h.docsCh != nil {
		select {
		case r := <-h.docsCh:
			h.docsBusy, h.docsDone = false, true
			h.stil, h.lens = r.stil, r.lens
			if s.sid.sess != nil {
				s.sid.sess.RefreshLengths()
			}
			h.detailFor = -1
		default:
		}
	}
}

// hvscRelease cancels a running index and lets go of the index and the STIL.
func (s *state) hvscRelease() {
	h := &s.sid.hv
	if h.cancel != nil {
		h.cancel()
		h.cancel = nil
	}
	h.gen++
	h.ix, h.stil, h.results, h.detail = nil, nil, nil, nil
	h.more, h.sel, h.top, h.detailFor = false, 0, 0, -1
	h.state = hvscIdle
	// The STIL is gone; the song lengths stay until the files are read again.
	h.docsDone = false
}

// hvscSearch runs the query of the search field over the index.
func (s *state) hvscSearch() {
	h := &s.sid.hv
	q := h.search.Text()
	if h.ix == nil || q == h.query {
		return
	}
	h.query = q
	h.results, h.more = h.ix.Search(q, 5000)
	h.sel, h.top, h.detailFor = 0, 0, -1
}

func (s *state) hvscScroll(n int) {
	h := &s.sid.hv
	h.top = min(max(h.top+n, 0), max(len(h.results)-hvscListRows, 0))
}

func (s *state) hvscMove(d int) {
	h := &s.sid.hv
	if len(h.results) == 0 {
		return
	}
	h.sel = min(max(h.sel+d, 0), len(h.results)-1)
	if h.sel < h.top {
		h.top = h.sel
	}
	if h.sel >= h.top+hvscListRows {
		h.top = h.sel - hvscListRows + 1
	}
}

// hvscKey handles the keys of the list; it reports whether it used the key.
func (s *state) hvscKey(gtx layout.Context, e key.Event) bool {
	u := &s.sid
	switch e.Name {
	case key.NameUpArrow:
		s.hvscMove(-1)
	case key.NameDownArrow:
		s.hvscMove(1)
	case key.NamePageUp:
		s.hvscMove(-hvscListRows)
	case key.NamePageDown:
		s.hvscMove(hvscListRows)
	case key.NameHome:
		s.hvscMove(-1 << 30)
	case key.NameEnd:
		s.hvscMove(1 << 30)
	case key.NameReturn, key.NameEnter:
		if u.focusID == "" || u.focusID == "list" {
			s.hvscPlay()
			return true
		}
		return false
	case "A":
		// Add to project: the selected tune, not the one that plays.
		if u.focusID == "" || u.focusID == "list" {
			s.hvscAdd()
			return true
		}
		return false
	case "C":
		// Copy path: not the clipboard shortcut (that has a modifier).
		if (u.focusID == "" || u.focusID == "list") && e.Modifiers == 0 {
			s.hvscCopyPath()
			return true
		}
		return false
	default:
		return false
	}
	return true
}

// hvscAdd copies the selected tune into the project (SID > Add to Project).
func (s *state) hvscAdd() {
	h := &s.sid.hv
	if h.ix == nil || h.sel < 0 || h.sel >= len(h.results) {
		return
	}
	p, err := h.ix.FilePath(h.results[h.sel])
	if err != nil {
		s.sid.note = s.hvscErrorText(err)
		return
	}
	if !s.cmdEnabled(ide.CmdSIDAddToProject) {
		s.status = s.cmdDisabledReason(ide.CmdSIDAddToProject)
		return
	}
	s.sidAddPath(p)
}

// hvscCopyPath puts the path of the selected tune's file on the clipboard.
func (s *state) hvscCopyPath() {
	h := &s.sid.hv
	if h.ix == nil || h.sel < 0 || h.sel >= len(h.results) {
		return
	}
	p, err := h.ix.FilePath(h.results[h.sel])
	if err != nil {
		s.sid.note = s.hvscErrorText(err)
		return
	}
	s.gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(p))})
	s.status = s.tr.TF("sid_hv_path_copied", map[string]any{"Path": p})
}

// hvscPlay plays the selected tune.
func (s *state) hvscPlay() {
	h := &s.sid.hv
	if h.ix == nil || h.sel < 0 || h.sel >= len(h.results) {
		return
	}
	p, err := h.ix.FilePath(h.results[h.sel])
	if err != nil {
		s.sid.note = s.hvscErrorText(err)
		return
	}
	s.sidLoad(p, 0)
}

// hvscChoose lets the user pick the folder with the system dialog.
func (s *state) hvscChoose() {
	s.ask1(s.dlg.chooseFolder, func(p string) {
		if err := s.ctl.SetHVSCPath(p); err != nil {
			s.status = s.tr.TF("error_settings", map[string]any{"Err": s.osErrText(err)})
			return
		}
		s.sid.hv.docsDone = false
		s.sid.hv.lens = nil
		s.hvscRelease()
		s.hvscEnter()
	})
}

// wrapText breaks text into lines of at most cols characters at spaces.
func wrapText(t string, cols int) []string {
	if cols < 4 {
		return nil
	}
	var out []string
	line := ""
	for _, w := range strings.Fields(t) {
		for utf8.RuneCountInString(w) > cols {
			r := []rune(w)
			if line != "" {
				out = append(out, line)
				line = ""
			}
			out = append(out, string(r[:cols]))
			w = string(r[cols:])
		}
		switch {
		case line == "":
			line = w
		case utf8.RuneCountInString(line)+1+utf8.RuneCountInString(w) <= cols:
			line += " " + w
		default:
			out = append(out, line)
			line = w
		}
	}
	if line != "" {
		out = append(out, line)
	}
	return out
}

// hvscDetail builds the lines of the detail pane of the selected tune.
func (s *state) hvscDetail(cols int) []string {
	h := &s.sid.hv
	if h.detailFor == h.sel && h.detail != nil {
		return h.detail
	}
	h.detailFor = h.sel
	h.detail = []string{}
	if h.ix == nil || h.sel >= len(h.results) {
		return h.detail
	}
	i := h.results[h.sel]
	e := h.ix.At(i)
	add := func(l ...string) { h.detail = append(h.detail, l...) }
	add(e.Title, e.Author, e.Released, s.tr.TF("sid_hv_songs", map[string]any{"N": e.Songs}))
	// The lengths, from the database, by the hash of the file.
	if h.lens != nil {
		if p, err := h.ix.FilePath(i); err == nil {
			if data, err := fsutil.ReadRegular(p); err == nil && len(data) <= sid.MaxFileSize {
				if t, err := sid.Parse(data); err == nil {
					if ls, ok := h.lens.LookupTune(data, t); ok {
						var parts []string
						for n, l := range ls {
							parts = append(parts, fmt.Sprintf("#%d %s", n+1, fmtDur(l)))
							if n >= 11 {
								parts = append(parts, "…")
								break
							}
						}
						add(wrapText(s.tr.T("sid_hv_lengths")+" "+strings.Join(parts, "  "), cols)...)
					}
				}
			}
		}
	}
	if h.stil != nil {
		if en := h.stil.Lookup(e.Path); en != nil {
			add("")
			add(s.tr.T("sid_hv_stil"))
			for _, sec := range en.Sections {
				for _, it := range sec.Items {
					tag := it.Field
					if sec.Subtune > 0 {
						tag = fmt.Sprintf("#%d %s", sec.Subtune, it.Field)
					}
					add(wrapText(tag+": "+it.Text, cols)...)
				}
			}
		}
	}
	return h.detail
}

// sidHVSCTab draws the browser.
func (s *state) sidHVSCTab(p *sidPainter, area image.Rectangle) {
	u := &s.sid
	h := &u.hv
	cw, rh := u.cw, u.rowH
	W := area.Dx()
	if h.state == hvscIdle && s.ctl.HVSCPath() != "" {
		s.hvscEnter()
	}
	switch h.state {
	case hvscNoPath, hvscIdle:
		p.at(0, 0, 0, s.tr.T("sid_hv_no_path"), tok().Text)
		for i, l := range wrapText(s.tr.T("sid_hv_no_path_help"), max(W/cw-6, 20)) {
			p.at(0, 2+i, 0, l, tok().TextSecondary)
		}
		p.button("choose", 0, 7*rh, s.tr.T("sid_hv_choose"), false, s.hvscChoose)
		return
	case hvscFailed:
		p.at(0, 0, 0, s.tr.TF("sid_hv_failed", map[string]any{"Err": h.err}), tok().Error)
		p.button("choose", 0, 2*rh, s.tr.T("sid_hv_choose"), false, s.hvscChoose)
		return
	case hvscBuilding:
		p.at(0, 0, 0, s.tr.TF("sid_hv_indexing", map[string]any{"N": h.progress.Load()}), tok().Text)
		p.at(0, 2, 0, s.tr.T("sid_hv_indexing_help"), tok().TextSecondary)
		return
	}

	// The search field.
	p.at(0, 0, 0, s.tr.T("sid_hv_search"), tok().TextSecondary)
	ex := 9 * cw
	ew := min(44*cw, W/2)
	s.hvscEditor(p, image.Rect(ex, 0, ex+ew, rh))
	count := s.tr.TF("sid_hv_count", map[string]any{"Shown": len(h.results), "Total": h.ix.Len()})
	if h.more {
		count += " " + s.tr.T("sid_hv_more")
	}
	if h.ix.Truncated {
		count += " " + s.tr.T("sid_hv_truncated")
	}
	chooseW := (utf8.RuneCountInString(s.tr.T("sid_hv_choose")) + 2) * cw
	addW := (utf8.RuneCountInString(s.tr.T("sid_add_to_project")) + 2) * cw
	copyW := (utf8.RuneCountInString(s.tr.T("sid_hv_copy_path")) + 2) * cw
	p.text(ex+ew+cw, 0, max(W-ex-ew-cw-chooseW-addW-copyW-cw, 0), count, tok().TextSecondary)
	p.button("choose", W-chooseW, 0, s.tr.T("sid_hv_choose"), false, s.hvscChoose)
	p.button("addproj", W-chooseW-addW-cw/2, 0, s.tr.T("sid_add_to_project"), false, s.sidAddToProject)
	p.button("copypath", W-chooseW-addW-copyW-cw, 0, s.tr.T("sid_hv_copy_path"), false, s.hvscCopyPath)

	// The list.
	listW := W * 3 / 5
	list := image.Rect(0, rh+2, listW, rh+2+hvscListRows*rh)
	lrad := p.gtx.Dp(theme.RadiusCard - 2)
	kit.FillRRect(p.gtx.Ops, list, lrad, tok().Border)
	kit.FillRRect(p.gtx.Ops, list.Inset(1), max(lrad-1, 0), tok().Chrome)
	// Registered before the rows: ctlAt searches from the end, so a row wins.
	u.ctls = append(u.ctls, sidCtl{id: "list", r: list})
	h.top = min(max(h.top, 0), max(len(h.results)-hvscListRows, 0))
	for r := 0; r < hvscListRows && h.top+r < len(h.results); r++ {
		idx := h.top + r
		e := h.ix.At(h.results[idx])
		y := list.Min.Y + r*rh
		row := image.Rect(list.Min.X, y, list.Max.X, y+rh)
		c := tok().Text
		if idx == h.sel {
			p.fill(row.Inset(1), tok().Selection)
			c = tok().OnSelection(tok().Accent)
		}
		who := e.Author
		if who == "" {
			who = "-"
		}
		name := e.Title
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(e.Path), filepath.Ext(e.Path))
		}
		p.text(row.Min.X+cw/2, y, row.Dx(), fmt.Sprintf("%-22.22s %s", who, name), c)
		id := fmt.Sprintf("row%d", idx)
		u.ctls = append(u.ctls, sidCtl{id: id, r: row, act: func() {
			h.sel = idx
			u.focusID = "list" // keys keep working after a click
			now := time.Now()
			if u.lastHit == id && now.Sub(u.lastAt) < 500*time.Millisecond {
				s.hvscPlay()
			}
			u.lastHit, u.lastAt = id, now
		}})
	}
	if len(h.results) == 0 {
		p.text(list.Min.X+cw, list.Min.Y, list.Dx(), s.tr.T("sid_hv_none"), tok().TextSecondary)
	}
	if u.hasFocus && u.focusID == "list" {
		p.frame(list, tok().Accent)
	}

	// The detail.
	dx := listW + 2*cw
	cols := (W - dx) / cw
	for i, l := range s.hvscDetail(cols) {
		if i >= hvscListRows+1 {
			break
		}
		c := tok().Text
		if i == 0 {
			c = tok().Accent
		} else if i >= 2 {
			c = tok().TextSecondary
		}
		p.text(dx, rh+2+i*rh, W-dx, l, c)
	}
	if h.docsDone && (h.stil == nil || h.lens == nil) {
		p.at(0, 15, 0, s.tr.T("sid_hv_docs_missing"), tok().TextSecondary)
	}
	p.at(0, 16, 0, s.tr.T("sid_hv_hint"), tok().TextSecondary)
	if h.cached {
		p.text(W-18*cw, 16*rh, 18*cw, s.tr.T("sid_hv_cached"), tok().TextSecondary)
	}
}

// hvscEditor draws and runs the search field inside r.
func (s *state) hvscEditor(p *sidPainter, r image.Rectangle) {
	u := &s.sid
	h := &u.hv
	gtx := p.gtx
	h.search.SingleLine, h.search.Submit = true, true
	for {
		ev, ok := h.search.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			s.hvscPlay()
		}
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &h.search, Name: key.NameEscape},
			key.Filter{Focus: &h.search, Name: key.NameDownArrow},
			key.Filter{Focus: &h.search, Name: key.NameUpArrow},
		)
		if !ok {
			break
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			gtx.Execute(key.FocusCmd{Tag: &u.tag})
			if ke.Name != key.NameEscape {
				u.focusID = "list"
				s.hvscMove(map[key.Name]int{key.NameDownArrow: 1, key.NameUpArrow: -1}[ke.Name])
			}
		}
	}
	s.hvscSearch()
	if h.focusSearch {
		h.focusSearch = false
		gtx.Execute(key.FocusCmd{Tag: &h.search})
	}
	// A field of the shared look: a rounded box, the accent border while it
	// has the keyboard.
	focused := u.hasFocus && u.focusID == "search" || gtx.Focused(&h.search)
	edge := tok().Border
	if focused {
		edge = tok().Accent
	}
	rad := gtx.Dp(theme.RadiusCard - 2)
	kit.FillRRect(gtx.Ops, r, rad, edge)
	kit.FillRRect(gtx.Ops, r.Inset(1), max(rad-1, 0), tok().Chrome)
	u.ctls = append(u.ctls, sidCtl{id: "search", r: r, act: func() { h.focusSearch = true }})
	if u.hasFocus && u.focusID == "search" {
		h.focusSearch = true
		u.focusID = ""
	}
	func() {
		defer offsetOp(gtx, image.Pt(r.Min.X+u.cw/2, r.Min.Y))()
		h.search.SemanticLabel = s.tr.T("sid_hv_search_hint")
		ed := material.Editor(s.th, &h.search, s.tr.T("sid_hv_search_hint"))
		ed.TextSize = 12
		ed.Font = view.MonoFont
		ed.Color = tok().Text
		kit.LineEditor(gtx, s.th, ed, image.Rect(0, 0, max(r.Dx()-u.cw, 10), r.Dy()), 0)
	}()
}
