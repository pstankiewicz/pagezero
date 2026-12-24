package ui

import (
	"bytes"
	"image"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"pagezero/internal/coverage"
	"pagezero/internal/debuginfo"
	"pagezero/internal/editor/view"
	"pagezero/internal/fsutil"
	"pagezero/internal/ide"
	"pagezero/internal/project"
	"pagezero/internal/ui/icons"
)

// Code coverage in the window: the commands, the gutter markers and the
// Coverage tab of the debug dock. The measuring is VICE's profiler (see
// ide/coverage.go); package coverage ties the instructions that ran to the
// source lines. Nothing runs until the user starts it, and drawing reads
// nothing from VICE.

// coverageFile is where a finished run is written, relative to the project,
// in LCOV format.
const coverageFile = "build/coverage.info"

// maxCoverageSource bounds a source file read to tell data lines from code.
const maxCoverageSource = 2 << 20

func (s *state) registerCoverageCommands() {
	s.disp.On(ide.CmdCoverageStart, s.withProfiler(s.coverageStart))
	s.disp.On(ide.CmdCoverageStop, s.withProfiler((*ide.Debug).CoverageStop))
	s.disp.On(ide.CmdCoverageClear, s.coverageClear)
	s.disp.On(ide.CmdViewCoverage, func() { s.keep.covHide = !s.keep.covHide })
}

func (s *state) coverageStart(d *ide.Debug) {
	s.keep.cov = nil // a new run replaces the last result
	s.keep.covHide = false
	d.CoverageStart()
	if s.dbg != nil && !s.dbg.hidden {
		s.selectTab(tabCoverage)
	}
}

func (s *state) coverageClear() {
	if d := s.ctl.Debug(); d != nil {
		d.CoverageClear()
	}
	s.keep.cov = nil
}

// coverAt is the coverage mark of a 0-based line of a document.
func (s *state) coverAt(od *openDoc, line int) view.CoverMark {
	k := &s.keep
	if k.cov == nil || k.covHide || k.covStale {
		return view.CoverNone // no result, hidden, or the code has moved since
	}
	rel := s.relPath(od)
	if rel == "" {
		return view.CoverNone
	}
	switch k.cov.StateOf(rel, line+1) {
	case coverage.Executed:
		return view.CoverHit
	case coverage.Missed:
		return view.CoverMiss
	}
	return view.CoverNone
}

// coverageSync takes in a new result of the debug session and forgets a
// cleared one. It runs every frame and costs a few comparisons unless
// something changed.
func (s *state) coverageSync(ds ide.DebugStatus, info *debuginfo.Info) {
	k := &s.keep
	if !ds.Active {
		return
	}
	c := ds.Coverage
	switch {
	case c.Instrs != nil && (k.covSess != s.sessionN || k.covGen != c.Gen):
		ran := make([]coverage.Ran, 0, len(c.Instrs))
		for _, in := range c.Instrs {
			ran = append(ran, coverage.Ran{Addr: in.Addr, Count: in.Count})
		}
		rep := coverage.Compute(info, ran, coverage.Options{Source: s.coverageSource})
		rep.Truncated = rep.Truncated || c.Truncated
		k.cov, k.covSess, k.covGen, k.covInfo, k.covStale = rep, s.sessionN, c.Gen, info, false
		s.coverageDone(rep)
	case c.Instrs == nil && k.cov != nil && k.covSess == s.sessionN && k.covGen != c.Gen:
		k.cov = nil // cleared in the session
	}
}

// coverageDone writes the LCOV file and says what the run found.
func (s *state) coverageDone(rep *coverage.Report) {
	code, ran := rep.Total()
	if code == 0 {
		s.status = s.tr.T("cov_nocode")
		return
	}
	data := map[string]any{"Percent": strconv.FormatFloat(rep.Percent(), 'f', 1, 64), "Ran": ran, "Code": code}
	if p := s.ws.Project; p != nil {
		covPath := filepath.Join(p.Root, filepath.FromSlash(coverageFile))
		if err := s.writeCoverageFile(p.Root, covPath, rep); err != nil {
			if isWriteRefused(err) {
				return
			}
			data["Err"] = s.osErrText(err)
			s.status = s.tr.TF("status_cov_write_error", data)
			return
		}
		data["File"] = coverageFile
		s.status = s.tr.TF("status_cov_done_file", data)
		s.notifyWritten(filepath.Join(p.Root, filepath.FromSlash(coverageFile)), true)
		return
	}
	s.status = s.tr.TF("status_cov_done", data)
}

// writeCoverageFile writes the report as LCOV to build/coverage.info under
// the project root. A build folder or file that is a link out of the project
// is refused, as the snapshot store does.
func (s *state) writeCoverageFile(root, path string, rep *coverage.Report) error {
	var b bytes.Buffer
	if err := rep.WriteLCOV(&b); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if !project.Inside(root, dir) {
		s.status = s.tr.TF("write_link_outside", map[string]any{"Name": filepath.Base(dir), "Target": dir})
		return &writeRefused{msg: s.status}
	}
	return s.guardedWriteFile(path, b.Bytes(), 0o644)
}

// coverageSource gives the lines of a project file (CRLF or LF) so that data
// directives are not counted as code; nil when it can not be read.
func (s *state) coverageSource(rel string) []string {
	p := s.ws.Project
	if p == nil {
		return nil
	}
	abs, err := p.Resolve(rel)
	if err != nil {
		return nil
	}
	f, err := fsutil.OpenRegular(abs)
	if err != nil {
		return nil
	}
	defer f.Close()
	buf, _ := io.ReadAll(io.LimitReader(f, maxCoverageSource))
	lines := strings.Split(string(buf), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines
}

func (s *state) layoutCoverage(pp *dockPainter, r image.Rectangle) {
	d := s.dbg
	dbg := s.ctl.Debug() // nil when the session has ended; the last result is still shown
	cs := s.dbgStatus.Coverage
	live := dbg != nil
	rep := s.keep.cov
	running := cs.Mode == ide.CoverageRunning
	// One Record toggle: on while the coverage runs; a click starts it, the
	// next one stops it and reads the result.
	startOK := live && !cs.Busy && s.dbgStatus.Profile.Mode != ide.ProfileSampling
	start := dockBtn{label: s.tr.T("cov_btn_record"), icon: icons.CircleDot, cmd: ide.CmdCoverageStart, on: running, enabled: running && live && !cs.Busy || !running && startOK, tip: s.tr.T("cov_resets")}
	recReason := ""
	if !start.enabled {
		switch {
		case !live:
			recReason = s.tr.T("prof_off_nosession")
		case cs.Busy:
			recReason = s.tr.T("prof_busy")
		default:
			recReason = s.tr.T("cov_off_sampling")
		}
		start.tip = recReason
	}
	start.act = func() {
		if dbg == nil {
			return
		}
		if running {
			dbg.CoverageStop()
		} else {
			s.coverageStart(dbg)
		}
	}
	sr := s.drawDockBtn(pp, image.Pt(0, 0), start)
	col := (sr.Max.X + pp.gtx.Dp(dockBtnGapDp) + d.cw - 1) / d.cw
	col = s.kitButton(pp, 0, col, s.kitBtn(icons.Eraser, s.tr.T("cov_btn_clear"), ide.CmdCoverageClear, rep != nil || running, s.tr.T("cov_off_nodata"), s.coverageClear))
	status, c, tip := "", tok().TextSecondary, ""
	switch {
	case cs.Err != "":
		status, c = s.tr.TF("cov_error", map[string]any{"Err": s.toolErrSentence(cs.ErrKey, cs.Err)}), tok().Error
		tip = s.toolErrTip(cs.ErrKey, cs.Err)
	case cs.Busy:
		status = s.tr.T("prof_busy")
	case running:
		status, c = s.tr.T("cov_running"), tok().Changed
	case rep != nil:
		code, ran := rep.Total()
		status = s.tr.T("cov_nocode")
		if code > 0 {
			status = s.tr.TF("cov_total", map[string]any{"Percent": strconv.FormatFloat(rep.Percent(), 'f', 1, 64), "Ran": ran, "Code": code})
		}
		switch {
		case s.keep.covStale:
			status, c = joinNote(status, s.tr.T("cov_stale")), tok().Error
		case s.fromEarlier(s.keep.covSess):
			status = joinNote(status, s.tr.T("prof_prior"))
		}
		if rep.Truncated {
			status += " " + s.tr.T("cov_truncated")
		}
		if !running {
			status += " " + s.tr.T("cov_resets_short")
		}
	}
	if status == "" {
		status = recReason // no other text: say why Record is off, visibly
	}
	s.errCols(pp, 0, 0, col+1, status, c, tip)
	if rep == nil {
		n := s.hint(pp, 1, r.Dx(), s.tr.T("cov_none"), tok().TextSecondary)
		s.hint(pp, 1+n, r.Dx(), s.tr.T("cov_resets"), tok().Changed)
		return
	}
	pp.cols(0, 1, 0, s.tr.T("cov_head_file"), tok().Accent)
	pp.cols(0, 1, 50, s.tr.T("cov_head_pct"), tok().Accent)
	pp.cols(0, 1, 59, s.tr.T("cov_head_lines"), tok().Accent)
	visible := d.rows() - 2
	if d.have {
		d.freshStop(tabCoverage, &d.snap)
	}
	top := min(d.top[tabCoverage], max(len(rep.Files)-visible, 0))
	d.top[tabCoverage] = top
	for i := 0; i < visible && top+i < len(rep.Files); i++ {
		f := &rep.Files[top+i]
		row := i + 2
		path := f.Path
		first := 1
		for _, l := range f.Lines {
			if l.Hits == 0 {
				first = l.Line // the first line that never ran
				break
			}
		}
		pp.listRow(top+i, len(rep.Files), image.Rect(0, row*d.rowH, r.Dx(), (row+1)*d.rowH), func() { s.showSource(path, first) })
		pc := strconv.FormatFloat(f.Percent(), 'f', 1, 64) + "%"
		pp.cols(0, row, 0, clipRunes(f.Path, 48), tok().Text)
		pp.cols(0, row, 57-len(pc), pc, covColor(f.Percent()))
		pp.cols(0, row, 59, strconv.Itoa(f.Executed)+"/"+strconv.Itoa(len(f.Lines)), tok().TextSecondary)
	}
}

// covColor colours a percentage: green when all ran, red when little did.
func covColor(p float64) color.NRGBA {
	switch {
	case p >= 99.95:
		return tok().Changed
	case p < 50:
		return tok().Error
	}
	return tok().Text
}
