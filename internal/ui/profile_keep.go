package ui

import (
	buildres "pagezero/internal/build"
	"pagezero/internal/coverage"
	"pagezero/internal/debuginfo"
	"pagezero/internal/ide"
	"pagezero/internal/profiler"
)

// The last profile and the last timeline outlive the debug session that made
// them: the heat map and the lists stay, marked as from the last session,
// until the user clears them, a new profile starts, or a rebuild moved the
// code (then the heat map goes off and the lists say they are of the old
// build). The debug session itself only holds a result while it lives; this
// is the window's copy.
type keptResults struct {
	a      *profiler.Analysis
	aSess  int // the debug session that made it ([state.sessionN])
	aGen   uint64
	aInfo  *debuginfo.Info // the build it was measured on
	aStale bool

	tl      *profiler.Timeline
	tlSess  int
	tlGen   uint64
	tlInfo  *debuginfo.Info
	tlStale bool

	// The code coverage report and the debug session and build it is of; covHide
	// turns the gutter markers off (View > Show Code Coverage).
	cov      *coverage.Report
	covSess  int
	covGen   uint64
	covInfo  *debuginfo.Info
	covStale bool
	covHide  bool

	resSeen *buildres.Result // the last build looked at for staleness
}

func (k *keptResults) any() bool { return k.a != nil || k.tl != nil || k.cov != nil }

// keepSync takes in new results of the debug session, forgets cleared ones
// and marks what a new build made stale. It runs every frame and costs a few
// comparisons unless something changed.
func (s *state) keepSync(ds ide.DebugStatus, res *buildres.Result) {
	k := &s.keep
	var info *debuginfo.Info
	if d := s.ctl.Debug(); d != nil && ds.Active {
		info = d.Info()
	}
	if ds.Active {
		if p := ds.Profile; p.Analysis != nil && (k.aSess != s.sessionN || k.aGen != p.Gen) {
			k.a, k.aSess, k.aGen, k.aInfo = p.Analysis, s.sessionN, p.Gen, info
			s.tut.profiles++
			k.aStale = res != nil && res.OK && res.Debug != nil && !ide.SameLayout(info, res.Debug)
		} else if p.Analysis == nil && k.a != nil && k.aSess == s.sessionN && k.aGen != p.Gen {
			k.a = nil // cleared in the session
		}
		if t := ds.Timeline; t.Timeline != nil && (k.tlSess != s.sessionN || k.tlGen != t.Gen) {
			k.tl, k.tlSess, k.tlGen, k.tlInfo = t.Timeline, s.sessionN, t.Gen, info
			s.tut.timelines++
			k.tlStale = res != nil && res.OK && res.Debug != nil && !ide.SameLayout(info, res.Debug)
		}
	}
	s.coverageSync(ds, info)
	if res != k.resSeen {
		k.resSeen = res
		if res != nil && res.OK && res.Debug != nil {
			if k.cov != nil && !k.covStale {
				k.covStale = !ide.SameLayout(k.covInfo, res.Debug)
			}
			if k.a != nil && !k.aStale {
				k.aStale = !ide.SameLayout(k.aInfo, res.Debug)
			}
			if k.tl != nil && !k.tlStale {
				k.tlStale = !ide.SameLayout(k.tlInfo, res.Debug)
			}
		}
	}
}

// fromEarlier reports whether a result of session sess is not of the session
// that runs now (or none runs).
func (s *state) fromEarlier(sess int) bool {
	return !s.dbgStatus.Active || sess != s.sessionN
}

// profileClear drops the last profile (the heat map goes off).
func (s *state) profileClear() {
	if d := s.ctl.Debug(); d != nil {
		d.ProfileClear()
	}
	s.keep.a = nil
}

// timelineClear drops the last timeline.
func (s *state) timelineClear() {
	s.keep.tl = nil
	if s.dbg != nil {
		s.dbg.tlView = nil
		s.dbg.sel[tabTimeline], s.dbg.top[tabTimeline] = 0, 0
	}
}
