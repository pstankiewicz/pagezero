package mcp

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"pagezero/internal/fsutil"
	"pagezero/internal/ide"
)

// A disk run, or a loader that LOADs and RUNs a second BASIC program, has no
// line table for the program that runs: the session knows only the disk (or
// the first program). On a stop, the BASIC text in memory is compared with the
// built output of the project's BASIC targets, and the line table of the one
// that matches names the file and line.

// maxChainText caps the BASIC text compared (the BASIC area is under 40 KiB).
const maxChainText = 40000

// chainMatch is the result of one comparison, cached while the text in memory
// and the candidate outputs stay the same.
type chainMatch struct {
	text   []byte // the BASIC text in memory when it was compared
	sig    string // size and time of the candidate outputs then
	target string // the matching target; empty: none matches
	lines  ide.Lines
}

// basicChain reports which BASIC target built the program in memory when the
// session's own debug information does not describe it. It adds basic_target
// (and file, line, basic_line) to the stop m. Nothing is added when the
// session's own target is the program, nothing matches, or the text is not
// readable. build says whether a target may be built to get its line table;
// without it only an earlier match is used.
func (s *Server) basicChain(ctx context.Context, d *ide.Debug, m map[string]any, build bool) {
	if _, has := m["file"]; has || d.MachineID() != "c64" {
		return
	}
	hdr, err := d.ReadMemory(0x2B, 4)
	if err != nil {
		return
	}
	start, end := int(hdr[0])|int(hdr[1])<<8, int(hdr[2])|int(hdr[3])<<8
	if start != 0x0801 || end <= start || end-start > maxChainText {
		return
	}
	// Most stops are in programs no target built (machine code with a SYS
	// stub): the first page decides whether any target's output can be this
	// text before all of it is read.
	head, err := d.ReadMemory(uint16(start), min(end-start, chainHead))
	if err != nil || !s.chainCandidate(ctx, start, end-start, head) {
		return
	}
	text, err := d.ReadMemory(uint16(start), end-start)
	if err != nil {
		return
	}
	cm := s.chainFor(ctx, start, text, build)
	if cm == nil || cm.target == "" {
		return
	}
	if d.Basic() && cm.target == s.ranTargetNow() {
		return // the session's own information is right
	}
	m["basic_target"] = cm.target
	m["basic_target_note"] = "The BASIC program in memory is the build output of target " + cm.target + "; its line table gives file and line."
	cur, err := d.ReadMemory(0x39, 2)
	if err != nil || cur[1] == 0xFF {
		return
	}
	line := int(cur[1])<<8 | int(cur[0])
	if line > 63999 {
		return
	}
	m["basic_line"] = line
	if f, n, ok := cm.lines.LineAt(uint16(line)); ok {
		m["file"], m["line"] = f, n
	}
}

// chainHead is how much of the text is compared first.
const chainHead = 256

// chainCandidate reports whether the output of a BASIC target has the size
// of the text in memory (n bytes at start) and begins with head.
func (s *Server) chainCandidate(ctx context.Context, start, n int, head []byte) bool {
	ws, r := s.openWith(ctx, "")
	if r != nil {
		return false
	}
	p := ws.Project()
	buf := make([]byte, 2+len(head))
	for _, name := range basicTargetNames(p) {
		t, _ := p.Target(name)
		abs, err := p.Resolve(filepath.ToSlash(t.Output))
		if err != nil {
			continue
		}
		f, err := os.Open(abs)
		if err != nil {
			continue
		}
		fi, err := f.Stat()
		ok := err == nil && fi.Mode().IsRegular() && fi.Size() == int64(n+2)
		if ok {
			_, err = io.ReadFull(f, buf)
			ok = err == nil && int(buf[0])|int(buf[1])<<8 == start && bytes.Equal(buf[2:], head)
		}
		_ = f.Close()
		if ok {
			return true
		}
	}
	return false
}

// chainFor finds the BASIC target whose output is text (loaded at start).
func (s *Server) chainFor(ctx context.Context, start int, text []byte, build bool) *chainMatch {
	ws, r := s.openWith(ctx, "")
	if r != nil {
		return nil
	}
	p := ws.Project()
	names := basicTargetNames(p)
	if len(names) == 0 {
		return nil
	}
	outs := make([]string, len(names))
	for i, n := range names {
		t, _ := p.Target(n)
		if abs, err := p.Resolve(filepath.ToSlash(t.Output)); err == nil {
			outs[i] = abs
		}
	}
	// sigOf is the size and time of the outputs now.
	sigOf := func() string {
		sig := ""
		for i, n := range names {
			if outs[i] == "" {
				continue
			}
			if fi, err := os.Stat(outs[i]); err == nil {
				sig += fmt.Sprintf("%s:%d:%d;", n, fi.Size(), fi.ModTime().UnixNano())
			}
		}
		return sig
	}
	sig := sigOf()
	s.cmu.Lock()
	c := s.chain
	s.cmu.Unlock()
	if c != nil && c.sig == sig && bytes.Equal(c.text, text) {
		return c
	}
	if !build {
		return nil
	}
	cm := &chainMatch{text: append([]byte(nil), text...), sig: sig}
	// The target of the run first, then the others in file order.
	ran := s.ranTargetNow()
	order := make([]int, 0, len(names))
	for i, n := range names {
		if n == ran {
			order = append(order, i)
		}
	}
	for i, n := range names {
		if n != ran {
			order = append(order, i)
		}
	}
	for _, i := range order {
		if outs[i] == "" || !prgHolds(outs[i], start, text) {
			continue
		}
		w, r := s.openWith(ctx, names[i])
		if r != nil {
			continue
		}
		doc := w.Build(false)
		if doc.OK && doc.Debug == nil && doc.UpToDate {
			doc = w.Build(true) // the debug information comes with a build
		}
		// The build may have rewritten the output: it must still be the text.
		if !doc.OK || doc.Debug == nil || !prgHolds(outs[i], start, text) {
			continue
		}
		cm.target, cm.lines = names[i], ide.NewBasicLines(doc.Debug)
		break
	}
	// A build rewrites the outputs: the signature is that of the files now,
	// or the next stop would not find this match again.
	cm.sig = sigOf()
	s.cmu.Lock()
	s.chain = cm
	s.cmu.Unlock()
	return cm
}

// prgHolds reports whether the PRG file at path loads at start and its data
// is text. The length is compared before the bytes.
func prgHolds(path string, start int, text []byte) bool {
	fi, err := os.Stat(path)
	if err != nil || fi.Size() != int64(len(text)+2) {
		return false
	}
	prg, err := fsutil.ReadCapped(path, int64(maxChainText+2))
	if err != nil || len(prg) != len(text)+2 || int(prg[0])|int(prg[1])<<8 != start {
		return false
	}
	return bytes.Equal(prg[2:], text)
}

// setRanTarget records the target the last run started.
func (s *Server) setRanTarget(t string) {
	s.cmu.Lock()
	s.ranTarget = t
	s.cmu.Unlock()
}

// ranTargetNow is the target the last run started.
func (s *Server) ranTargetNow() string {
	s.cmu.Lock()
	defer s.cmu.Unlock()
	return s.ranTarget
}
