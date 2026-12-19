package ui

import (
	"os"
	"strings"
	"time"

	"pagezero/internal/debuginfo"
	"pagezero/internal/gutter"
	"pagezero/internal/ide"
	"pagezero/internal/langedit"
	"pagezero/internal/settings"
	"pagezero/internal/symidx"
)

// Inlay hints: a dimmed text after a line (the address of a label, the value of
// a constant or #define, the size of a data line, the BASIC name of a long
// variable, the colour a POKE sets). They are computed for the visible lines
// only, from the text of the line and the symbols of the last assembly or
// build, and cached for one version of the text and of the symbols, so a frame
// that changes nothing costs a map lookup per line.

// inlayKey is what the hints of a document depend on.
type inlayKey struct {
	ver  uint64
	snap *gutter.Snapshot
	info *debuginfo.Info
	gen  uint64 // info.Generation(): a rename changes the names in the map
}

// buildInfo is the address map of the last build (or of the debug session).
// A test may set infoOverride to stand in for it.
func (s *state) buildInfo() *debuginfo.Info {
	if s.infoOverride != nil {
		return s.infoOverride
	}
	return s.ctl.DebugInfo()
}

// setInlay shows or hides the hints; save writes the choice to the settings
// file.
func (s *state) setInlay(on, save bool) {
	s.inlay = on
	if !save || s.cfg == nil {
		return
	}
	path := s.cfg.SettingsPath()
	s.saveSetting(func(x *settings.Settings) { x.Editor.InlayHints = on }, func() error { return settings.SetEditorInlayHints(path, on) },
		func() { s.setInlay(!on, false) }, nil)
}

// inlayEligible says the hints are on for the document's language.
func (s *state) inlayEligible(od *openDoc) bool {
	if !s.inlay || od == nil {
		return false
	}
	switch symidx.LangOf(od.doc.Path) {
	case symidx.LangAsm, symidx.LangC, symidx.LangProg8, symidx.LangBasic, symidx.LangSBasic:
		return true
	}
	switch od.doc.Lang.ID {
	case "asm", "prog8", "basic", "sbasic":
		return true
	}
	return false
}

// symbolValue finds the value of a name in the last assembly, build or
// project: a label's address or a constant.
func (s *state) symbolValue(name string) (int64, bool) {
	if sym, ok := s.gut.Latest().Symbol(name); ok {
		return sym.Value, true
	}
	if info := s.buildInfo(); info != nil {
		if sym, ok := info.Lookup(name); ok {
			return int64(sym.Addr), true
		}
	}
	return 0, false
}

// lineCell is the address and size of what a 0-based line of a document
// produced: from the zpasm assembly of the gutter, else from the address map
// of the last build while the buffer still is the file that was built.
func (s *state) lineCell(od *openDoc, line int) (addr, bytes int, ok bool) {
	rel := s.relPath(od)
	if rel == "" {
		return 0, 0, false
	}
	if c := s.gut.Latest().Cell(rel, line); c.OK {
		return c.Addr, c.Bytes, true
	}
	if !s.mapFresh(od, rel) {
		return 0, 0, false
	}
	return infoCell(s.buildInfo(), rel, line)
}

// infoCell reads the address and size of a 0-based line from an address map.
func infoCell(info *debuginfo.Info, rel string, line int) (addr, bytes int, ok bool) {
	if info == nil {
		return 0, 0, false
	}
	rs := info.AddrsOf(rel, line+1)
	if len(rs) == 0 {
		return 0, 0, false
	}
	for _, r := range rs {
		if r.End > r.Start {
			bytes += int(r.End - r.Start)
		}
	}
	return int(rs[0].Start), min(bytes, 0xFFFF), rs[0].Start < 0x10000
}

// freshTTL is how long the answer of mapFileFresh is kept: a stat of the file
// per second at most.
const freshTTL = time.Second

type freshEntry struct {
	info *debuginfo.Info
	at   time.Time
	ok   bool
}

// mapFresh says the address map of the last build still describes a document:
// its buffer is not edited and the file on disk is the one the build read.
func (s *state) mapFresh(od *openDoc, rel string) bool {
	return !od.doc.Buf.Modified() && s.mapFileFresh(rel)
}

// mapFileFresh compares a project file with the size and time the build
// recorded (debuginfo.Info.Stamps). A map without a stamp for the file is
// taken as fresh: nothing says otherwise.
func (s *state) mapFileFresh(rel string) bool {
	info := s.buildInfo()
	if info == nil {
		return true
	}
	st, ok := info.StampOf(rel)
	if !ok || s.ws.Project == nil {
		return true
	}
	if e, ok := s.fresh[rel]; ok && e.info == info && time.Since(e.at) < freshTTL {
		return e.ok
	}
	fresh := false
	if abs, err := s.ws.Project.Resolve(rel); err == nil {
		if fi, err := os.Stat(abs); err == nil {
			fresh = fi.Size() == st.Size && fi.ModTime().UnixNano() == st.ModTime
		}
	}
	if s.fresh == nil || len(s.fresh) > 1024 {
		s.fresh = map[string]freshEntry{}
	}
	s.fresh[rel] = freshEntry{info, time.Now(), fresh}
	return fresh
}

// inlayFor returns the hint function of a document's view.
func (s *state) inlayFor(od *openDoc) func(line int) string {
	return func(line int) string {
		key := inlayKey{ver: od.doc.Buf.Version(), snap: s.gut.Latest(), info: s.buildInfo(), gen: s.buildInfo().Generation()}
		if od.inlayCache == nil || od.inlayKey != key || len(od.inlayCache) > 4096 {
			od.inlayKey, od.inlayCache = key, map[int]string{}
		}
		if h, ok := od.inlayCache[line]; ok {
			return h
		}
		h := s.inlayLine(od, line)
		od.inlayCache[line] = h
		return h
	}
}

func (s *state) inlayLine(od *openDoc, line int) string {
	buf := od.doc.Buf
	if line < 0 || line >= buf.Lines() {
		return ""
	}
	if p, ok := s.langProvider(od).(langedit.Hinter); ok && symidx.LangOf(od.doc.Path) != symidx.LangAsm {
		return p.Hint(buf, line)
	}
	row := buf.Line(line, nil)
	if len(row) > 400 {
		return ""
	}
	text := strings.TrimRight(string(row), "\r")
	env := ide.InlayEnv{
		Symbol: s.symbolValue,
		Cell:   func() (int, int, bool) { return s.lineCell(od, line) },
		Tr:     s.inlayTr,
	}
	switch symidx.LangOf(od.doc.Path) {
	case symidx.LangAsm:
		return ide.InlayAsm(text, env)
	case symidx.LangC:
		return ide.InlayC(text, env)
	case symidx.LangProg8:
		return ide.InlayProg8(text, env)
	}
	switch od.doc.Lang.ID {
	case "asm":
		return ide.InlayAsm(text, env)
	case "prog8":
		return ide.InlayProg8(text, env)
	}
	return ""
}

// inlayTr translates the messages of the hints of package ide.
func (s *state) inlayTr(id string, data map[string]any) string {
	switch id {
	case "inlay_bytes":
		return s.tr.TF("inlay_bytes", data)
	case "inlay_byte":
		return s.tr.T("inlay_byte")
	}
	return id
}
