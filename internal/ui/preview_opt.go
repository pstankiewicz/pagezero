package ui

import (
	"pagezero/internal/preview"
)

// The optimisation level of the 6502 panel of a C file. The panel starts
// with the `optimize` of the target that owns the file; the button of the
// header steps through the levels, and each tab keeps its own choice
// (openDoc.prevOpt). The choice is the panel's: it is never written to the
// project and the build does not use it.

// previewOptLevels are the levels the panel offers, in the order the button
// steps through them: the names of project.Optimizations.
var previewOptLevels = []string{"default", "none", "size", "speed"}

// previewOptOf is the level a document's panel builds with: its own choice,
// else the target's.
func (s *state) previewOptOf(od *openDoc) string {
	if od == nil {
		return "default"
	}
	return preview.OptimizeName(s.previewOptions(od, s.previewEntry(od))["optimize"])
}

// previewSetOpt gives a document's panel an optimisation level. A name that
// is not one of the levels is refused (false) and changes nothing.
func (s *state) previewSetOpt(od *openDoc, level string) bool {
	if od == nil {
		return false
	}
	for _, l := range previewOptLevels {
		if l == level {
			od.prevOpt = level
			return true
		}
	}
	return false
}

// previewStepOpt moves the current document to the next level and builds
// again.
func (s *state) previewStepOpt() {
	od := s.cur
	if od == nil || !previewIsC(s.previewEntry(od)) {
		return
	}
	cur := s.previewOptOf(od)
	next := previewOptLevels[0]
	for i, l := range previewOptLevels {
		if l == cur {
			next = previewOptLevels[(i+1)%len(previewOptLevels)]
		}
	}
	if s.previewSetOpt(od, next) {
		s.previewRefresh()
	}
}
