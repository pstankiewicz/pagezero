package ui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"os"
	"pagezero/internal/extools"
	"pagezero/internal/ui/kit"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"pagezero/internal/editor/view"
	"pagezero/internal/fsutil"
	"pagezero/internal/ide"
	"pagezero/internal/memmap"
	"pagezero/internal/music"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/theme"
	"pagezero/internal/toolchain"
	"pagezero/internal/ui/icons"
)

// The Music panel is a panel under the editor, like the memory map: the tunes
// of the project and what to do with them, and the sound effects editor. While
// it is hidden nothing is read, drawn or running; the external programs
// (sidreloc, the trackers) are started only by the keys and commands of the
// user and only from the paths in the user's settings.

const (
	musicRows = 12 // text rows of the body

	musicTabTunes = 0
	musicTabSFX   = 1
)

// tuneRow is a [[music]] entry of the project with what was read from its file.
type tuneRow struct {
	m         project.Music
	info      *music.Info
	err       error
	conflicts []music.Conflict
	under     []string
	free      byte
	hasFree   bool
}

// musicJob is an external program running in the background.
type musicJob struct {
	kind   string // "reloc" or "export"
	name   string
	done   chan musicResult
	start  time.Time
	proj   *project.Project   // the project the job was started in
	ctx    context.Context    // the program runs under it
	cancel context.CancelFunc // stops the program
}

type musicResult struct {
	out    string // the file made
	output string // what the program printed
	err    error
	info   *music.Info
	old    string // the tune file a relocation started from (project-relative)
	rel    string // the new tune file (project-relative)
}

type musicUI struct {
	// trkUnset caches whether the tracker trkID has no program set; it is read
	// again after a second (the settings file is not read every frame).
	trkID       string
	trkUnset    bool
	trkBusy     bool // a check of the program is running
	trkStarting bool // the tracker start waits for its program lookup
	trkAt       time.Time
	visible     bool
	tab         int
	tag         hit
	focusReq    bool
	rowH, cw    int
	metric      unit.Metric
	zones       []zone
	note        string
	// mouse is the pointer in the panel (mouseIn: it is over it), for the
	// hover look of rows and buttons; tipID and tipSince are the tooltip
	// being waited for.
	mouse    image.Point
	mouseIn  bool
	tipID    string
	tipSince time.Time

	proj  *project.Project // the project the tunes were read for
	tunes []tuneRow
	sel   int

	prompt prompt
	job    *musicJob
	sess   *music.Session
	// sessTune and sessID say which tune the running tracker is for.
	sessTune string
	sessID   string

	sfx sfxUI
}

func (s *state) registerMusicCommands() {
	d := &s.disp
	d.On(ide.CmdMusicToggle, func() { s.toggleMusic(musicTabTunes) })
	d.On(ide.CmdSFXToggle, func() { s.toggleMusic(musicTabSFX) })
	d.On(ide.CmdMusicAdd, func() { s.openMusic(musicTabTunes); s.musicAdd() })
	d.On(ide.CmdMusicInclude, func() { s.musicInsert(false) })
	d.On(ide.CmdMusicPlayer, func() { s.musicInsert(true) })
	d.On(ide.CmdMusicReloc, func() { s.openMusic(musicTabTunes); s.musicReloc() })
	d.On(ide.CmdMusicTracker, func() { s.openMusic(musicTabTunes); s.musicTracker() })
	d.On(ide.CmdMusicExport, func() { s.openMusic(musicTabTunes); s.musicExport() })
	d.On(ide.CmdMusicSIDChips, func() { s.openMusic(musicTabTunes); s.musicSIDChips() })
	d.On(ide.CmdSFXExport, func() { s.openMusic(musicTabSFX); s.sfxExport() })
	s.mus.prompt.ed.SingleLine = true
	s.mus.prompt.ed.Submit = true
}

func (s *state) toggleMusic(tab int) {
	m := &s.mus
	if m.visible && m.tab == tab {
		s.closeMusic()
		return
	}
	s.openMusic(tab)
}

func (s *state) openMusic(tab int) {
	m := &s.mus
	m.visible, m.tab, m.focusReq = true, tab, true
	m.note = ""
	m.proj = nil // read again
	if tab == musicTabSFX {
		s.sfxOpen()
	}
}

func (s *state) closeMusic() {
	m := &s.mus
	if m.sfx.dirty {
		// The edits stay in the bank, so nothing is lost; say that they are
		// not saved, since the panel (and its " *" marker) is going away.
		s.status = s.tr.T("music_sfx_unsaved_closed")
	}
	m.visible = false
	m.tunes, m.proj = nil, nil
	m.prompt.active = false
	s.sfxStopAudition()
	s.focus = true
}

// ---- reading the project ----

// musicLoad reads the tunes of the project's [[music]] entries when the
// project changed since they were read.
func (s *state) musicLoad(force bool) {
	m := &s.mus
	p := s.ws.Project
	if !force && m.proj == p && m.tunes != nil {
		return
	}
	m.proj = p
	m.tunes = m.tunes[:0]
	if p == nil {
		return
	}
	var segs []memmap.Segment
	if mm := s.mm.m; mm != nil {
		for _, sg := range mm.Segments {
			if sg.Kind != memmap.KindMusic {
				segs = append(segs, sg)
			}
		}
	}
	for _, t := range p.Targets {
		for _, sg := range t.Segments {
			if sg.Size > 0 {
				segs = append(segs, memmap.Segment{Name: sg.Name, Kind: memmap.KindData, Start: uint32(sg.Start), End: uint32(sg.Start + sg.Size)})
			}
		}
	}
	mach := s.machineProfile()
	var infos []*music.Info
	for _, e := range p.Music {
		r := tuneRow{m: e}
		abs, err := p.Resolve(e.File)
		if err == nil {
			r.info, err = music.Read(abs)
		}
		r.err = err
		m.tunes = append(m.tunes, r)
		infos = append(infos, r.info)
	}
	for i := range m.tunes {
		r := &m.tunes[i]
		if r.info == nil {
			continue
		}
		others := append([]memmap.Segment(nil), segs...)
		for j, o := range infos {
			if j != i && o != nil {
				sg := o.Segment()
				sg.Name = m.tunes[j].m.Name
				others = append(others, sg)
			}
		}
		r.conflicts = r.info.Conflicts(others, mach)
		r.under = r.info.UnderROM(mach)
		r.free, r.hasFree = r.info.FreePage(others, mach)
	}
	m.sel = min(max(m.sel, 0), max(len(m.tunes)-1, 0))
}

// musicChips returns the SID chip addresses of the project's tunes for the
// debugger's SID registers; $D400 alone when there are none.
func (s *state) musicChips() []uint16 {
	p := s.ws.Project
	if p == nil {
		return nil
	}
	var infos []*music.Info
	for i, e := range p.Music {
		if i >= maxDeclaredTunes {
			break
		}
		if abs, err := p.Resolve(e.File); err == nil {
			if in, err := music.Read(abs); err == nil {
				infos = append(infos, in)
			}
		}
	}
	return music.ChipAddrs(infos, p.SIDChipAddrs()...)
}

func (s *state) reloadProject() {
	p := s.ws.Project
	if p == nil {
		return
	}
	if np, err := project.Load(p.Root); err == nil {
		s.ws.Project = np
		s.mm.built = false
	}
	s.musicLoad(true)
}

// userSettings gives the user's settings from the in-memory snapshot (the
// defaults until the first load ends). It never touches the disk, so the UI
// thread may call it anywhere. A write through the settings package replaces
// the snapshot at once; an edit of the file by hand is seen by the next
// reload (hwRefresh, languageRecheck).
func (s *state) userSettings() settings.Settings {
	if s.cfg == nil {
		return settings.Default()
	}
	s.hwRefresh()
	s.hw.mu.Lock()
	defer s.hw.mu.Unlock()
	if !s.hw.snapOK {
		return settings.Default()
	}
	return s.hw.snap
}

// loadSettingsFile reads the settings file now. Only a goroutine other than
// the UI one may call it; the result is current but costs a disk read.
func (s *state) loadSettingsFile() settings.Settings {
	set, _ := s.loadSettingsFileErr()
	return set
}

// loadSettingsFileErr is loadSettingsFile with the reason a file that exists
// could not be read (the defaults come with it).
func (s *state) loadSettingsFileErr() (settings.Settings, error) {
	s.settingsReads.Add(1)
	if s.cfg == nil {
		return settings.Default(), nil
	}
	set, _, err := settings.Load(s.cfg.SettingsPath())
	if err != nil {
		return settings.Default(), err
	}
	return set, nil
}

// ---- adding a tune ----

// musicAdd adds the .sid selected in the explorer, or asks for a path.
func (s *state) musicAdd() {
	if s.ws.Project == nil || s.ws.Implicit {
		s.mus.note = s.tr.T("music_no_project")
		return
	}
	if n := s.exp.sel; n != nil && !n.dir && strings.EqualFold(filepath.Ext(n.path), ".sid") {
		s.musicAddPath(n.path)
		return
	}
	p := &s.mus.prompt
	p.active, p.label, p.focus = true, s.tr.T("music_prompt_add"), true
	p.commit = func(text string) { s.musicAddPath(strings.Trim(strings.TrimSpace(text), `"'`)) }
	p.ed.SetText("")
}

// musicAddPath puts a .sid file in the project: a file inside the project
// folder is listed as it is, any other is copied into music/ first. The
// project file gets the entry.
//
// It returns the project-relative path of the tune, or "" when it could not be
// added. A tune that is in the project already counts as added.
func (s *state) musicAddPath(from string) string {
	m := &s.mus
	p := s.ws.Project
	if from == "" || p == nil {
		return ""
	}
	abs, err := filepath.Abs(from)
	if err != nil {
		m.note = s.tr.TF("music_add_failed", map[string]any{"Err": s.osErrText(err)})
		return ""
	}
	f, err := fsutil.OpenRegular(abs)
	if err != nil {
		m.note = s.tr.TF("music_add_failed", map[string]any{"Err": s.osErrText(err)})
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(f, music.MaxFile+1))
	f.Close()
	if err == nil {
		_, err = music.Analyze(abs, data)
	}
	if err != nil {
		m.note = s.musicErr(err)
		return ""
	}
	// Before a copy is made: a refusal must leave nothing behind.
	if msg := s.tomlEditBlocked(); msg != "" {
		m.note = msg
		return ""
	}
	rel, inside := p.Rel(abs)
	if !inside {
		rel, err = copyTune(p, abs, data)
		if err != nil {
			m.note = s.tr.TF("music_add_failed", map[string]any{"Err": s.osErrText(err)})
			return ""
		}
	}
	if !music.SafeRel(rel) {
		m.note = s.tr.T("music_bad_name")
		return ""
	}
	switch err := project.AddMusic(p.Root, project.Music{File: rel}); {
	case errors.Is(err, project.ErrMusicExists):
		m.note = s.tr.TF("music_exists", map[string]any{"File": rel})
		return rel
	case err != nil:
		m.note = s.tr.TF("music_add_failed", map[string]any{"Err": s.osErrText(err)})
		return ""
	}
	s.tomlEdited()
	s.reloadProject()
	for i, t := range m.tunes {
		if t.m.File == rel {
			m.sel = i
		}
	}
	m.note = s.tr.TF("music_added", map[string]any{"File": rel})
	return rel
}

// copyTune copies a tune from outside the project into music/ and returns its
// project-relative path. It never overwrites a file.
func copyTune(p *project.Project, abs string, data []byte) (string, error) {
	base := strings.ReplaceAll(filepath.Base(abs), " ", "_")
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if err := os.MkdirAll(filepath.Join(p.Root, "music"), 0o755); err != nil {
		return "", err
	}
	for n := 1; n < 100; n++ {
		name := stem + ext
		if n > 1 {
			name = fmt.Sprintf("%s-%d%s", stem, n, ext)
		}
		rel := "music/" + name
		if err := project.CheckRelPath(rel); err != nil {
			return "", err
		}
		dst, err := p.Resolve(rel)
		if err != nil {
			return "", err
		}
		w, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = w.Write(data)
		if cerr := w.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			_ = os.Remove(dst)
			return "", err
		}
		return rel, nil
	}
	return "", errors.New("too many files with this name")
}

// musicErr words the errors of music.Analyze.
func (s *state) musicErr(err error) string {
	switch {
	case errors.Is(err, music.ErrBASIC):
		return s.tr.T("music_err_basic")
	case errors.Is(err, music.ErrMUS):
		return s.tr.T("music_err_mus")
	case errors.Is(err, music.ErrNotSID):
		return s.tr.T("music_err_not_sid")
	case errors.Is(err, music.ErrTooBig):
		return s.tr.T("music_err_big")
	}
	return s.tr.TF("music_err_bad", map[string]any{"Err": s.osErrText(err)})
}

// ---- inserting code ----

// musicDialect picks the language to write for the shown file: the
// assembler of the target that builds it, or by its extension.
func (s *state) musicDialect() (music.Dialect, bool) {
	od := s.cur
	if od == nil || od.doc.Path == "" {
		return "", false
	}
	switch strings.ToLower(filepath.Ext(od.doc.Path)) {
	case ".c", ".h":
		return music.CC65, true
	case ".p8":
		return music.Prog8, true
	}
	return music.DialectFor(s.curAssembler())
}

// curAssembler is the assembler of the target that builds the shown file, or
// "auto" when no target names it.
func (s *state) curAssembler() string {
	asm := "auto"
	if rel := s.relPath(s.cur); rel != "" && s.ws.Project != nil {
		for _, t := range s.ws.Project.Targets {
			for _, src := range t.Sources {
				if src == rel {
					asm = t.Assembler
				}
			}
		}
	}
	return asm
}

// musicInsert writes the include lines (player false) or the player code at
// the caret of the shown file.
func (s *state) musicInsert(player bool) { s.musicInsertParts(!player, player) }

// musicInsertParts writes the include lines, the player code or both (in one
// undo step) at the caret.
func (s *state) musicInsertParts(include, player bool) {
	m := &s.mus
	s.musicLoad(false)
	if len(m.tunes) == 0 || m.tunes[m.sel].info == nil {
		m.note = s.tr.T("music_none_to_use")
		return
	}
	if s.cur == nil || s.cur.doc.Path == "" || s.ws.Project == nil {
		m.note = s.tr.T("music_no_doc")
		return
	}
	d, ok := s.musicDialect()
	if !ok {
		m.note = s.tr.T("music_no_dialect")
		return
	}
	t := m.tunes[m.sel]
	rel := music.RelPath(s.relPath(s.cur), t.m.File)
	if !music.SafeRel(rel) {
		m.note = s.tr.T("music_bad_name")
		return
	}
	var text string
	if include {
		text = t.info.Include(d, rel)
	}
	if player {
		text += t.info.Player(d, music.PlayerOptions{})
	}
	if eol := s.doc.Buf.EOL().String(); eol == "CRLF" {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	s.ed.InsertText(text)
	s.focus = true
	switch {
	case include && player:
		m.note = s.tr.TF("music_inserted_both", map[string]any{"Dialect": string(d), "File": t.m.File})
	case player:
		m.note = s.tr.TF("music_inserted_player", map[string]any{"Dialect": string(d)})
	default:
		m.note = s.tr.TF("music_inserted_include", map[string]any{"Dialect": string(d)})
	}
}

// ---- relocation ----

func (s *state) musicReloc() {
	m := &s.mus
	s.musicLoad(false)
	if len(m.tunes) == 0 || m.tunes[m.sel].info == nil {
		m.note = s.tr.T("music_none_to_use")
		return
	}
	if m.job != nil {
		m.note = s.tr.T("music_busy")
		return
	}
	t := m.tunes[m.sel]
	exe, err := music.Sidreloc(s.userSettings())
	if err != nil {
		m.note = s.tr.T("music_reloc_not_set")
		s.notify(notice{kind: toastError, key: "reloc", text: m.note,
			acts: []toastAct{{label: s.tr.T("toast_open_tools"), act: func() { s.openTools("sidreloc") }, primary: true}}})
		return
	}
	if !t.hasFree {
		m.note = s.tr.T("music_reloc_no_free")
		return
	}
	p := s.ws.Project
	in, err := p.Resolve(t.m.File)
	if err != nil {
		m.note = s.tr.TF("music_add_failed", map[string]any{"Err": s.osErrText(err)})
		return
	}
	page := t.free
	dir, base := filepath.Split(t.m.File)
	rel := dir + music.RelocName(base, page)
	out, err := p.Resolve(rel)
	if err != nil {
		m.note = s.tr.TF("music_add_failed", map[string]any{"Err": s.osErrText(err)})
		return
	}
	job := s.newMusicJob("reloc", t.m.Name)
	m.job = job
	m.note = s.tr.TF("music_reloc_running", map[string]any{"Addr": fmt.Sprintf("%02X00", page)})
	wake, old := s.wake, t.m.File
	go func() {
		defer func() {
			if r := recover(); r != nil {
				job.done <- musicResult{err: fmt.Errorf("%v", r)}
			}
			wake()
		}()
		res, err := music.Relocate(job.ctx, exe, in, out, page)
		r := musicResult{err: err, old: old, rel: rel}
		if res != nil {
			r.out, r.output, r.info = res.Out, res.Output, res.Info
		}
		var rf *music.RelocFailed
		if errors.As(err, &rf) {
			r.output = rf.Output
		}
		job.done <- r
	}()
}

// ---- trackers ----

// musicTunePaths returns the absolute paths of the selected tune's song and
// tune files and its tracker.
func (s *state) musicSong() (t tuneRow, song, tune string, ok bool) {
	m := &s.mus
	s.musicLoad(false)
	if len(m.tunes) == 0 {
		m.note = s.tr.T("music_none_to_use")
		return
	}
	t = m.tunes[m.sel]
	if t.m.Song == "" || t.m.Tracker == "" {
		m.note = s.tr.T("music_no_song")
		return
	}
	var err error
	if song, err = s.ws.Project.Resolve(t.m.Song); err != nil {
		m.note = s.tr.TF("music_add_failed", map[string]any{"Err": s.osErrText(err)})
		return
	}
	if tune, err = s.ws.Project.Resolve(t.m.File); err != nil {
		m.note = s.tr.TF("music_add_failed", map[string]any{"Err": s.osErrText(err)})
		return
	}
	return t, song, tune, true
}

func trackerName(id string) string {
	if t, ok := music.TrackerByID(id); ok {
		return t.Name
	}
	return id
}

// musicTrackerProblem words why a program of a tracker cannot be started.
func (s *state) musicTrackerProblem(err error) string {
	var ns *music.NotSetError
	if errors.As(err, &ns) {
		args := map[string]any{"Name": trackerName(ns.Tracker), "ID": ns.Tracker}
		if ns.Program == "exporter" {
			return s.tr.TF("music_exporter_not_set", args)
		}
		return s.tr.TF("music_tracker_not_set", args)
	}
	if errors.Is(err, music.ErrNoExportArgs) {
		return s.tr.T("music_no_export_args")
	}
	return s.tr.TF("music_tracker_failed", map[string]any{"Err": s.osErrText(err)})
}

// offerTrackerTools shows the note of a tracker that is not set up as a toast
// with the actions Locate tracker (pick the program, save it and start the
// tracker) and Open Tools (the tracker's row of the Tools window).
func (s *state) offerTrackerTools(id string) {
	acts := []toastAct{{label: s.tr.T("toast_open_tools"), act: func() { s.openTools(id) }}}
	if tool, ok := extools.ByID(id); ok && s.cfg != nil {
		acts = append([]toastAct{{label: s.tr.T("music_act_locate_tracker"), primary: true, act: func() { s.musicLocateTracker(tool) }}}, acts...)
	} else {
		acts[0].primary = true
	}
	s.notify(notice{kind: toastError, key: "tracker", text: s.mus.note, acts: acts})
}

// trackerUnset says the tracker has no program that can be found. The answer
// comes from a check that runs off the UI thread (a file stat or a PATH
// search) at most once a second while the song line is drawn; until the first
// answer the tracker counts as set.
func (s *state) trackerUnset(id string) bool {
	m := &s.mus
	if m.trkID != id {
		m.trkID, m.trkUnset, m.trkAt, m.trkBusy = id, false, time.Time{}, false
	}
	if !m.trkBusy && time.Since(m.trkAt) > time.Second {
		m.trkBusy = true
		set := s.userSettings()
		s.bg(func() func() {
			_, err := music.ProgramFor(set, id, "program")
			return func() {
				m.trkBusy = false
				if m.trkID == id {
					m.trkUnset, m.trkAt = err != nil, time.Now()
				}
			}
		})
	}
	return m.trkUnset
}

// musicLocateTracker lets the user pick the tracker's program, saves it in
// the settings and starts the tracker with the selected song.
func (s *state) musicLocateTracker(tool extools.Tool) {
	s.xtInit()
	s.ask1(s.dlg.chooseFile, func(p string) {
		s.xtSetPathThen(tool, p, func(ok bool) {
			if ok {
				s.mus.trkAt = time.Time{}
				s.musicTracker()
			}
		})
	})
}

// musicTracker starts the tracker of the selected tune with its song.
func (s *state) musicTracker() {
	m := &s.mus
	t, song, tune, ok := s.musicSong()
	if !ok {
		return
	}
	if m.sess != nil && m.sess.Running() {
		m.note = s.tr.TF("music_tracker_running", map[string]any{"Name": trackerName(m.sessID)})
		return
	}
	if m.trkStarting {
		return
	}
	// The program lookup (a file stat or a PATH search) runs off the UI
	// thread; the tracker starts when it answers.
	m.trkStarting = true
	set, id, file := s.userSettings(), t.m.Tracker, t.m.File
	s.bg(func() func() {
		exe, err := music.ProgramFor(set, id, "program")
		return func() {
			m.trkStarting = false
			if err != nil {
				m.note = s.musicTrackerProblem(err)
				s.offerTrackerTools(id)
				return
			}
			if m.sess != nil && m.sess.Running() {
				m.note = s.tr.TF("music_tracker_running", map[string]any{"Name": trackerName(m.sessID)})
				return
			}
			sess, err := music.Start(exe, song, tune)
			if err != nil {
				m.note = s.musicTrackerProblem(err)
				return
			}
			m.sess, m.sessTune, m.sessID = sess, file, id
			wake := s.wake
			go func() { <-sess.Done; wake() }()
			m.note = s.tr.TF("music_tracker_started", map[string]any{"Name": trackerName(id)})
		}
	})
}

// musicExport runs the exporter of the selected tune's tracker.
func (s *state) musicExport() {
	m := &s.mus
	t, song, tune, ok := s.musicSong()
	if !ok {
		return
	}
	if m.job != nil {
		m.note = s.tr.T("music_busy")
		return
	}
	set := s.userSettings()
	job := s.newMusicJob("export", t.m.Name)
	m.job = job
	m.note = s.tr.TF("music_exporting", map[string]any{"Name": trackerName(t.m.Tracker)})
	wake, id, rel := s.wake, t.m.Tracker, t.m.File
	go func() {
		defer func() {
			if r := recover(); r != nil {
				job.done <- musicResult{err: fmt.Errorf("%v", r)}
			}
			wake()
		}()
		// Export looks the exporter up itself, here and not on the UI thread.
		out, err := music.Export(job.ctx, set, id, song, tune)
		job.done <- musicResult{output: out, err: err, rel: rel}
	}()
}

// musicOnFocus is called when the window gets the focus: a tracker may have
// saved its song or exported the tune meanwhile.
func (s *state) musicOnFocus() {
	m := &s.mus
	if m.sess == nil {
		return
	}
	tune := ""
	if p := s.ws.Project; p != nil {
		tune, _ = p.Resolve(m.sessTune)
	}
	if m.sess.TuneChanged(tune) {
		m.sess.Mark(tune)
		m.note = s.tr.T("music_tune_changed")
		s.reloadProject()
		s.startJob(jobBuild)
		return
	}
	if !m.sess.SongChanged() {
		return
	}
	m.sess.Mark(tune)
	m.note = s.tr.TF("music_song_saved", map[string]any{"Name": trackerName(m.sessID)})
	// Run the exporter by itself only in a folder the user trusts and when one
	// is set up; elsewhere the user presses E.
	if s.ws.Project == nil || s.trustedBy(s.ws.Project.Root) == "" {
		m.note = s.tr.T("music_song_saved_untrusted")
		return
	}
	// The exporter lookup (a stat or a PATH search) runs off the UI thread.
	set, id := s.userSettings(), m.sessID
	s.bg(func() func() {
		_, err := music.ProgramFor(set, id, "exporter")
		return func() {
			if err != nil {
				m.note = s.tr.T("music_song_saved_no_exporter")
				return
			}
			for i, t := range m.tunes {
				if t.m.File == m.sessTune {
					m.sel = i
				}
			}
			s.musicExport()
		}
	})
}

// musicFrame runs once a frame, even while the panel is hidden: it takes in a
// finished job and the end of a tracker.
func (s *state) musicFrame() {
	m := &s.mus
	if m.sess != nil && !m.sess.Running() {
		// The tracker is gone: a last look at its files.
		s.musicOnFocus()
		m.sess = nil
	}
	if j := m.job; j != nil && j.proj != s.ws.Project {
		j.cancel() // the project closed or changed: its program has no use
	}
	if m.job != nil {
		select {
		case r := <-m.job.done:
			job := m.job
			m.job = nil
			s.musicJobDone(job, r)
		default:
		}
	}
	s.sfxFrame()
}

// newMusicJob makes the job of a program that runs in the background; it can
// be cancelled and belongs to the open project.
func (s *state) newMusicJob(kind, name string) *musicJob {
	ctx, cancel := context.WithCancel(context.Background())
	return &musicJob{kind: kind, name: name, done: make(chan musicResult, 1), start: time.Now(), proj: s.ws.Project, ctx: ctx, cancel: cancel}
}

// musicCancel stops the program of the running job; the end shows through
// musicFrame as for any other end.
func (s *state) musicCancel() {
	if j := s.mus.job; j != nil {
		j.cancel()
		s.mus.note = s.tr.TF("music_job_cancelling", map[string]any{"Name": j.name})
	}
}

func (s *state) musicJobDone(job *musicJob, r musicResult) {
	m := &s.mus
	if job.cancel != nil {
		job.cancel() // frees the context; the program has ended
	}
	if job.proj != s.ws.Project {
		// The project changed while the program ran: its result belongs to
		// the other project, so nothing here is edited, reloaded or built.
		m.note = s.tr.TF("music_job_other_project", map[string]any{"Name": job.name})
		return
	}
	if errors.Is(r.err, context.Canceled) {
		m.note = s.tr.TF("music_job_cancelled", map[string]any{"Name": job.name})
		return
	}
	detail := ""
	if r.output != "" {
		detail = " " + outputLine(r.output)
	}
	switch job.kind {
	case "reloc":
		if r.err != nil {
			var rf *music.RelocFailed
			if errors.As(r.err, &rf) {
				m.note = s.tr.TF("music_reloc_failed", map[string]any{"Err": s.relocReason(rf) + detail})
			} else {
				m.note = s.tr.TF("music_reloc_failed", map[string]any{"Err": s.osErrText(r.err)})
			}
			return
		}
		m.note = s.tr.TF("music_reloc_done", map[string]any{"Addr": fmt.Sprintf("%04X", r.info.Load), "File": r.rel})
		old, rel := r.old, r.rel
		s.showModal(s.tr.T("music_reloc_title"), s.tr.TF("music_reloc_ask", map[string]any{"File": rel, "Addr": fmt.Sprintf("%04X", r.info.Load)}),
			modalBtn{label: s.tr.T("music_reloc_use"), act: func() {
				if msg := s.tomlEditBlocked(); msg != "" {
					s.mus.note = msg
					return
				}
				if err := project.SetMusicFile(s.ws.Project.Root, old, rel); err != nil {
					s.mus.note = s.tr.TF("music_add_failed", map[string]any{"Err": s.osErrText(err)})
					return
				}
				s.tomlEdited()
				s.reloadProject()
			}, def: true},
			modalBtn{label: s.tr.T("music_reloc_keep"), cancel: true})
	case "export":
		if r.err != nil {
			var ee *music.ExportError
			reason := s.osErrText(r.err)
			var ns *music.NotSetError
			if errors.As(r.err, &ns) {
				m.note = s.musicTrackerProblem(r.err)
				return
			}
			if errors.As(r.err, &ee) {
				reason = s.exportReason(ee) + detail
			} else if errors.Is(r.err, music.ErrNoExportArgs) {
				reason = s.tr.T("music_no_export_args")
			}
			m.note = s.tr.TF("music_export_failed", map[string]any{"Err": reason})
			return
		}
		m.note = s.tr.TF("music_exported", map[string]any{"File": r.rel})
		if t := m.sess; t != nil {
			if p := s.ws.Project; p != nil {
				abs, _ := p.Resolve(r.rel)
				t.Mark(abs)
			}
		}
		s.reloadProject()
		s.startJob(jobBuild)
	}
}

// musicRunReason words the cause of a program that could not run or was
// stopped.
func (s *state) musicRunReason(err error) string {
	switch {
	case errors.Is(err, toolchain.ErrTimeout):
		return s.tr.T("music_err_timeout")
	case errors.Is(err, context.Canceled):
		return s.tr.T("music_err_cancelled")
	}
	return s.osErrText(err)
}

// relocReason is the reason a relocation failed, in the UI's language.
func (s *state) relocReason(rf *music.RelocFailed) string {
	switch rf.Kind {
	case music.RelocBadPage:
		return s.tr.TF("music_reloc_err_page", map[string]any{"Page": fmt.Sprintf("%02X", rf.Page)})
	case music.RelocExists:
		return s.tr.TF("music_reloc_err_exists", map[string]any{"File": rf.File})
	case music.RelocRun:
		return s.musicRunReason(rf.Err)
	case music.RelocExit:
		return s.relocExitReason(rf.Code)
	case music.RelocWrongPage:
		return s.tr.TF("music_reloc_err_wrongpage", map[string]any{"Load": fmt.Sprintf("%04X", rf.Load), "Page": fmt.Sprintf("%02X", rf.Page)})
	}
	return s.tr.T("music_reloc_err_result")
}

// relocExitReason words an exit status of sidreloc (1 to 13 are failures; the
// bits 32 and 64 are warnings that can come with them).
func (s *state) relocExitReason(code int) string {
	if code < 0 {
		return s.tr.TF("music_reloc_exit_other", map[string]any{"Code": code})
	}
	switch code &^ 96 {
	case 1:
		return s.tr.T("music_reloc_exit_1")
	case 2:
		return s.tr.T("music_reloc_exit_2")
	case 3:
		return s.tr.T("music_reloc_exit_3")
	case 4:
		return s.tr.T("music_reloc_exit_4")
	case 5:
		return s.tr.T("music_reloc_exit_5")
	case 6:
		return s.tr.T("music_reloc_exit_6")
	case 7:
		return s.tr.T("music_reloc_exit_7")
	case 8:
		return s.tr.T("music_reloc_exit_8")
	case 9:
		return s.tr.T("music_reloc_exit_9")
	case 10:
		return s.tr.T("music_reloc_exit_10")
	case 11:
		return s.tr.T("music_reloc_exit_11")
	case 12:
		return s.tr.T("music_reloc_exit_12")
	case 13:
		return s.tr.T("music_reloc_exit_13")
	}
	return s.tr.TF("music_reloc_exit_other", map[string]any{"Code": code})
}

// exportReason is the reason an export failed, in the UI's language.
func (s *state) exportReason(ee *music.ExportError) string {
	switch ee.Kind {
	case music.ExportNoSong:
		return s.tr.T("music_export_err_nosong")
	case music.ExportRun:
		return s.musicRunReason(ee.Err)
	case music.ExportFailed:
		return s.tr.T("music_export_err_failed")
	case music.ExportNoFile:
		return s.tr.T("music_export_err_nofile")
	}
	return s.tr.T("music_export_err_result")
}

func outputLine(t string) string {
	if i := strings.IndexAny(t, "\r\n"); i >= 0 {
		t = t[:i]
	}
	if len(t) > 120 {
		t = t[:120]
	}
	return t
}

// ---- drawing ----

func (m *musicUI) measure(gtx layout.Context, th *material.Theme) {
	if m.cw != 0 && m.metric == gtx.Metric {
		return
	}
	m.metric = gtx.Metric
	m.rowH = gtx.Dp(18)
	lb := material.Label(th, unit.Sp(12), "MMMMMMMMMM")
	lb.Font = view.MonoFont
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	rec := op.Record(gtx.Ops)
	d := lb.Layout(g)
	rec.Stop()
	m.cw = max(d.Size.X/10, 1)
}

func (m *musicUI) text(gtx layout.Context, th *material.Theme, x, y, w int, txt string, c color.NRGBA) {
	if w <= 0 || txt == "" {
		return
	}
	lb := material.Label(th, unit.Sp(12), txt)
	lb.Color, lb.MaxLines = c, 1
	lb.Font = view.MonoFont
	g := gtx
	g.Constraints = layout.Exact(image.Pt(w, m.rowH))
	defer op.Affine(f32.AffineId().Offset(f32.Pt(float32(x), float32(y)))).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: image.Pt(w, m.rowH)}.Push(gtx.Ops).Pop()
	lb.Layout(g)
}

func (m *musicUI) box(gtx layout.Context, r image.Rectangle, c color.NRGBA) {
	if !r.Empty() {
		paint.FillShape(gtx.Ops, c, clip.Rect(r).Op())
	}
}

// semRect describes the area r to a screen reader.
func (m *musicUI) semRect(gtx layout.Context, r image.Rectangle, d sem) {
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	d.add(gtx.Ops)
}

// musicTabBtn draws a tab of the header like the result tabs: a Selection fill
// with its text colour for the open one, a hover tint for the others, in the
// UI font, and returns its right edge.
func (s *state) musicTabBtn(gtx layout.Context, x, y int, label string, on bool, act func()) int {
	m := &s.mus
	pad := gtx.Dp(10)
	w := s.textW(gtx, label, dockChromeSp) + 2*pad
	r := image.Rect(x, y, x+w, y+m.rowH)
	t := tok()
	fg := t.TextSecondary
	switch {
	case on:
		kit.FillRRect(gtx.Ops, r, gtx.Dp(theme.RadiusButton-2), t.Selection)
		fg = t.OnSelection(t.Text)
	case m.hoverAt(r, image.Point{}):
		kit.FillRRect(gtx.Ops, r, gtx.Dp(theme.RadiusButton-2), t.Hover)
		fg = t.Text
	}
	s.drawText(gtx, image.Pt(x+pad, y+s.vcenter(gtx, dockChromeSp, m.rowH)), label, dockChromeSp, fg, w-pad)
	m.semRect(gtx, r, sem{role: roleTab, label: label, selected: on})
	m.zones = append(m.zones, zone{r: r, act: act})
	return x + w + gtx.Dp(2)
}

// musicButton is a plain button in the header row; it returns the x after it.
func (s *state) musicButton(gtx layout.Context, x, y int, label string, act func()) int {
	m := &s.mus
	pad := gtx.Dp(10)
	w := s.textW(gtx, label, dockChromeSp) + 2*pad
	r := image.Rect(x, y, x+w, y+m.rowH)
	t := tok()
	fg := t.Text
	if m.hoverAt(r, image.Point{}) {
		kit.FillRRect(gtx.Ops, r, gtx.Dp(theme.RadiusButton-2), t.Hover)
	}
	s.drawText(gtx, image.Pt(x+pad, y+s.vcenter(gtx, dockChromeSp, m.rowH)), label, dockChromeSp, fg, w-pad)
	m.semRect(gtx, r, sem{role: roleButton, label: label})
	m.zones = append(m.zones, zone{r: r, act: act})
	return x + w + gtx.Dp(2)
}

// musicHeight is the height of the panel.
func (m *musicUI) height() int { return m.rowH * (musicRows + 3) }

func (s *state) layoutMusic(gtx layout.Context) layout.Dimensions {
	m := &s.mus
	m.measure(gtx, s.th)
	s.musicEvents(gtx)
	m.zones = m.zones[:0]
	W := gtx.Constraints.Max.X
	size := image.Pt(W, m.height())
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	m.box(gtx, image.Rectangle{Max: size}, tok().Base)
	panelSem(s.tr.T("a11y_panel_music"), s.tr.T("a11y_panel")).add(gtx.Ops)
	event.Op(gtx.Ops, &m.tag)

	rh, pad := m.rowH, gtx.Dp(8)
	m.box(gtx, image.Rect(0, 0, W, rh+gtx.Dp(2)), tok().Chrome)
	x := pad
	x = s.musicTabBtn(gtx, x, 1, s.tr.T("music_tab_tunes"), m.tab == musicTabTunes, func() { s.musicTab(musicTabTunes) })
	x = s.musicTabBtn(gtx, x, 1, s.tr.T("music_tab_sfx"), m.tab == musicTabSFX, func() { s.musicTab(musicTabSFX) })
	if m.job != nil {
		x = s.musicButton(gtx, x+m.cw, 1, s.tr.T("btn_cancel"), s.musicCancel)
		m.text(gtx, s.th, x+m.cw, 1, W-x-pad, s.tr.T("music_working"), tok().Accent)
	}

	body := image.Rect(0, rh+gtx.Dp(4), W, size.Y-rh-gtx.Dp(2))
	func() {
		defer clip.Rect(body).Push(gtx.Ops).Pop()
		defer op.Offset(body.Min).Push(gtx.Ops).Pop()
		switch m.tab {
		case musicTabSFX:
			s.layoutSFX(gtx, image.Rectangle{Max: body.Size()}, body.Min)
		default:
			s.layoutTunes(gtx, image.Rectangle{Max: body.Size()}, body.Min)
		}
	}()

	// The bottom row: the prompt, else the last message, else the keys.
	py := size.Y - rh - 1
	m.box(gtx, image.Rect(0, py-1, W, size.Y), tok().Chrome)
	if m.prompt.active {
		s.musicPrompt(gtx, py, W)
	} else {
		hint := s.tr.T("music_hint_tunes")
		if m.tab == musicTabSFX {
			hint = s.tr.T("music_hint_sfx")
			if utf8.RuneCountInString(hint)*gtx.Sp(12)*6/10 > W-2*pad {
				// The keys that are only here (N, D, X, [ ]) stay visible.
				hint = s.tr.T("music_hint_sfx_short")
			}
		} else if utf8.RuneCountInString(hint)*gtx.Sp(12)*6/10 > W-2*pad {
			// The buttons above show the same keys: a cut row adds nothing.
			hint = ""
		}
		msg, c := hint, tok().TextSecondary
		if m.note != "" {
			msg, c = m.note, tok().Text
		}
		m.text(gtx, s.th, pad, py, W-2*pad, msg, c)
	}
	if gtx.Focused(&m.tag) {
		// The ring shows that the keys go to this panel.
		t, c := gtx.Dp(1), tok().Accent
		m.box(gtx, image.Rect(0, 0, W, t), c)
		m.box(gtx, image.Rect(0, size.Y-t, W, size.Y), c)
		m.box(gtx, image.Rect(0, 0, t, size.Y), c)
		m.box(gtx, image.Rect(W-t, 0, W, size.Y), c)
	}
	return layout.Dimensions{Size: size}
}

func (s *state) musicTab(tab int) {
	m := &s.mus
	m.tab, m.note = tab, ""
	if tab == musicTabSFX {
		s.sfxOpen()
	}
}

func (s *state) musicPrompt(gtx layout.Context, y, width int) {
	m := &s.mus
	p := &m.prompt
	for {
		ev, ok := p.ed.Update(gtx)
		if !ok {
			break
		}
		if se, ok := ev.(widget.SubmitEvent); ok {
			p.active = false
			if p.commit != nil {
				p.commit(se.Text)
			}
			m.focusReq = true
		}
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &p.ed, Name: key.NameEscape})
		if !ok {
			break
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			p.active = false
			m.focusReq = true
		}
	}
	if !p.active {
		return
	}
	if p.focus {
		p.focus = false
		gtx.Execute(key.FocusCmd{Tag: &p.ed})
	}
	lw := (len([]rune(p.label)) + 1) * m.cw
	m.text(gtx, s.th, gtx.Dp(8), y, lw, p.label, tok().Accent)
	defer op.Offset(image.Pt(gtx.Dp(8)+lw, y)).Push(gtx.Ops).Pop()
	ed := material.Editor(s.th, &p.ed, "")
	ed.TextSize = 12
	ed.Font = view.MonoFont
	ed.Color = tok().Text
	kit.LineEditor(gtx, s.th, ed, image.Rect(0, 0, max(width-lw-gtx.Dp(16), 10), m.rowH), 0)
}

// layoutTunes draws the tunes tab in r (the origin is at org in the panel).
func (s *state) layoutTunes(gtx layout.Context, r image.Rectangle, org image.Point) {
	m := &s.mus
	s.musicLoad(false)
	rh, pad := m.rowH, gtx.Dp(8)
	W := r.Dx()
	row := func(i int) int { return i * rh }
	acts := s.musicActs(gtx)
	actRows := musicActRows(acts, W, pad)
	y := 0
	if len(m.tunes) == 0 {
		msg := s.tr.T("music_none")
		if s.ws.Project == nil || s.ws.Implicit {
			msg = s.tr.T("music_no_project")
		}
		m.text(gtx, s.th, pad, row(y), W-2*pad, msg, tok().TextSecondary)
		y += 2
	}
	// The tunes, a window of four rows around the selection.
	const listRows = 4
	top := min(max(m.sel-listRows+1, 0), max(len(m.tunes)-listRows, 0))
	for i := top; i < len(m.tunes) && i < top+listRows; i++ {
		t := m.tunes[i]
		ry := row(y)
		rr := image.Rect(0, ry, W, ry+rh)
		c := tok().Text
		if i == m.sel {
			m.box(gtx, rr, tok().Selection)
		}
		onSel := func(c color.NRGBA) color.NRGBA {
			if i == m.sel {
				return tok().OnSelection(c)
			}
			return c
		}
		var line string
		switch {
		case t.info == nil:
			line = s.tr.TF("music_row_bad", map[string]any{"Name": t.m.Name, "Err": s.musicErrShort(t.err)})
			c = onSel(tok().Error)
		case t.info.Play == 0:
			line = s.tr.TF("music_row_noplay", s.rowArgs(t))
		default:
			line = s.tr.TF("music_row", s.rowArgs(t))
		}
		if t.info != nil && len(t.conflicts) > 0 {
			c = onSel(tok().Error)
		}
		m.text(gtx, s.th, pad, ry, W-2*pad, line, c)
		m.semRect(gtx, rr, sem{role: roleButton, label: line, selected: i == m.sel})
		idx := i
		m.zones = append(m.zones, zone{r: rr.Add(org), act: func() { m.sel = idx }})
		y++
	}
	y = max(y, 1+min(len(m.tunes), listRows))
	// What is known about the selected tune.
	if m.sel < len(m.tunes) && m.tunes[m.sel].info != nil {
		t := m.tunes[m.sel]
		in := t.info
		type infoLine struct {
			text string
			c    color.NRGBA
			act  func() // a click on the row
		}
		lines := []infoLine{}
		add := func(c color.NRGBA, txt string) { lines = append(lines, infoLine{text: txt, c: c}) }
		add(tok().TextSecondary, s.tr.TF("music_info", map[string]any{"Title": in.Title, "Author": in.Author, "Released": in.Released}))
		add(tok().TextSecondary, s.tr.TF("music_info2", map[string]any{"Pages": in.Pages(), "Songs": in.Songs, "Chips": len(in.SIDs), "Format": in.Format, "Size": in.Size}))
		if in.CIA {
			add(tok().Error, s.tr.T("music_cia"))
		}
		for _, id := range t.under {
			add(tok().Error, s.tr.TF("memmap_under", map[string]any{"ROM": s.romName(id)}))
		}
		for _, c := range t.conflicts {
			args := map[string]any{"With": c.With, "Start": fmt.Sprintf("%04X", c.Start), "End": fmt.Sprintf("%04X", c.End-1)}
			if c.Reserved {
				args["With"] = s.regionName(c.With)
				add(tok().Error, s.tr.TF("music_conflict_reserved", args))
			} else {
				add(tok().Error, s.tr.TF("music_conflict", args))
			}
		}
		switch {
		case len(t.conflicts) == 0 && len(t.under) == 0:
			add(tok().Accent, s.tr.T("music_ok"))
		case t.hasFree:
			add(tok().Accent, s.tr.TF("music_free", map[string]any{"Page": fmt.Sprintf("%02X", t.free)}))
		}
		if t.m.Song != "" {
			txt := s.tr.TF("music_song", map[string]any{"Song": t.m.Song, "Tracker": trackerName(t.m.Tracker)})
			unset := t.m.Tracker != "" && s.trackerUnset(t.m.Tracker)
			add(tok().TextSecondary, txt)
			if unset {
				if tool, ok := extools.ByID(t.m.Tracker); ok && s.cfg != nil {
					lines[len(lines)-1].act = func() { s.musicLocateTracker(tool) }
				} else {
					id := t.m.Tracker
					lines[len(lines)-1].act = func() { s.openTools(id) }
				}
			}
		}
		for _, w := range in.Warnings {
			add(tok().TextSecondary, w)
		}
		for _, l := range lines {
			if y >= musicRows-1-actRows {
				break
			}
			tw := W - 2*pad
			if l.act != nil {
				// The row's action is a button after the text.
				b := s.musicSpec(s.tr.T("music_act_locate_tracker"), icons.FolderOpen)
				tw = min(s.textW(gtx, l.text, dockChromeSp)+m.cw/2, W-2*pad-s.btnW(gtx, b)-m.cw)
				s.musicBtn(gtx, org, "locate", pad+tw+m.cw, row(y), b, s.tr.T("music_tip_locate"), "", false, l.act)
			}
			s.musicLabel(gtx, pad, row(y), tw, l.text, l.c)
			y++
		}
	}
	// The SID chips VICE gets, above the actions.
	if txt, c := s.musicChipsRow(); txt != "" {
		s.musicLabel(gtx, pad, row(musicRows-1-actRows), W-2*pad, txt, c)
	}
	// The actions: buttons whose tooltips name the keys.
	x, ay := pad, row(musicRows-actRows)
	for _, a := range acts {
		if x+a.w > W-pad && x > pad {
			x, ay = pad, ay+rh
		}
		x = s.musicBtn(gtx, org, "act"+a.key, x, ay, a.b, a.tip, a.key, false, a.act)
	}
}

// musicAct is one action button of the Tunes tab: its look, its width, the
// tooltip text, the key it has and what it does.
type musicAct struct {
	b   btnSpec
	w   int
	tip string
	key string
	act func()
}

// musicActs lists the action buttons of the Tunes tab.
func (s *state) musicActs(gtx layout.Context) []musicAct {
	var out []musicAct
	for _, a := range []struct {
		label, tip, key string
		ic              icons.Icon
		act             func()
	}{
		{s.tr.T("music_act_add"), s.tr.T("music_tip_add"), "A", icons.Plus, s.musicAdd},
		{s.tr.T("music_act_include"), s.tr.T("music_tip_include"), "I", icons.ArrowDownToLine, func() { s.musicInsert(false) }},
		{s.tr.T("music_act_player"), s.tr.T("music_tip_player"), "P", icons.Play, func() { s.musicInsert(true) }},
		{s.tr.T("music_act_reloc"), s.tr.T("music_tip_reloc"), "R", icons.ArrowLeftRight, s.musicReloc},
		{s.tr.T("music_act_tracker"), s.tr.T("music_tip_tracker"), "T", icons.ExternalLink, s.musicTracker},
		{s.tr.T("music_act_export"), s.tr.T("music_tip_export"), "E", icons.Upload, s.musicExport},
		{s.tr.T("music_act_chips"), s.tr.T("music_tip_chips"), "V", icons.Cpu, s.musicSIDChips},
	} {
		b := s.musicSpec(a.label, a.ic)
		out = append(out, musicAct{b: b, w: s.btnW(gtx, b) + s.mus.cw/2, tip: a.tip, key: a.key, act: a.act})
	}
	return out
}

// musicActRows is how many rows the action buttons take in a panel W wide.
func musicActRows(acts []musicAct, W, pad int) int {
	rows, x := 1, pad
	for _, a := range acts {
		if x+a.w > W-pad && x > pad {
			rows, x = rows+1, pad
		}
		x += a.w
	}
	return rows
}

func (s *state) rowArgs(t tuneRow) map[string]any {
	return map[string]any{
		"Name": t.m.Name, "Start": fmt.Sprintf("%04X", t.info.Load), "End": fmt.Sprintf("%04X", t.info.End-1),
		"Init": fmt.Sprintf("%04X", t.info.Init), "Play": fmt.Sprintf("%04X", t.info.Play),
	}
}

func (s *state) musicErrShort(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, os.ErrNotExist):
		return s.tr.T("music_err_missing")
	case errors.Is(err, music.ErrBASIC), errors.Is(err, music.ErrMUS), errors.Is(err, music.ErrNotSID), errors.Is(err, music.ErrTooBig):
		return s.musicErr(err)
	}
	return s.osErrText(err)
}

// ---- input ----

var musicKeys = []string{"A", "I", "P", "R", "T", "E", "V", "N", "D", "X", "S", "G", "[", "]", "-", "+", "="}

func (s *state) musicEvents(gtx layout.Context) {
	m := &s.mus
	if m.focusReq && !m.prompt.active {
		m.focusReq = false
		gtx.Execute(key.FocusCmd{Tag: &m.tag})
	}
	filters := []event.Filter{
		key.FocusFilter{Target: &m.tag},
		pointer.Filter{Target: &m.tag, Kinds: pointer.Press | pointer.Move | pointer.Enter | pointer.Leave, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}},
	}
	for _, n := range []key.Name{key.NameEscape, key.NameUpArrow, key.NameDownArrow, key.NameLeftArrow, key.NameRightArrow,
		key.NameReturn, key.NameSpace, key.NameTab, key.NameDeleteForward, key.NameHome, key.NameEnd} {
		filters = append(filters, key.Filter{Focus: &m.tag, Name: n, Optional: key.ModShift | key.ModCtrl})
	}
	filters = append(filters, key.Filter{Focus: &m.tag, Name: "Z", Required: key.ModShortcut, Optional: key.ModShift})
	for _, n := range musicKeys {
		filters = append(filters, key.Filter{Focus: &m.tag, Name: key.Name(n), Optional: key.ModShift})
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		switch ev := ev.(type) {
		case pointer.Event:
			pos := ev.Position.Round()
			switch ev.Kind {
			case pointer.Move, pointer.Enter:
				// Redraw only when the zone under the pointer changes.
				before, was := m.zoneAt(m.mouse), m.mouseIn
				m.mouse, m.mouseIn = pos, true
				if !was || m.zoneAt(pos) != before {
					gtx.Execute(op.InvalidateCmd{})
				}
				continue
			case pointer.Leave:
				m.mouseIn = false
				gtx.Execute(op.InvalidateCmd{})
				continue
			}
			if ev.Kind != pointer.Press || ev.Buttons != pointer.ButtonPrimary {
				continue
			}
			gtx.Execute(key.FocusCmd{Tag: &m.tag})
			for i := len(m.zones) - 1; i >= 0; i-- {
				if pos.In(m.zones[i].r) {
					m.zones[i].act()
					break
				}
			}
		case key.Event:
			if ev.State != key.Press {
				continue
			}
			if ev.Name == key.NameEscape {
				if m.job != nil {
					s.musicCancel() // the first Escape stops the program
					continue
				}
				s.closeMusic()
				return
			}
			if ev.Name == key.NameTab {
				s.musicTab(1 - m.tab)
				continue
			}
			if m.tab == musicTabSFX {
				s.sfxKey(ev)
			} else {
				s.tunesKey(ev)
			}
		}
	}
}

func (s *state) tunesKey(ev key.Event) {
	m := &s.mus
	switch ev.Name {
	case key.NameUpArrow:
		m.sel = max(m.sel-1, 0)
	case key.NameDownArrow:
		m.sel = min(m.sel+1, max(len(m.tunes)-1, 0))
	case "A":
		s.musicAdd()
	case "I":
		s.musicInsert(false)
	case "P":
		s.musicInsert(true)
	case "R":
		s.musicReloc()
	case "T":
		s.musicTracker()
	case "E":
		s.musicExport()
	case "V":
		s.musicSIDChips()
	}
}
