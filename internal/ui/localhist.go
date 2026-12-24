package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"pagezero/internal/fsutil"
	"pagezero/internal/ide"
	"pagezero/internal/localhist"
	"pagezero/internal/settings"
	"pagezero/internal/syntax"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// Local history: the copies of a file kept before PageZero changes it (see
// package localhist), and the panel that lists them, shows a diff against
// the text in the editor and restores one as a single undoable edit.

const (
	lhRows = 8
)

// historyState is everything of the local history in the shell state.
type historyState struct {
	// mu guards store, tried, off and limits: the Git worker opens the store
	// and reads off while the UI polls the store and applies the settings.
	mu     sync.Mutex
	store  *localhist.Store
	tried  bool
	off    bool // [history] enabled = false
	limits localhist.Limits
	p      histPanel
	// mvDone ends when the last move of history entries has ended; the next
	// move waits for it, so a move and its Undo never overlap.
	mvDone chan struct{}
	// reads counts the background reads that will queue a copy (histKeepFileBG).
	reads sync.WaitGroup
}

type histMsg struct {
	gen     int
	list    bool
	vers    []localhist.Version
	hash    string
	ver     uint64
	content []byte
	diff    []string
	note    string // "same", "big", "damaged" or ""
}

type histPanel struct {
	visible, focusReq, closeReq bool
	chrome                      listChrome
	vis                         int // list rows that fit now; 0 means lhRows
	od                          *openDoc
	key, name                   string
	vers                        []localhist.Version
	loaded                      bool
	sel, top                    int
	gen                         int
	msgs                        chan histMsg

	asked              string // hash and buffer version a job was sent for
	askedVer           uint64
	haveHash           string
	haveVer            uint64
	content            []byte
	diff               []string
	note               string
	dtop, dleft        int
	restoreReq, cmpReq bool
	copyReq, saveAsReq bool

	clicks rowClicks

	// hover is the version row under the pointer plus one, or 0; menuReq
	// asks for the context menu at menuAt (panel coordinates); yOff is the
	// panel's offset in the column, for the menu's window position.
	hover   int
	menuReq bool
	menuAt  image.Point
	yOff    int

	rowH, headerH                                    int
	closeBtn, restoreBtn, cmpBtn, copyBtn, saveAsBtn btnState
}

// isOff says the history is off in the settings. It is safe to call from
// any goroutine.
func (h *historyState) isOff() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.off
}

// histConfigure applies the [history] settings.
func (s *state) histConfigure(h settings.History) {
	s.lh.mu.Lock()
	defer s.lh.mu.Unlock()
	s.lh.off = !h.Enabled
	s.lh.limits = localhist.Limits{MaxVersions: h.MaxVersions, MaxDays: h.MaxDays, MaxMB: h.MaxMB}
	if s.lh.store != nil {
		s.lh.store.SetLimits(s.lh.limits)
	}
}

// histPeek returns the store if it is open already; it never opens it.
func (s *state) histPeek() *localhist.Store {
	s.lh.mu.Lock()
	defer s.lh.mu.Unlock()
	return s.lh.store
}

// histStore returns the store, made on first use in the user's cache folder.
func (s *state) histStore() *localhist.Store {
	h := &s.lh
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.tried {
		h.tried = true
		if h.store == nil {
			if d, err := os.UserCacheDir(); err == nil && d != "" {
				h.store = localhist.Open(filepath.Join(d, "pagezero", "history"))
			}
		}
		if h.store != nil {
			h.store.SetLimits(h.limits)
		}
	}
	return h.store
}

// histFlush waits, for at most d, until the pending background reads, the
// moves of entries and the queued writes of the local history have ended, so
// a save right before quit reaches the disk.
func (s *state) histFlush(d time.Duration) {
	done := make(chan struct{})
	mv, st := s.lh.mvDone, s.histPeek()
	go func() {
		defer close(done)
		s.lh.reads.Wait()
		if mv != nil {
			<-mv
		}
		if st != nil {
			st.Wait()
		}
	}()
	select {
	case <-done:
	case <-time.After(d):
	}
}

// histKey is the store key of a file; the project root counts.
// The first use of a file also merges a history kept under the key of
// versions before 1.6, which did not ignore case on macOS (localhist.Adopt).
func (s *state) histKey(abs string) string {
	if st := s.histStore(); st != nil {
		st.Adopt(s.exp.rootPath(), abs, s.histName(abs))
	}
	return localhist.Key(s.exp.rootPath(), abs)
}

// histName is the name kept with a file's versions.
func (s *state) histName(abs string) string {
	if r := s.exp.rootPath(); r != "" {
		if rel, err := filepath.Rel(r, abs); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
	}
	return abs
}

// histKeep queues a copy of content for a file.
func (s *state) histKeep(abs string, data []byte, a localhist.Action) {
	s.histKeepMode(abs, data, a, false)
}

// histKeepMode is histKeep; with safety it keeps content that is not text too
// (a copy of a file a text save is about to replace), marked as binary.
func (s *state) histKeepMode(abs string, data []byte, a localhist.Action, safety bool) {
	if s.lh.isOff() || abs == "" {
		return
	}
	if st := s.histStore(); st != nil {
		if safety {
			// A copy the user was told about: written at once when the
			// queue is full, never dropped.
			st.AddSafe(s.histKey(abs), s.histName(abs), data, a)
			return
		}
		st.Add(s.histKey(abs), s.histName(abs), data, a)
	}
}

// histKeepFile keeps the text a file has on disk now. It reads a regular
// file of at most localhist.MaxFileBytes; the write is in the background.
func (s *state) histKeepFile(abs string, a localhist.Action) {
	s.histKeepFileMode(abs, a, false)
}

// histKeepFileMode is histKeepFile; with safety a file that is not text is
// kept too (see histKeepMode).
func (s *state) histKeepFileMode(abs string, a localhist.Action, safety bool) {
	if s.lh.isOff() || abs == "" {
		return
	}
	fi, err := os.Stat(abs)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > localhist.MaxFileBytes {
		return
	}
	f, err := fsutil.OpenRegular(abs)
	if err != nil {
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, localhist.MaxFileBytes+1))
	if err != nil {
		return
	}
	s.histKeepMode(abs, data, a, safety)
}

// histKeepFileBG is histKeepFile for the UI thread: it stats and opens the
// file at once (the open handle outlives a rename over the file) and reads
// it in the background. Windows cannot rename over an open file, so there
// it reads at once.
func (s *state) histKeepFileBG(abs string, a localhist.Action) {
	s.histKeepFileBGMode(abs, a, false)
}

// histKeepFileBGMode is histKeepFileBG; with safety a file that is not text is
// kept too (see histKeepMode).
func (s *state) histKeepFileBGMode(abs string, a localhist.Action, safety bool) {
	if s.lh.isOff() || abs == "" {
		return
	}
	if runtime.GOOS == "windows" {
		s.histKeepFileMode(abs, a, safety)
		return
	}
	fi, err := os.Stat(abs)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > localhist.MaxFileBytes {
		return
	}
	f, err := fsutil.OpenRegular(abs)
	if err != nil {
		return
	}
	s.lh.reads.Add(1)
	go func() {
		defer s.lh.reads.Done()
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, localhist.MaxFileBytes+1))
		if err == nil {
			s.histKeepMode(abs, data, a, safety)
		}
	}()
}

// histTrack remembers the text the file has on disk now (the buffer that was
// just opened or saved) and its stat. A file that is too big is not tracked.
func (s *state) histTrack(od *openDoc) {
	od.hDisk = nil
	// The text is also what an equal-content touch of the file is compared
	// with (extSameText), so it is kept with the history off, up to 1 MB.
	limit := extHashMax
	if !s.lh.isOff() {
		limit = localhist.MaxFileBytes
	}
	if od.doc.Path == "" || od.doc.Buf.Len() > limit {
		return
	}
	fi, err := os.Stat(od.doc.Path)
	if err != nil || !fi.Mode().IsRegular() {
		return
	}
	var b bytes.Buffer
	if od.doc.Buf.Encode(&b) == nil {
		od.hDisk, od.hMod, od.hSize = b.Bytes(), fi.ModTime(), fi.Size()
	}
}

// histBeforeSave keeps the text a save is about to replace. It is the text
// the window saw last; only when the file changed on disk behind its back
// (or was never tracked) the file is read too, in the background, and both
// are kept.
func (s *state) histBeforeSave(od *openDoc) {
	if s.lh.isOff() || od.doc.Path == "" {
		return
	}
	fi, err := os.Stat(od.doc.Path)
	if err != nil {
		return // a new file: nothing to keep
	}
	if od.hDisk != nil {
		s.histKeep(od.doc.Path, od.hDisk, localhist.ActionSave)
	}
	if od.hDisk == nil || !fi.ModTime().Equal(od.hMod) || fi.Size() != od.hSize {
		// A file that turned binary outside is kept too: the save replaces it.
		s.histKeepFileBGMode(od.doc.Path, localhist.ActionSave, true)
	}
}

// histKeeps says whether the local history will keep the text of a tab: it is
// on and the text is not over the size cap. The reload message that promises
// the discarded edits are kept is chosen by it.
func (s *state) histKeeps(od *openDoc) bool {
	return !s.lh.isOff() && od.doc.Buf.Len() <= localhist.MaxFileBytes
}

// histKeepsFile says whether the local history will keep the version of the
// file on disk, which is what a save over it replaces: it is on and the file
// passes the store's own size and binary rule. A file that cannot be read
// falls back to the tab text.
func (s *state) histKeepsFile(od *openDoc) bool {
	if s.lh.isOff() {
		return false
	}
	fi, err := os.Stat(od.doc.Path)
	if err != nil || !fi.Mode().IsRegular() {
		return s.histKeeps(od)
	}
	if fi.Size() > localhist.MaxFileBytes {
		return false
	}
	f, err := fsutil.OpenRegular(od.doc.Path)
	if err != nil {
		return s.histKeeps(od)
	}
	defer f.Close()
	head := make([]byte, 8192)
	n, _ := io.ReadFull(f, head)
	return localhist.Skip(head[:n]) == ""
}

// histKeepsBinaryFile says whether a save over a file that is not text keeps a
// copy of it: the history is on and the file is not over the size cap.
func (s *state) histKeepsBinaryFile(path string) bool {
	if s.lh.isOff() {
		return false
	}
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular() && fi.Size() <= localhist.MaxFileBytes
}

// histKeepBuffer keeps the text of a buffer (unsaved changes too).
func (s *state) histKeepBuffer(od *openDoc, a localhist.Action) {
	if s.lh.isOff() || od == nil || od.doc.Path == "" || od.doc.Buf.Len() > localhist.MaxFileBytes {
		return
	}
	var b bytes.Buffer
	if od.doc.Buf.Encode(&b) == nil {
		s.histKeep(od.doc.Path, b.Bytes(), a)
	}
}

// ---- commands ----

func (s *state) registerHistoryCommands() {
	d := s.disp
	d.On(ide.CmdFileLocalHistory, s.showLocalHistory)
	d.On(ide.CmdLocalHistoryRestore, func() { s.lh.p.restoreReq = true })
	d.On(ide.CmdLocalHistoryCompare, func() { s.lh.p.cmpReq = true })
	d.On(ide.CmdLocalHistoryCopy, func() { s.lh.p.copyReq = true })
	d.On(ide.CmdLocalHistorySaveAs, func() { s.lh.p.saveAsReq = true })
	d.On(ide.CmdFileClearLocalHistory, s.askClearHistory)
}

// historyState says whether a local history command can run, and why not.
func (s *state) historyCmdState(c ide.Command) (bool, string) {
	switch c {
	case ide.CmdFileLocalHistory:
		t := s.fgroup().cur()
		return gate(t != nil && t.od != nil && t.od.doc.Path != "", whyFile)
	case ide.CmdFileClearLocalHistory:
		return true, ""
	}
	return gate(s.historyReasonFor(c) == "", whyGeneric)
}

// historyReason is why Compare or Copy cannot run now; "" when they can.
func (s *state) historyReason() string { return s.historyReasonFor(ide.CmdLocalHistoryCompare) }

// historyReasonFor is why a local history command cannot run now; "" when
// it can. A version that is not text can be restored (the file's bytes are
// replaced) and saved as a file, not shown, compared or copied.
func (s *state) historyReasonFor(c ide.Command) string {
	p := &s.lh.p
	bin := p.loaded && p.sel >= 0 && p.sel < len(p.vers) && p.vers[p.sel].Binary
	switch {
	case !p.visible || p.od == nil:
		return s.tr.T("why_history_open")
	case !p.loaded || p.sel < 0 || p.sel >= len(p.vers):
		return s.tr.T("why_history_none")
	case c == ide.CmdLocalHistorySaveAs || (c == ide.CmdLocalHistoryRestore && bin):
		return "" // the bytes are read when the command runs
	case bin:
		return s.tr.T("why_history_binary")
	case p.haveHash != p.vers[p.sel].Hash || p.content == nil:
		return s.tr.T("why_history_loading")
	}
	return ""
}

// historyWhy is the reason text of a refused local history command.
func (s *state) historyWhy(c ide.Command) string {
	switch c {
	case ide.CmdFileLocalHistory:
		return s.tr.T("why_history_nofile")
	}
	return s.historyReasonFor(c)
}

func (s *state) showLocalHistory() {
	t := s.fgroup().cur()
	if t == nil || t.od == nil || t.od.doc.Path == "" {
		s.status = s.tr.T("status_lh_nofile")
		return
	}
	p := &s.lh.p
	p.gen++
	*p = histPanel{visible: true, focusReq: true, od: t.od, gen: p.gen, msgs: make(chan histMsg, 8),
		key: s.histKey(t.od.doc.Path), name: filepath.Base(t.od.doc.Path)}
	s.revealResult(resHistory)
	s.closeMenus()
	st, gen, ch, key, wake := s.histStore(), p.gen, p.msgs, p.key, s.wake
	if st == nil {
		p.loaded = true
		return
	}
	go func() {
		st.Wait()
		m := histMsg{gen: gen, list: true, vers: st.Versions(key)}
		select {
		case ch <- m:
		default:
		}
		if wake != nil {
			wake()
		}
	}()
}

func (p *histPanel) hide() {
	p.visible, p.od, p.vers, p.content, p.diff = false, nil, nil, nil, nil
	p.gen++
}

// historyFrame takes in background results and runs the requests of the
// panel. It runs once per frame and does little when the panel is hidden.
func (s *state) historyFrame() {
	p := &s.lh.p
	if !p.visible {
		return
	}
	if p.closeReq || !s.hasDocument(p.od) {
		p.closeReq = false
		p.hide()
		s.focus = true
		return
	}
	for done := false; !done; {
		select {
		case m := <-p.msgs:
			s.histTake(m)
		default:
			done = true
		}
	}
	s.histWantDiff()
	if p.restoreReq {
		p.restoreReq = false
		s.histRestore()
	}
	if p.cmpReq {
		p.cmpReq = false
		s.histCompare()
	}
	if p.copyReq {
		p.copyReq = false
		s.histCopy()
	}
	if p.saveAsReq {
		p.saveAsReq = false
		s.histSaveAs()
	}
}

func (s *state) histTake(m histMsg) {
	p := &s.lh.p
	if m.gen != p.gen {
		return
	}
	if m.list {
		p.vers, p.loaded = m.vers, true
		p.sel, p.top = 0, 0
		return
	}
	p.asked = ""
	if p.sel < 0 || p.sel >= len(p.vers) || p.vers[p.sel].Hash != m.hash {
		return
	}
	p.haveHash, p.haveVer, p.content, p.diff, p.note = m.hash, m.ver, m.content, m.diff, m.note
	p.dtop, p.dleft = 0, 0
	if p.content == nil && m.note == "damaged" {
		p.content = []byte{} // known, but not usable
	}
}

// histWantDiff starts the read and the comparison of the selected version
// when it, or the text of the editor, changed.
func (s *state) histWantDiff() {
	p := &s.lh.p
	if !p.loaded || p.sel < 0 || p.sel >= len(p.vers) {
		return
	}
	v := p.vers[p.sel]
	ver := p.od.doc.Buf.Version()
	if p.haveHash == v.Hash && p.haveVer == ver {
		return
	}
	if p.asked == v.Hash && p.askedVer == ver {
		return
	}
	p.asked, p.askedVer = v.Hash, ver
	buf := p.od.doc.Buf
	big := buf.Len() > 2*localhist.MaxFileBytes
	cur := ""
	if !big {
		cur = string(buf.Bytes())
	}
	st, key, gen, ch, wake := s.histStore(), p.key, p.gen, p.msgs, s.wake
	go func() {
		m := histMsg{gen: gen, hash: v.Hash, ver: ver}
		data, err := st.Content(key, v)
		switch {
		case err != nil:
			m.note = "damaged"
		case v.Binary:
			m.content, m.note = []byte{}, "binary" // never shown, diffed or restored as text
		default:
			m.content = data
			if len(data) == 0 {
				m.content = []byte{}
			}
			if big {
				m.note = "big"
			} else if lines, same, ok := unifiedDiff(string(data), cur); !ok {
				m.note = "big"
			} else if same {
				m.note = "same"
			} else {
				m.diff = lines
			}
		}
		select {
		case ch <- m:
		default:
		}
		if wake != nil {
			wake()
		}
	}()
}

func (p *histPanel) move(d int) {
	if len(p.vers) == 0 {
		return
	}
	p.sel = min(max(p.sel+d, 0), len(p.vers)-1)
	p.reveal()
}

// reveal scrolls the list so that the selected version shows.
func (p *histPanel) reveal() {
	if p.sel < p.top {
		p.top = p.sel
	}
	if p.sel >= p.top+p.rows() {
		p.top = p.sel - p.rows() + 1
	}
}

// rows is how many list rows fit now.
func (p *histPanel) rows() int {
	if p.vis <= 0 {
		return lhRows
	}
	return p.vis
}

// lfText turns line endings into LF, which is what a buffer holds.
func lfText(b []byte) []byte {
	if bytes.IndexByte(b, '\r') < 0 {
		return b
	}
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	return bytes.ReplaceAll(b, []byte("\r"), []byte("\n"))
}

// versionWhen is the time of a version for messages.
func (s *state) versionWhen(v localhist.Version) string {
	return v.Time.Format("2006-01-02 15:04:05")
}

// histRestore puts the selected version into the editor as one undoable
// edit. The text it replaces is kept in the history first.
func (s *state) histRestore() {
	p := &s.lh.p
	if why := s.historyReasonFor(ide.CmdLocalHistoryRestore); why != "" {
		s.status = why
		return
	}
	if p.vers[p.sel].Binary {
		s.histRestoreBinary()
		return
	}
	od, v := p.od, p.vers[p.sel]
	buf := od.doc.Buf
	if buf.ReadOnly() {
		s.status = s.tr.T("status_lh_readonly")
		return
	}
	text := lfText(p.content)
	if bytes.Equal(text, buf.Bytes()) {
		s.status = s.tr.T("status_lh_same")
		return
	}
	s.histKeepBuffer(od, localhist.ActionRestore)
	// Only the changed lines are replaced: the others keep their marks.
	od.ed.ReplaceSpans(lineSpans(buf.Bytes(), text))
	when := s.versionWhen(v)
	s.status = s.tr.TF("status_lh_restored", map[string]any{"When": when})
	s.notify(notice{kind: toastSuccess, key: "localhist", text: s.tr.TF("toast_lh_restored", map[string]any{"When": when, "Name": p.name}),
		acts: []toastAct{{label: s.tr.T("bulk_undo_btn"), primary: true, act: func() {
			if s.hasDocument(od) {
				od.ed.UndoStep()
			}
		}}}})
}

// histVersionBytes reads the kept bytes of version v of the panel's file in
// the background and hands them to then on the UI thread (nil and an error
// message on failure).
func (s *state) histVersionBytes(v localhist.Version, then func(data []byte)) {
	st, key := s.histStore(), s.lh.p.key
	if st == nil {
		s.status = s.tr.T("lh_damaged")
		return
	}
	s.bg(func() func() {
		st.Wait()
		data, err := st.Content(key, v)
		if err != nil {
			data = nil
		}
		return func() {
			if data == nil {
				s.status = s.tr.T("lh_damaged")
				return
			}
			then(data)
		}
	})
}

// histRestoreBinary replaces the bytes of the file with a version that is not
// text, after a question. The file as it is now is kept first as a binary
// safety copy, and an open tab of the file reloads through the guarded write.
func (s *state) histRestoreBinary() {
	p := &s.lh.p
	od, v := p.od, p.vers[p.sel]
	path := od.doc.Path
	name := map[string]any{"Name": p.name, "When": s.versionWhen(v)}
	s.showModal(s.tr.T("lh_restore_bin_title"), s.tr.TF("lh_restore_bin_msg", name),
		modalBtn{label: s.tr.T("lh_restore"), danger: true, act: func() {
			s.histVersionBytes(v, func(data []byte) {
				if !s.hasDocument(od) || od.doc.Path != path {
					return
				}
				s.histKeepFileMode(path, localhist.ActionRestore, true)
				if err := s.guardedWriteFile(path, data, 0o644); err != nil {
					if !isWriteRefused(err) {
						s.status = s.tr.TF("error_save", map[string]any{"Name": p.name, "Err": s.osErrText(err)})
					}
					return
				}
				s.status = s.tr.TF("status_lh_restored_bin", name)
			})
		}},
		modalBtn{label: s.tr.T("btn_cancel"), def: true, cancel: true})
}

// histSaveAs writes the exact bytes of the selected version to a file the
// user picks; never over the file of the panel, which Restore is for.
func (s *state) histSaveAs() {
	p := &s.lh.p
	if why := s.historyReasonFor(ide.CmdLocalHistorySaveAs); why != "" {
		s.status = why
		return
	}
	v, od := p.vers[p.sel], p.od
	ext := filepath.Ext(p.name)
	name := strings.TrimSuffix(p.name, ext) + "-" + v.Time.Format("20060102-150405") + ext
	s.ask1(func() (string, error) {
		if s.dlg.saveFile == nil {
			return "", fmt.Errorf("no dialog")
		}
		return s.dlg.saveFile(name)
	}, func(to string) {
		to = filepath.Clean(to)
		if od.doc.Path != "" && sameFile(od.doc.Path, to) {
			s.status = s.tr.T("status_lh_saveas_same")
			return
		}
		s.histVersionBytes(v, func(data []byte) {
			if err := s.guardedWriteFile(to, data, 0o644); err != nil {
				if !isWriteRefused(err) {
					s.status = s.tr.TF("error_save", map[string]any{"Name": filepath.Base(to), "Err": s.osErrText(err)})
				}
				return
			}
			s.status = s.tr.TF("status_lh_saved_as", map[string]any{"Name": filepath.Base(to)})
		})
	})
}

// histCompare opens the diff of the selected version against the text in
// the editor in a read-only tab.
func (s *state) histCompare() {
	p := &s.lh.p
	if why := s.historyReason(); why != "" {
		s.status = why
		return
	}
	if len(p.diff) == 0 {
		s.status = s.histNote()
		return
	}
	title := s.tr.TF("lh_diff_title", map[string]any{"Name": p.name, "When": s.versionWhen(p.vers[p.sel])})
	od := s.gitOpenText(title, strings.Join(p.diff, "\n")+"\n")
	od.ed.Change = diffMarks(od)
}

// histCopy copies the text of the selected version.
func (s *state) histCopy() {
	p := &s.lh.p
	if why := s.historyReason(); why != "" {
		s.status = why
		return
	}
	if s.gtx.Ops != nil {
		s.gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(string(p.content)))})
	}
	s.status = s.tr.T("status_lh_copied")
}

// histNote is the sentence for a version with no diff lines.
func (s *state) histNote() string {
	switch s.lh.p.note {
	case "same":
		return s.tr.T("lh_same")
	case "big":
		return s.tr.T("lh_diff_big")
	case "damaged":
		return s.tr.T("lh_damaged")
	case "binary":
		return s.tr.T("lh_binary")
	}
	return s.tr.T("lh_diff_loading")
}

// ---- Clear Local History ----

func (s *state) askClearHistory() {
	st := s.histStore()
	if st == nil {
		s.status = s.tr.T("lh_clear_empty")
		return
	}
	go func() {
		st.Wait()
		n, files := st.Size()
		s.lhPending <- func() { s.askClearSized(n, files) }
		if s.wake != nil {
			s.wake()
		}
	}()
}

func (s *state) askClearSized(n int64, files int) {
	if files == 0 {
		s.status = s.tr.T("lh_clear_empty")
		return
	}
	st := s.histStore()
	size := s.num(histSize(n))
	s.showModal(s.tr.T("lh_clear_title"), s.tr.TF("lh_clear_msg", map[string]any{"Size": size, "Files": s.histFiles(files)}),
		modalBtn{label: s.tr.T("lh_clear_yes"), danger: true, act: func() {
			go func() {
				_ = st.Clear()
				s.lhPending <- func() {
					s.status = s.tr.TF("status_lh_cleared", map[string]any{"Size": size})
					if s.lh.p.visible {
						s.lh.p.vers, s.lh.p.sel = nil, 0
					}
				}
				if s.wake != nil {
					s.wake()
				}
			}()
		}},
		modalBtn{label: s.tr.T("btn_cancel"), def: true, cancel: true})
}

// histPendingFrame runs what the background jobs of the history left for
// the UI thread.
func (s *state) histPendingFrame() {
	for {
		select {
		case f := <-s.lhPending:
			f()
		default:
			return
		}
	}
}

func (s *state) histFiles(n int) string {
	data := map[string]any{"N": n}
	switch plCount(n) {
	case 0:
		return s.tr.TF("lh_files_one", data)
	case 1:
		return s.tr.TF("lh_files_few", data)
	}
	return s.tr.TF("lh_files_many", data)
}

func (s *state) histCount(n int) string {
	data := map[string]any{"N": n}
	switch plCount(n) {
	case 0:
		return s.tr.TF("lh_count_one", data)
	case 1:
		return s.tr.TF("lh_count_few", data)
	}
	return s.tr.TF("lh_count_many", data)
}

// histSize is a size for the user: bytes, KB or MB.
func histSize(n int64) string {
	switch {
	case n < 1<<10:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}

// histAgo is how long ago a version was kept, short.
func (s *state) histAgo(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return s.tr.T("lh_ago_now")
	case d < time.Hour:
		return s.tr.TF("lh_ago_min", map[string]any{"N": int(d / time.Minute)})
	case d < 24*time.Hour:
		return s.tr.TF("lh_ago_hour", map[string]any{"N": int(d / time.Hour)})
	}
	return s.tr.TF("lh_ago_day", map[string]any{"N": int(d / (24 * time.Hour))})
}

func (s *state) histActionName(a localhist.Action) string {
	switch a {
	case localhist.ActionReplace:
		return s.tr.T("lh_action_replace")
	case localhist.ActionRename:
		return s.tr.T("lh_action_rename")
	case localhist.ActionDiscard:
		return s.tr.T("lh_action_discard")
	case localhist.ActionRestore:
		return s.tr.T("lh_action_restore")
	case localhist.ActionOutside:
		return s.tr.T("lh_action_outside")
	case localhist.ActionRebuilt:
		return s.tr.T("lh_action_rebuilt")
	}
	return s.tr.T("lh_action_save")
}

// ---- the panel ----

func (p *histPanel) filters() []event.Filter {
	fs := []event.Filter{
		key.FocusFilter{Target: p},
		pointer.Filter{Target: p, Kinds: pointer.Press | pointer.Scroll | pointer.Move | pointer.Enter | pointer.Leave | pointer.Cancel, ScrollX: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}},
	}
	for _, n := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd,
		key.NameLeftArrow, key.NameRightArrow, key.NameReturn, key.NameEnter, key.NameEscape} {
		fs = append(fs, key.Filter{Focus: p, Name: n})
	}
	return fs
}

func (p *histPanel) update(gtx layout.Context, listW int) {
	for {
		ev, ok := gtx.Event(p.filters()...)
		if !ok {
			return
		}
		switch ev := ev.(type) {
		case key.Event:
			if ev.State != key.Press {
				continue
			}
			switch ev.Name {
			case key.NameUpArrow:
				p.move(-1)
			case key.NameDownArrow:
				p.move(1)
			case key.NameHome:
				p.move(-len(p.vers))
			case key.NameEnd:
				p.move(len(p.vers))
			case key.NamePageUp:
				p.dtop = max(p.dtop-p.rows(), 0)
			case key.NamePageDown:
				p.dtop += p.rows()
			case key.NameLeftArrow:
				p.dleft = max(p.dleft-8, 0)
			case key.NameRightArrow:
				p.dleft = min(p.dleft+8, maxDiffLeft)
			case key.NameReturn, key.NameEnter:
				p.restoreReq = true
			case key.NameEscape:
				p.closeReq = true
			}
		case pointer.Event:
			switch ev.Kind {
			case pointer.Move, pointer.Enter:
				p.hover = 0
				if p.rowH > 0 && ev.Position.Y >= float32(p.headerH) && ev.Position.X < float32(listW) {
					if row := (ev.Position.Round().Y-p.headerH)/p.rowH + p.top; row >= 0 && row < len(p.vers) {
						p.hover = row + 1
					}
				}
			case pointer.Leave, pointer.Cancel:
				p.hover = 0
			case pointer.Press:
				gtx.Execute(key.FocusCmd{Tag: p})
				secondary := ev.Buttons == pointer.ButtonSecondary
				if ev.Buttons != pointer.ButtonPrimary && !secondary || p.rowH == 0 || ev.Position.Y < float32(p.headerH) || ev.Position.X >= float32(listW) {
					continue
				}
				row := (ev.Position.Round().Y-p.headerH)/p.rowH + p.top
				if row < 0 || row >= len(p.vers) {
					continue
				}
				p.sel = row
				if secondary {
					p.menuReq, p.menuAt = true, ev.Position.Round()
					p.clicks.reset()
					continue
				}
				if p.clicks.click(row, gtx.Now) {
					p.restoreReq = true
				}
			case pointer.Scroll:
				inList := ev.Position.X < float32(listW)
				switch {
				case inList && ev.Scroll.Y > 0:
					p.top += 3
				case inList && ev.Scroll.Y < 0:
					p.top -= 3
				case ev.Scroll.Y > 0:
					p.dtop += 3
				case ev.Scroll.Y < 0:
					p.dtop -= 3
				}
				if !inList && ev.Scroll.X != 0 {
					p.dleft = min(max(p.dleft+int(ev.Scroll.X), 0), maxDiffLeft)
				}
			}
		}
	}
}

// layoutHistory draws the panel: the versions at the left, the diff against
// the editor's text at the right.
func (s *state) layoutLocalHistory(gtx layout.Context) layout.Dimensions {
	p := &s.lh.p
	p.rowH = gtx.Dp(20)
	p.headerH = p.rowH + gtx.Dp(8)
	p.vis = min(max((gtx.Constraints.Max.Y-p.headerH)/p.rowH, 1), lhRows)
	size := image.Pt(gtx.Constraints.Max.X, p.headerH+p.vis*p.rowH)
	wide := size.X >= gtx.Dp(760)
	narrow := size.X < gtx.Dp(560)
	listW := size.X * 2 / 5
	if !wide {
		listW = size.X * 3 / 5 // the version list keeps its size column
	}
	if narrow {
		listW = size.X / 2
	}
	if p.focusReq {
		p.focusReq = false
		gtx.Execute(key.FocusCmd{Tag: p})
	}
	p.update(gtx, listW)
	if p.menuReq {
		p.menuReq = false
		if p.sel >= 0 && p.sel < len(p.vers) {
			s.openContext([]menuItem{
				{cmd: ide.CmdLocalHistoryCompare},
				{cmd: ide.CmdLocalHistoryRestore},
				{cmd: ide.CmdLocalHistoryCopy},
				{cmd: ide.CmdLocalHistorySaveAs},
			}, s.stackAt(p.yOff, p.menuAt))
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	p.top = min(max(p.top, 0), max(len(p.vers)-p.vis, 0))
	p.reveal()
	rows := 0
	if p.diff != nil {
		rows = len(p.diff)
	}
	p.dtop = min(max(p.dtop, 0), max(rows-p.vis, 0))

	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	st := tok().Editor
	title := s.tr.TF("lh_title", map[string]any{"Name": p.name, "Count": s.histCount(len(p.vers))})
	paint.FillShape(gtx.Ops, st.Background, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, st.Gutter, clip.Rect{Max: image.Pt(size.X, p.headerH)}.Op())
	panelSem(title, s.tr.T("a11y_panel")).add(gtx.Ops)
	event.Op(gtx.Ops, p)
	selColor := p.chrome.begin(gtx, p, size)

	label := func(x, y, w int, txt string, c color.NRGBA) {
		txt = printable(txt)
		if txt == "" || w < 1 {
			return
		}
		if textSpy != nil {
			textSpy(txt)
		}
		if textClipSpy != nil && s.textW(gtx, txt, unit.Sp(12)) > w {
			textClipSpy(txt)
		}
		lb := material.Label(s.th, unit.Sp(12), txt)
		lb.Color, lb.MaxLines, lb.Truncator = c, 1, "…"
		g := gtx
		g.Constraints = layout.Exact(image.Pt(w, p.rowH))
		defer op.Affine(f32.AffineId().Offset(f32.Pt(float32(x), float32(y)))).Push(gtx.Ops).Pop()
		lb.Layout(g)
	}
	pad := gtx.Dp(8)
	bh := p.headerH - gtx.Dp(6)
	by := gtx.Dp(3)
	x := size.X - bh - gtx.Dp(4)
	btn := func(bs *btnState, ic icons.Icon, text string, off bool, cmd ide.Command, withLabel bool) bool {
		spec := btnSpec{icon: ic, variant: kit.Ghost, size: kit.Small, tip: text, off: off, cmd: cmd}
		w := bh
		if withLabel {
			spec.label = text
			w = s.btnW(gtx, spec)
		}
		r := image.Rect(x-(w-bh), by, x+bh, by+bh)
		if withLabel {
			r = image.Rect(x+bh-w, by, x+bh, by+bh)
		}
		x = r.Min.X - gtx.Dp(2) - bh
		return s.btn(gtx, bs, r, spec)
	}
	if s.ownClose() && btn(&p.closeBtn, icons.X, s.tr.T("lh_close"), false, "", false) {
		p.closeReq = true
	}
	off := s.historyReason() != ""
	if btn(&p.saveAsBtn, icons.Download, s.tr.T("lh_save_as"), s.historyReasonFor(ide.CmdLocalHistorySaveAs) != "", ide.CmdLocalHistorySaveAs, wide) {
		p.saveAsReq = true
	}
	if btn(&p.copyBtn, icons.Copy, s.tr.T("lh_copy"), off, ide.CmdLocalHistoryCopy, wide) {
		p.copyReq = true
	}
	if btn(&p.cmpBtn, icons.ArrowLeftRight, s.tr.T("lh_compare"), off || len(p.diff) == 0, ide.CmdLocalHistoryCompare, wide) {
		p.cmpReq = true
	}
	if btn(&p.restoreBtn, icons.Undo2, s.tr.T("lh_restore"), s.historyReasonFor(ide.CmdLocalHistoryRestore) != "", ide.CmdLocalHistoryRestore, wide) {
		p.restoreReq = true
	}
	label(pad, (p.headerH-p.rowH)/2, max(x+bh-pad, 1), title, st.Kinds[syntax.Plain])

	body := image.Rect(0, p.headerH, size.X, size.Y)
	if len(p.vers) == 0 {
		s.layoutLocalHistoryEmpty(gtx, body)
		return layout.Dimensions{Size: size}
	}
	now := time.Now()
	for i := 0; i < p.vis && p.top+i < len(p.vers); i++ {
		idx := p.top + i
		v := p.vers[idx]
		y := p.headerH + i*p.rowH
		if idx == p.sel {
			paint.FillShape(gtx.Ops, selColor, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(listW, y+p.rowH)}.Op())
		} else if idx+1 == p.hover {
			paint.FillShape(gtx.Ops, tok().Hover, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(listW, y+p.rowH)}.Op())
		}
		ago := s.histAgo(v.Time, now)
		act := s.histActionName(v.Action)
		txt := ago + "  " + act + "  " + s.num(histSize(int64(v.Size)))
		if !narrow {
			txt = ago + "  " + v.Time.Format("2006-01-02 15:04") + "  " + act + "  " + s.num(histSize(int64(v.Size)))
		}
		semOnly(gtx, image.Rect(0, y, listW, y+p.rowH), listRowSem(txt, idx == p.sel))
		label(pad, y, listW-2*pad, txt, st.Kinds[syntax.Plain])
	}
	paint.FillShape(gtx.Ops, tok().Border, clip.Rect{Min: image.Pt(listW, p.headerH), Max: image.Pt(listW+1, size.Y)}.Op())
	// The diff.
	dx := listW + 1 + pad/2
	dw := size.X - dx - pad
	switch {
	case p.diff == nil:
		// A note is prose: it wraps by measured width (a binary version's
		// note says what the version can do, so it must stay readable).
		for i, l := range s.wrapW(gtx, s.histNote(), unit.Sp(12), dw, max(p.vis, 1)) {
			label(dx, p.headerH+i*p.rowH, dw, l, tok().TextSecondary)
		}
	default:
		longest := 0
		for i := 0; i < p.vis && p.dtop+i < len(p.diff); i++ {
			longest = max(longest, utf8.RuneCountInString(p.diff[p.dtop+i]))
		}
		p.dleft = min(p.dleft, max(longest-1, 0))
		for i := 0; i < p.vis && p.dtop+i < len(p.diff); i++ {
			l := p.diff[p.dtop+i]
			if textSpy != nil {
				textSpy(diffCut(l, p.dleft))
			}
			s.monoText(gtx, image.Pt(dx, p.headerH+i*p.rowH+s.vcenter(gtx, unit.Sp(12), p.rowH)), diffCut(l, p.dleft), unit.Sp(12), gitDiffColour(l), dw)
		}
	}
	return layout.Dimensions{Size: size}
}

// layoutHistoryEmpty explains when versions are kept.
func (s *state) layoutLocalHistoryEmpty(gtx layout.Context, r image.Rectangle) {
	p := &s.lh.p
	st := tok().Editor
	is, pad := gtx.Dp(24), gtx.Dp(12)
	text := s.tr.T("lh_empty")
	switch {
	case s.lh.isOff():
		text = s.tr.T("lh_empty_off")
	case !p.loaded:
		text = s.tr.T("lh_loading")
	}
	icons.Draw(gtx.Ops, icons.History, image.Rect(pad, r.Min.Y+gtx.Dp(6), pad+is, r.Min.Y+gtx.Dp(6)+is), st.GutterText)
	if textSpy != nil {
		textSpy(text)
	}
	x := pad + is + gtx.Dp(8)
	w := max(r.Dx()-x-pad, gtx.Dp(40))
	lb := material.Label(s.th, unit.Sp(12), text)
	lb.Color, lb.MaxLines = st.Kinds[syntax.Plain], 4
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(w, p.rowH*4)}
	defer op.Affine(f32.AffineId().Offset(f32.Pt(float32(x), float32(r.Min.Y+gtx.Dp(6))))).Push(gtx.Ops).Pop()
	lb.Layout(g)
}

// maxHistMoveFiles bounds how many files of a renamed folder are looked at.
const maxHistMoveFiles = 50000

// histMove makes the history of a file, or of the files under a folder, follow
// a rename or a move from the old path to the new one (the files are at the
// new place already). The work is done off the UI thread. A file whose history
// cannot be moved keeps its old entries and the status says so.
func (s *state) histMove(from, to string) {
	if s.lh.isOff() || from == "" || to == "" {
		return
	}
	st := s.histStore()
	if st == nil {
		return
	}
	root := s.exp.rootPath()
	prev := s.lh.mvDone
	done := make(chan struct{})
	s.lh.mvDone = done
	s.bg(func() func() {
		defer close(done)
		if prev != nil {
			<-prev
		}
		failed := 0
		move := func(oldAbs, newAbs string) {
			name := newAbs
			if root != "" {
				if rel, err := filepath.Rel(root, newAbs); err == nil && !strings.HasPrefix(rel, "..") {
					name = filepath.ToSlash(rel)
				}
			}
			st.Adopt(root, oldAbs, name)
			if st.Move(localhist.Key(root, oldAbs), localhist.Key(root, newAbs), name) != nil {
				failed++
			}
		}
		if fi, err := os.Lstat(to); err == nil && !fi.IsDir() {
			move(from, to)
		} else if err == nil {
			n := 0
			_ = filepath.WalkDir(to, func(p string, d fs.DirEntry, err error) error {
				if err != nil || n >= maxHistMoveFiles {
					return filepath.SkipDir
				}
				if d.IsDir() || !d.Type().IsRegular() {
					return nil
				}
				rel, err := filepath.Rel(to, p)
				if err != nil || strings.HasPrefix(rel, "..") {
					return nil
				}
				n++
				move(filepath.Join(from, rel), p)
				return nil
			})
		}
		return func() {
			if failed > 0 {
				s.status = s.tr.T("lh_move_failed")
			}
		}
	})
}
