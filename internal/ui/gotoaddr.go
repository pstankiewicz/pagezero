package ui

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"

	"pagezero/internal/ide"
	"pagezero/internal/symidx"
)

// Go to address and go to BASIC line, in the Go menu. The address goes
// through the same resolver as the memory cell documentation, so every
// notation and every symbol it knows works, and the answer comes from the
// address map of the last build (every language and toolchain that writes
// one), or from the zpasm assembly of the gutter.

// gotoAddress goes to the source line that produced the address in text.
func (s *state) gotoAddress(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	addr, err := ide.ParseGotoAddr(text, s.memEnv())
	if err != nil {
		s.status = s.tr.TF("goto_addr_invalid", map[string]any{"Text": cutText(text, 40)})
		return
	}
	name := fmt.Sprintf("$%04X", addr)
	if loc, ok := ide.FindAddrLine(s.buildInfo(), addr); ok {
		if s.openFileLine(loc.File, loc.Line, max(loc.Col-1, 0)) {
			s.status = s.tr.TF("goto_addr_done", map[string]any{"Addr": name, "File": loc.File, "Line": loc.Line})
			if !s.mapFileFresh(loc.File) {
				s.status += " " + s.tr.T("goto_addr_stale")
			}
		}
		return
	}
	if file, line, ok := s.gut.Latest().LineAt(int(addr)); ok {
		if s.openFileLine(file, line, 0) {
			s.status = s.tr.TF("goto_addr_done", map[string]any{"Addr": name, "File": file, "Line": line})
		}
		return
	}
	if s.buildInfo() == nil {
		s.status = s.tr.TF("goto_addr_nobuild", map[string]any{"Addr": name})
		return
	}
	s.status = s.tr.TF("goto_addr_none", map[string]any{"Addr": name})
}

// openFileLine opens a project-relative file and puts the caret on a 1-based
// line and a 0-based column. It reports whether the file was opened.
func (s *state) openFileLine(rel string, line, col int) bool {
	if s.ws.Project == nil {
		return false
	}
	abs, err := s.ws.Project.Resolve(rel)
	if err != nil {
		s.status = s.tr.TF("error_open", map[string]any{"Name": rel, "Err": s.osErrText(err)})
		return false
	}
	if _, err := os.Stat(abs); errors.Is(err, fs.ErrNotExist) {
		// A list built before the file was deleted or moved still names it.
		s.status = s.tr.TF("file_gone_rel", map[string]any{"Name": rel})
		return false
	}
	if !s.openPath(abs) {
		return false
	}
	if t := s.fgroup().cur(); t != nil && t.od != nil {
		gotoPos(t.ed, line-1, col)
	}
	return true
}

// askGoToBasicLine asks for a BASIC line number and goes to it.
func (s *state) askGoToBasicLine() {
	s.ask(s.tr.T("goto_basic_prompt"), "", nil, s.gotoBasicLine)
}

// gotoBasicLine goes to BASIC line number text: in the shown file when it is
// BASIC, else in the BASIC files of the project.
func (s *state) gotoBasicLine(text string) {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || n < 0 || n > 63999 {
		s.status = s.tr.T("goto_basic_invalid")
		return
	}
	if t := s.fgroup().cur(); t != nil && t.od != nil && t.od.doc.Lang.ID == "basic" {
		if line, ok := ide.FindBasicLine(t.od.doc.Buf, n); ok {
			gotoPos(t.ed, line, 0)
			return
		}
		s.status = s.tr.TF("goto_basic_none", map[string]any{"N": n})
		return
	}
	// Not in a BASIC file: the BASIC files of the project.
	var hits []ide.SymHit
	if x := s.symReady(); x != nil {
		for _, h := range x.Lookup(strconv.Itoa(n)) {
			if h.Kind == symidx.KindLine && h.Lang == symidx.LangBasic {
				hits = append(hits, h)
			}
		}
	}
	switch len(hits) {
	case 0:
		s.status = s.tr.TF("goto_basic_nofile", map[string]any{"N": n})
	case 1:
		s.openFileLine(hits[0].File, hits[0].Line+1, 0)
	default:
		items := make([]palItem, len(hits))
		for i, h := range hits {
			items[i] = palItem{title: h.File, shortcut: s.tr.TF("lang_detail_line", map[string]any{"N": h.Line + 1}), enabled: true, line: h.Line, file: h.File}
		}
		s.openRefs(s.tr.TF("goto_basic_several", map[string]any{"N": n}), items)
	}
}

// cutText cuts a string to n bytes for a message (at a rune boundary).
func cutText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n] + "…"
}
