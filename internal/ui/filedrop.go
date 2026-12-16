package ui

import (
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/transfer"
	"gioui.org/op/clip"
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
	// The handler sits in a window-sized clip: on Gio's implicit root area it
	// would make the root drop out of the semantic tree.
	cl := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, &s.dropTag)
	cl.Pop()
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

// dropPaths handles dropped files and folders (the paths are absolute and
// checked by cleanDropPaths or parseURIList):
//
//   - a folder opens as the project, as File > Open Folder does (it asks
//     about unsaved files first); only the first folder of a drop counts,
//     and the files of the same drop open once it is loaded;
//   - a .sid is added to the project like Music > Add Tune (a copy in music/
//     when it is outside the project, an entry in [[music]]);
//   - a picture the graphics import reads (PNG, JPEG, GIF) opens the import
//     with that file; one per drop;
//   - any other file opens as File > Open File opens it: a C64 graphics file
//     in its editor, a disk image, a program, or text in a tab, with the
//     same size limit; a file outside the project is fine.
//
// What cannot be opened is named in the status line.
func (s *state) dropPaths(paths []string) {
	folder, extraFolders := "", 0
	var files []string
	for _, p := range paths {
		st, err := os.Stat(p)
		switch {
		case err != nil:
			s.status = s.tr.TF("error_open", map[string]any{"Name": filepath.Base(p), "Err": s.osErrText(err)})
		case st.IsDir():
			if folder == "" {
				folder = p
			} else {
				extraFolders++
			}
		case st.Mode().IsRegular():
			files = append(files, p)
		default:
			s.status = s.tr.TF("status_drop_ignored", map[string]any{"Name": filepath.Base(p)})
		}
	}
	if folder == "" {
		s.dropFiles(files)
		return
	}
	s.openFolderThen(folder, func() { s.dropFiles(files) })
	if extraFolders > 0 {
		s.status = s.tr.TF("status_drop_one_folder", map[string]any{"Name": filepath.Base(folder)})
	}
}

// isImportPicture reports whether the graphics import reads the file (and
// the graphics editors do not open it themselves).
func isImportPicture(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".png", ".jpg", ".jpeg", ".gif":
		return true
	}
	return false
}

// dropFiles opens dropped files (see dropPaths).
func (s *state) dropFiles(files []string) {
	musicOpened, picture := false, ""
	for _, p := range files {
		switch {
		case strings.EqualFold(filepath.Ext(p), ".sid"):
			if !musicOpened {
				s.openMusic(musicTabTunes)
				musicOpened = true
			}
			if s.ws.Project == nil || s.ws.Implicit {
				s.mus.note = s.tr.T("music_no_project")
				s.status = s.mus.note
				continue
			}
			s.musicAddPath(p)
			s.status = s.mus.note
		case isImportPicture(p) && !s.isGfxArg(p):
			if picture != "" || s.gfx.imp != nil {
				s.status = s.tr.TF("status_drop_one_picture", map[string]any{"Name": filepath.Base(p)})
				continue
			}
			if s.gfxRefused() {
				continue
			}
			picture = p
			s.startImport()
			if a := s.gfx.ask; a != nil {
				a.ed.SetText(p)
				a.ed.SetCaret(len(p), len(p))
			}
			s.loadImage(p)
		default:
			s.openPath(p)
		}
	}
}
