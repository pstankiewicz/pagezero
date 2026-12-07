package ui

import (
	"io"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/transfer"
)

// Files dropped on the window.
//
// Gio 0.10.3 gives no way to receive files dropped from the operating system
// (see docs/notes/gio-drag-drop.md): no platform code of its window creates a
// transfer.DataEvent for a drop. This file is the receiving side: it asks Gio
// for "text/uri-list" data, and when Gio (or a later version) sends it, the
// files are handled. Nothing here can be triggered by the OS today; the tests
// send the event themselves.

const (
	dropMime     = "text/uri-list"
	maxDropBytes = 256 << 10
	maxDropFiles = 64
	maxDropPath  = 4096
)

// parseURIList reads a text/uri-list (RFC 2483): one URI per line, "#" lines
// are comments. Only file URIs of this computer give a path; the result is
// bounded in count and length.
func parseURIList(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' || len(line) > maxDropPath {
			continue
		}
		if p, ok := fileURIPath(line, runtime.GOOS); ok {
			out = append(out, p)
			if len(out) == maxDropFiles {
				break
			}
		}
	}
	return out
}

func fileURIPath(raw, goos string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "file" || (u.Host != "" && u.Host != "localhost") {
		return "", false
	}
	p := u.Path
	if goos == "windows" {
		// file:///C:/dir/a.sid gives "/C:/dir/a.sid".
		if len(p) >= 3 && p[0] == '/' && p[2] == ':' {
			p = p[1:]
		}
		p = strings.ReplaceAll(p, "/", `\`)
	}
	if p == "" || strings.ContainsRune(p, 0) || len(p) > maxDropPath {
		return "", false
	}
	return p, true
}

// dropFrame asks Gio for dropped files and handles what arrives.
func (s *state) dropFrame() {
	gtx := s.gtx
	event.Op(gtx.Ops, &s.dropTag)
	for {
		ev, ok := gtx.Event(transfer.TargetFilter{Target: &s.dropTag, Type: dropMime})
		if !ok {
			return
		}
		if d, ok := ev.(transfer.DataEvent); ok {
			s.handleDrop(d)
		}
	}
}

// handleDrop reads the URI list of a data event and handles its files.
func (s *state) handleDrop(d transfer.DataEvent) {
	if d.Type != dropMime || d.Open == nil {
		return
	}
	rc := d.Open()
	data, _ := io.ReadAll(io.LimitReader(rc, maxDropBytes))
	rc.Close()
	s.dropPaths(parseURIList(string(data)))
}

// dropPaths handles dropped files: a .sid is added to the project like the
// Music > Add Tune command does (a copy in music/ when it is outside the
// project, an entry in [[music]], the memory map and the include and player
// commands follow from that entry). Other files are ignored with a message.
func (s *state) dropPaths(paths []string) {
	added := false
	for _, p := range paths {
		if strings.EqualFold(filepath.Ext(p), ".sid") {
			if !added {
				s.openMusic(musicTabTunes)
				added = true
			}
			if s.ws.Project == nil || s.ws.Implicit {
				s.mus.note = s.tr.T("music_no_project")
				s.status = s.mus.note
				return
			}
			s.musicAddPath(p)
			s.status = s.mus.note
			continue
		}
		s.status = s.tr.TF("status_drop_ignored", map[string]any{"Name": filepath.Base(p)})
	}
}
