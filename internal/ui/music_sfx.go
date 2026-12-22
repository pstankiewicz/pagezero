package ui

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"pagezero/internal/audio"
	"pagezero/internal/fsutil"
	"pagezero/internal/ide"
	"pagezero/internal/project"
	"pagezero/internal/sfx"
	"pagezero/internal/ui/icons"
)

// The sound effects editor, a tab of the Music panel. The effects are in a
// text file of the project (music/effects.sfx, see package sfx); the editor
// changes one parameter at a time with the keys and shows the frames the
// player will write. Space plays the effect through the SID engine and the
// audio output, which is opened for that and closed when the effect ends.

// sfxFileRel is the effects file of a project.
const sfxFileRel = "music/effects.sfx"

type sfxUI struct {
	loaded bool
	bank   *sfx.Bank
	sel    int // effect
	row    int // parameter row
	top    int
	dirty  bool
	// saved is the bank as text at the save point (load or last save), so
	// Undo back to it leaves the bank clean.
	saved string
	// frames is Render of the selected effect, made again after a change.
	frames []sfx.Frame
	target sfx.Target
	play   *sfx.Audition
	rows   []sfxRow
	// undo and redo hold the bank as text (what Save would write) with the
	// selected effect, from before each change.
	undo, redo []sfxSnap
	// noFile is set when the project has no folder to keep the file in.
	problem string
	// bad is set when the file exists but was not read as a bank (a syntax
	// error, too big, unreadable): the bank shown is the default one, and a
	// save replaces the file only after the user said so (replaceOK).
	bad, replaceOK bool
	// writing is set while the bank writes its own file (the write guard must
	// not take the bank for another writer).
	writing bool
	// asking is set while a save question of this bank is on the screen.
	asking bool
	// fg is what the bank knows of its file on disk, for the save questions
	// and the outside-change check shared with the graphics and hex tabs.
	fg binFile
}

// sfxSnap is the bank at one moment.
type sfxSnap struct {
	text string
	sel  int
}

const sfxUndoMax = 200

func (s *state) sfxSnapshot() sfxSnap {
	f := &s.mus.sfx
	return sfxSnap{text: sfx.Format(f.bank), sel: f.sel}
}

// sfxTrack runs a change of the bank and, when it changed it, makes the
// state before it an undo step.
func (s *state) sfxTrack(change func()) {
	f := &s.mus.sfx
	if f.bank == nil {
		change()
		return
	}
	before := s.sfxSnapshot()
	change()
	if sfx.Format(f.bank) == before.text {
		return
	}
	f.undo = append(f.undo, before)
	if len(f.undo) > sfxUndoMax {
		f.undo = f.undo[len(f.undo)-sfxUndoMax:]
	}
	f.redo = nil
}

// sfxUndo steps back (redo false) or forward through the changes.
func (s *state) sfxUndo(redo bool) {
	f := &s.mus.sfx
	from, to := &f.undo, &f.redo
	if redo {
		from, to = to, from
	}
	if f.bank == nil || len(*from) == 0 {
		return
	}
	sn := (*from)[len(*from)-1]
	bank, err := sfx.Parse([]byte(sn.text))
	if err != nil || len(bank.Effects) == 0 {
		return
	}
	*from = (*from)[:len(*from)-1]
	*to = append(*to, s.sfxSnapshot())
	s.sfxStopAudition()
	f.bank = bank
	f.dirty = sfx.Format(bank) != f.saved
	s.sfxSelect(sn.sel)
	f.row = min(f.row, max(len(s.sfxBuildRows())-1, 0))
}

// sfxRow is a parameter of the selected effect.
type sfxRow struct {
	label string
	value string
	// step changes the value by d (+1, -1, or 10 times that with Shift); nil
	// for a row that only acts.
	step func(d int)
	// act is Enter on the row.
	act func()
	// del is Delete on the row.
	del func()
}

func (s *state) sfxPath() (string, bool) {
	p := s.ws.Project
	if p == nil || s.ws.Implicit {
		return "", false
	}
	abs, err := p.Resolve(sfxFileRel)
	return abs, err == nil
}

// sfxOpen reads the project's effects file once per opening of the panel.
func (s *state) sfxOpen() {
	f := &s.mus.sfx
	if f.loaded {
		return
	}
	f.loaded = true
	f.target = sfx.TargetACME
	f.bank = &sfx.Bank{Effects: []sfx.Effect{sfx.New("effect1")}}
	f.problem = ""
	f.bad, f.replaceOK = false, false
	if path, ok := s.sfxPath(); ok {
		b, err := readLimited(path, sfx.MaxFileSize)
		switch {
		case err == nil:
			bank, perr := sfx.Parse(b)
			var pe *sfx.ParseError
			switch {
			case errors.As(perr, &pe):
				f.problem = s.sfxProblemText(pe.Problems[0])
				f.bad = true
			case perr != nil:
				f.bad = true
			case len(bank.Effects) > 0:
				f.bank = bank
			}
		case !errors.Is(err, os.ErrNotExist):
			f.bad = true // there is a file; it could not be read
		}
		f.fg.track(path)
	} else {
		f.problem = s.tr.T("sfx_no_project")
	}
	f.sel, f.row, f.dirty = 0, 0, false
	f.saved = sfx.Format(f.bank)
	s.sfxRender()
}

func readLimited(path string, max int) ([]byte, error) {
	b, err := fsutil.ReadCapped(path, int64(max))
	if errors.Is(err, fsutil.ErrTooBig) {
		return nil, fsutil.ErrTooBig
	}
	return b, err
}

// sfxProblemText words a problem of an effects file.
func (s *state) sfxProblemText(p sfx.Problem) string {
	args := map[string]any{"Value": p.Arg, "Where": strings.TrimPrefix(p.Effect+"."+p.Field, ".")}
	var msg string
	switch p.Key {
	case "sfx_err_big":
		msg = s.tr.TF("sfx_err_big", args)
	case "sfx_err_syntax":
		msg = s.tr.TF("sfx_err_syntax", args)
	case "sfx_err_unknown_key":
		msg = s.tr.TF("sfx_err_unknown_key", args)
	case "sfx_err_format":
		msg = s.tr.TF("sfx_err_format", args)
	case "sfx_err_many":
		msg = s.tr.TF("sfx_err_many", args)
	case "sfx_err_dup":
		msg = s.tr.TF("sfx_err_dup", args)
	case "sfx_err_name":
		msg = s.tr.TF("sfx_err_name", args)
	case "sfx_err_wave":
		msg = s.tr.TF("sfx_err_wave", args)
	case "sfx_err_range":
		msg = s.tr.TF("sfx_err_range", args)
	default:
		msg = p.Message
	}
	return s.tr.TF("sfx_file_problem", map[string]any{"File": sfxFileRel, "Problem": msg})
}

func (s *state) sfxCur() *sfx.Effect {
	f := &s.mus.sfx
	if f.bank == nil || f.sel < 0 || f.sel >= len(f.bank.Effects) {
		return nil
	}
	return &f.bank.Effects[f.sel]
}

func (s *state) sfxClock() int {
	if s.userSettings().Emulator.NTSC() {
		return sfx.ClockNTSC
	}
	return sfx.ClockPAL
}

// sfxRender computes the frames of the selected effect.
func (s *state) sfxRender() {
	f := &s.mus.sfx
	if e := s.sfxCur(); e != nil {
		f.frames = sfx.Render(*e, s.sfxClock())
	}
}

// sfxChanged is called after every edit.
func (s *state) sfxChanged() {
	f := &s.mus.sfx
	if e := s.sfxCur(); e != nil {
		e.Clamp()
	}
	f.dirty = true
	s.sfxRender()
}

func clampTo(v *int, d, lo, hi int) { *v = min(max(*v+d, lo), hi) }

var wavePresets = []byte{
	sfx.Tri, sfx.Saw, sfx.Pulse, sfx.Noise, sfx.Tri | sfx.Saw, sfx.Tri | sfx.Pulse,
	sfx.Saw | sfx.Pulse, sfx.Tri | sfx.Saw | sfx.Pulse, sfx.Tri | sfx.Ring, sfx.Tri | sfx.Sync,
	sfx.Saw | sfx.Sync, sfx.Pulse | sfx.Sync,
}

func cycleWave(bits byte, d int) byte {
	i := 0
	for n, w := range wavePresets {
		if w == bits {
			i = n
		}
	}
	d = d % len(wavePresets)
	return wavePresets[(i+d+len(wavePresets))%len(wavePresets)]
}

var filterModes = []int{sfx.LP, sfx.BP, sfx.HP, sfx.LP | sfx.BP, sfx.BP | sfx.HP, sfx.LP | sfx.HP}

// sfxBuildRows lists the parameters of the selected effect.
func (s *state) sfxBuildRows() []sfxRow {
	e := s.sfxCur()
	if e == nil {
		return nil
	}
	var rows []sfxRow
	num := func(label string, v *int, lo, hi, scale int) {
		rows = append(rows, sfxRow{label: label, value: fmt.Sprint(*v), step: func(d int) { clampTo(v, d*scale, lo, hi); s.sfxChanged() }})
	}
	rows = append(rows, sfxRow{label: s.tr.T("sfx_f_name"), value: e.Name, act: s.sfxRename})
	num(s.tr.T("sfx_f_voice"), &e.Voice, 1, 3, 1)
	rows = append(rows, sfxRow{label: s.tr.T("sfx_f_note"), value: fmt.Sprintf("%s (%d)", sfx.NoteName(e.Note), e.Note),
		step: func(d int) { clampTo(&e.Note, d, 0, sfx.MaxNote); s.sfxChanged() }})
	num(s.tr.T("sfx_f_length"), &e.Length, 1, sfx.MaxFrames, 1)
	num(s.tr.T("sfx_f_gate"), &e.Gate, 1, e.Length, 1)
	for i := range e.Wave {
		i := i
		w := e.Wave[i]
		r := sfxRow{label: s.tr.T("sfx_f_wave"), value: fmt.Sprintf("%d: %s", w.Frame, sfx.WaveName(w.Bits)),
			step: func(d int) { e.Wave[i].Bits = cycleWave(e.Wave[i].Bits, d); s.sfxChanged() }}
		if i > 0 {
			r.del = func() { e.Wave = append(e.Wave[:i], e.Wave[i+1:]...); s.sfxChanged() }
		}
		rows = append(rows, r)
	}
	if len(e.Wave) < sfx.MaxWaveSteps {
		rows = append(rows, sfxRow{label: s.tr.T("sfx_f_wave_add"), act: func() {
			last := e.Wave[len(e.Wave)-1]
			e.Wave = append(e.Wave, sfx.WaveStep{Frame: min(last.Frame+1, e.Length), Bits: last.Bits})
			s.sfxChanged()
		}})
	}
	num(s.tr.T("sfx_f_attack"), &e.A, 0, 15, 1)
	num(s.tr.T("sfx_f_decay"), &e.D, 0, 15, 1)
	num(s.tr.T("sfx_f_sustain"), &e.S, 0, 15, 1)
	num(s.tr.T("sfx_f_release"), &e.R, 0, 15, 1)
	num(s.tr.T("sfx_f_pw"), &e.Pulse.Width, 0, 4095, 16)
	num(s.tr.T("sfx_f_pw_speed"), &e.Pulse.Speed, -2048, 2047, 4)
	num(s.tr.T("sfx_f_pw_min"), &e.Pulse.Min, 0, 4095, 16)
	num(s.tr.T("sfx_f_pw_max"), &e.Pulse.Max, 0, 4095, 16)
	on := s.tr.T("sfx_off")
	if e.Filter.On {
		on = s.tr.T("sfx_on")
	}
	rows = append(rows, sfxRow{label: s.tr.T("sfx_f_filter"), value: on, step: func(int) { e.Filter.On = !e.Filter.On; s.sfxChanged() }, act: func() { e.Filter.On = !e.Filter.On; s.sfxChanged() }})
	if e.Filter.On {
		rows = append(rows, sfxRow{label: s.tr.T("sfx_f_fmode"), value: filterText(e.Filter.Mode), step: func(d int) {
			i := 0
			for n, m := range filterModes {
				if m == e.Filter.Mode {
					i = n
				}
			}
			e.Filter.Mode = filterModes[(i+d%len(filterModes)+len(filterModes))%len(filterModes)]
			s.sfxChanged()
		}})
		num(s.tr.T("sfx_f_res"), &e.Filter.Resonance, 0, 15, 1)
		num(s.tr.T("sfx_f_cutoff"), &e.Filter.Cutoff, 0, 2047, 16)
		num(s.tr.T("sfx_f_cut_speed"), &e.Filter.Speed, -2048, 2047, 4)
	}
	num(s.tr.T("sfx_f_arp_speed"), &e.ArpSpeed, 1, 16, 1)
	for i := range e.Arp {
		i := i
		rows = append(rows, sfxRow{label: s.tr.T("sfx_f_arp"), value: fmt.Sprintf("%d: %+d", i+1, e.Arp[i]),
			step: func(d int) { clampTo(&e.Arp[i], d, -48, 48); s.sfxChanged() },
			del:  func() { e.Arp = append(e.Arp[:i], e.Arp[i+1:]...); s.sfxChanged() }})
	}
	if len(e.Arp) < sfx.MaxArp {
		rows = append(rows, sfxRow{label: s.tr.T("sfx_f_arp_add"), act: func() { e.Arp = append(e.Arp, 0); s.sfxChanged() }})
	}
	num(s.tr.T("sfx_f_slide"), &e.Slide, -4096, 4095, 4)
	num(s.tr.T("sfx_f_volume"), &e.Volume, 0, 15, 1)
	rows = append(rows, sfxRow{label: s.tr.T("sfx_f_target"), value: string(s.mus.sfx.target), step: func(d int) {
		ts := sfx.Targets()
		i := 0
		for n, t := range ts {
			if t == s.mus.sfx.target {
				i = n
			}
		}
		s.mus.sfx.target = ts[(i+d%len(ts)+len(ts))%len(ts)]
	}, act: s.sfxExport})
	return rows
}

func filterText(m int) string {
	var p []string
	if m&sfx.LP != 0 {
		p = append(p, "lp")
	}
	if m&sfx.BP != 0 {
		p = append(p, "bp")
	}
	if m&sfx.HP != 0 {
		p = append(p, "hp")
	}
	return strings.Join(p, "+")
}

func (s *state) sfxRename() {
	e := s.sfxCur()
	if e == nil {
		return
	}
	m := &s.mus
	p := &m.prompt
	p.active, p.label, p.focus = true, s.tr.T("sfx_prompt_name"), true
	p.commit = func(text string) {
		name := strings.ToLower(strings.TrimSpace(text))
		if !sfx.ValidName(name) {
			m.note = s.tr.TF("sfx_err_name", map[string]any{"Value": name})
			return
		}
		for i, o := range m.sfx.bank.Effects {
			if o.Name == name && i != m.sfx.sel {
				m.note = s.tr.TF("sfx_err_dup", map[string]any{"Value": name})
				return
			}
		}
		s.sfxTrack(func() { e.Name = name; s.sfxChanged() })
	}
	p.ed.SetText(e.Name)
	p.ed.SetCaret(len(e.Name), len(e.Name))
}

// ---- file and export ----

// sfxSubject is the effects bank seen by the shared save pipeline of binguard.go.
func (s *state) sfxSubject() binSubject {
	f := &s.mus.sfx
	path, _ := s.sfxPath()
	return binSubject{g: &f.fg, path: path, dirty: f.dirty,
		reload: func() error { s.sfxReloadFile(); return nil },
		save:   func() bool { s.sfxSave(); return !f.dirty }}
}

// sfxReloadFile takes the file into the bank again, dropping the edits.
func (s *state) sfxReloadFile() {
	f := &s.mus.sfx
	s.sfxStopAudition()
	f.loaded, f.undo, f.redo = false, nil, nil
	s.sfxOpen()
}

// fileCRLF reports the line ending of the file at path: crlf when its first
// line ends with CRLF, known when it has a line end at all.
func fileCRLF(path string) (crlf, known bool) {
	b, err := readLimited(path, 1<<16)
	if err != nil && len(b) == 0 {
		return false, false
	}
	i := bytes.IndexByte(b, '\n')
	if i < 0 {
		return false, false
	}
	return i > 0 && b[i-1] == '\r', true
}

// sfxCRLF says whether the effects file is written with CRLF: as the file is
// now, else as the project file (pagezero.toml), else LF. The focused
// document has no say.
func (s *state) sfxCRLF(path string) bool {
	if crlf, known := fileCRLF(path); known {
		return crlf
	}
	if p := s.ws.Project; p != nil {
		if crlf, known := fileCRLF(filepath.Join(p.Root, project.FileName)); known {
			return crlf
		}
	}
	return false
}

func (s *state) sfxSave() {
	m := &s.mus
	f := &m.sfx
	f.asking = false
	path, ok := s.sfxPath()
	if !ok {
		m.note = s.tr.T("sfx_no_project")
		return
	}
	if f.bad && !f.replaceOK {
		// The file was not read as a bank: never replace it unasked.
		f.asking = true
		args := map[string]any{"File": sfxFileRel}
		msg := s.tr.TF("sfx_replace_msg_off", args)
		if s.histKeepsPath(path) {
			msg = s.tr.TF("sfx_replace_msg", args)
		}
		s.saveQuestionFn(s.tr.T("sfx_replace_title"), msg, s.tr.T("sfx_replace_yes"),
			func() bool { f.replaceOK = true; return true }, func() bool { s.sfxSave(); return !f.dirty })
		return
	}
	b := s.sfxSubject()
	if s.binSaveAsks(b) {
		m.note = ""     // the old "Saved" would sit beside the question
		f.asking = true // the question saves again by itself
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		m.note = s.tr.TF("sfx_save_failed", map[string]any{"Err": s.osErrText(err)})
		return
	}
	text := sfx.Format(f.bank)
	if s.sfxCRLF(path) {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	f.writing = true
	err := s.guardedWriteFile(path, []byte(text), 0o644)
	f.writing = false
	if isWriteRefused(err) {
		m.note = s.status // the guard says why
		return
	}
	if err != nil {
		m.note = s.tr.TF("sfx_save_failed", map[string]any{"Err": s.osErrText(err)})
		return
	}
	f.fg.track(path)
	f.dirty, f.bad, f.problem = false, false, ""
	f.saved = sfx.Format(f.bank)
	s.expRefresh()
	m.note = s.tr.TF("sfx_saved", map[string]any{"File": sfxFileRel})
}

var sfxExt = map[sfx.Target]string{
	sfx.TargetACME: ".asm", sfx.TargetTass64: ".asm", sfx.TargetKickAss: ".asm", sfx.TargetCA65: ".s",
	sfx.TargetCC65: ".c", sfx.TargetBASIC: ".bas",
}

// generated lines start the files the exporter writes; a file that does not
// start so is the user's and is never overwritten.
var sfxMarkers = []string{"; Sound effects, made by PageZero", "// Sound effects, made by PageZero", "/* Sound effects, made by PageZero", "10 rem sound effects made by pagezero"}

// sfxExport writes the exported player next to the effects file.
func (s *state) sfxExport() {
	m := &s.mus
	f := &m.sfx
	s.sfxOpen()
	p := s.ws.Project
	if p == nil || s.ws.Implicit || f.bank == nil {
		m.note = s.tr.T("sfx_no_project")
		return
	}
	rel := "music/sfx_player" + sfxExt[f.target]
	abs, err := p.Resolve(rel)
	if err != nil {
		m.note = s.tr.TF("sfx_save_failed", map[string]any{"Err": s.osErrText(err)})
		return
	}
	out, err := sfx.Export(f.bank, sfx.Options{Target: f.target, Clock: s.sfxClock(), AutoPlay: -1})
	if err != nil {
		m.note = s.tr.TF("sfx_export_failed", map[string]any{"Err": s.sfxExportErr(err)})
		return
	}
	// A file too big to be ours is the user's, like any other file that does
	// not start with a marker (audit 50, A50-B2).
	old, err := readLimited(abs, 1<<20)
	if err == nil || errors.Is(err, fsutil.ErrTooBig) {
		mine := false
		for _, mk := range sfxMarkers {
			mine = mine || strings.HasPrefix(strings.ToLower(string(old)), strings.ToLower(mk))
		}
		if !mine {
			m.note = s.tr.TF("sfx_export_exists", map[string]any{"File": rel})
			return
		}
	}
	if f.target == sfx.TargetBASIC || s.doc != nil && s.doc.Buf.EOL().String() == "CRLF" {
		out = strings.ReplaceAll(out, "\n", "\r\n")
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		m.note = s.tr.TF("sfx_save_failed", map[string]any{"Err": s.osErrText(err)})
		return
	}
	if err := s.guardedWriteFile(abs, []byte(out), 0o644); err != nil {
		if isWriteRefused(err) {
			m.note = s.status // the guard says why
			return
		}
		m.note = s.tr.TF("sfx_save_failed", map[string]any{"Err": s.osErrText(err)})
		return
	}
	s.expRefresh()
	m.note = s.tr.TF("sfx_exported", map[string]any{"File": rel})
}

func (s *state) sfxExportErr(err error) string {
	var pe *sfx.ParseError
	switch {
	case errors.Is(err, sfx.ErrNoEffects):
		return s.tr.T("sfx_err_none")
	case errors.Is(err, sfx.ErrBASICSize):
		return s.tr.T("sfx_err_basic_size")
	case errors.As(err, &pe) && len(pe.Problems) > 0:
		return s.sfxProblemText(pe.Problems[0])
	}
	return s.tr.TF("sfx_export_failed", map[string]any{"Err": s.osErrText(err)})
}

// ---- audition ----

func (s *state) sfxAudition() {
	m := &s.mus
	f := &m.sfx
	if f.play != nil {
		s.sfxStopAudition()
		return
	}
	if s.sfxCur() == nil {
		return
	}
	dev, err := audio.New(audio.Config{})
	if err != nil {
		m.note = s.tr.TF("sfx_no_audio", map[string]any{"Err": s.osErrText(err)})
		return
	}
	a, err := sfx.StartAudition(f.bank, f.sel, s.sfxClock(), dev)
	if err != nil {
		dev.Close()
		m.note = s.tr.TF("sfx_audition_failed", map[string]any{"Err": s.osErrText(err)})
		return
	}
	f.play = a
}

func (s *state) sfxStopAudition() {
	f := &s.mus.sfx
	if f.play != nil {
		f.play.Stop()
		f.play = nil
	}
}

// sfxFrame ends an audition that is over (a frame is drawn while it plays).
func (s *state) sfxFrame() {
	f := &s.mus.sfx
	if f.play != nil && !f.play.Poll() {
		f.play = nil
	}
}

// ---- keys ----

func (s *state) sfxKey(ev key.Event) {
	s.sfxOpen()
	if s.mus.sfx.bank == nil {
		return
	}
	if ev.Name == "Z" && ev.Modifiers.Contain(key.ModShortcut) {
		s.sfxUndo(ev.Modifiers.Contain(key.ModShift))
		return
	}
	s.sfxTrack(func() { s.sfxKeyDo(ev) })
}

func (s *state) sfxKeyDo(ev key.Event) {
	m := &s.mus
	f := &m.sfx
	rows := s.sfxBuildRows()
	f.row = min(max(f.row, 0), max(len(rows)-1, 0))
	step := 1
	if ev.Modifiers.Contain(key.ModShift) {
		step = 10
	}
	switch ev.Name {
	case key.NameUpArrow:
		f.row = max(f.row-1, 0)
	case key.NameDownArrow:
		f.row = min(f.row+1, len(rows)-1)
	case key.NameHome:
		f.row = 0
	case key.NameEnd:
		f.row = len(rows) - 1
	case key.NameLeftArrow, "-":
		if len(rows) > 0 && rows[f.row].step != nil {
			rows[f.row].step(-step)
		}
	case key.NameRightArrow, "+", "=":
		if len(rows) > 0 && rows[f.row].step != nil {
			rows[f.row].step(step)
		}
	case key.NameReturn:
		if len(rows) > 0 && rows[f.row].act != nil {
			rows[f.row].act()
		}
	case key.NameDeleteForward:
		if len(rows) > 0 && rows[f.row].del != nil {
			rows[f.row].del()
		}
	case key.NameSpace:
		s.sfxAudition()
	case "S":
		s.sfxSave()
	case "G":
		s.sfxExport()
	case "[":
		s.sfxSelect(f.sel - 1)
	case "]":
		s.sfxSelect(f.sel + 1)
	case "N":
		if len(f.bank.Effects) >= sfx.MaxEffects {
			return
		}
		e := sfx.New(s.sfxFreeName("effect"))
		f.bank.Effects = append(f.bank.Effects, e)
		s.sfxSelect(len(f.bank.Effects) - 1)
		f.dirty = true
	case "D":
		if e := s.sfxCur(); e != nil && len(f.bank.Effects) < sfx.MaxEffects {
			c := e.Clone()
			c.Name = s.sfxFreeName(strings.TrimRight(e.Name, "0123456789"))
			f.bank.Effects = append(f.bank.Effects, c)
			s.sfxSelect(len(f.bank.Effects) - 1)
			f.dirty = true
		}
	case "X":
		if len(f.bank.Effects) > 1 {
			i := f.sel
			f.bank.Effects = append(f.bank.Effects[:i], f.bank.Effects[i+1:]...)
			s.sfxSelect(min(i, len(f.bank.Effects)-1))
			f.dirty = true
		}
	}
}

func (s *state) sfxSelect(i int) {
	f := &s.mus.sfx
	if f.bank == nil || len(f.bank.Effects) == 0 {
		return
	}
	s.sfxStopAudition()
	f.sel = min(max(i, 0), len(f.bank.Effects)-1)
	f.row = 0
	s.sfxRender()
}

func (s *state) sfxFreeName(base string) string {
	if base == "" || !sfx.ValidName(base) {
		base = "effect"
	}
	for n := 1; n < 1000; n++ {
		name := fmt.Sprintf("%s%d", base, n)
		if len(name) > sfx.MaxNameLen {
			name = name[len(name)-sfx.MaxNameLen:]
		}
		free := true
		for _, e := range s.mus.sfx.bank.Effects {
			free = free && e.Name != name
		}
		if free {
			return name
		}
	}
	return "effect"
}

// ---- drawing ----

func colGraphFreq() color.NRGBA  { return tok().Hue.Blue }
func colGraphPulse() color.NRGBA { return tok().Hue.Green }
func colGraphCut() color.NRGBA   { return tok().Hue.Yellow }
func colGraphGate() color.NRGBA  { return tok().Border }

func (s *state) layoutSFX(gtx layout.Context, r image.Rectangle, org image.Point) {
	m := &s.mus
	f := &m.sfx
	s.sfxOpen()
	rh, pad := m.rowH, gtx.Dp(8)
	if f.bank == nil {
		return
	}
	rows := s.sfxBuildRows()
	f.rows = rows
	f.row = min(max(f.row, 0), max(len(rows)-1, 0))
	const visible = musicRows
	f.top = min(max(f.top, f.row-visible+1), f.row)
	f.top = min(max(f.top, 0), max(len(rows)-visible, 0))
	leftW := min(52*m.cw, r.Dx())
	// The label column, then "- value +", then a delete button for a step.
	lw := min(22*m.cw, leftW*2/5)
	sq := rh - 2 // a small square button
	vw := min(max(leftW-pad-lw-3*sq-m.cw, 8*m.cw), 11*m.cw)
	for i := f.top; i < len(rows) && i < f.top+visible; i++ {
		y := (i - f.top) * rh
		row := rows[i]
		rr := image.Rect(0, y, leftW, y+rh)
		c := tok().Text
		lc := tok().TextSecondary
		if i == f.row {
			m.box(gtx, rr, tok().Selection)
			lc = tok().OnSelection(lc)
		} else if m.hoverAt(rr, org) {
			m.box(gtx, rr, tok().Hover)
		}
		idx := i
		m.semRect(gtx, rr, sem{role: roleButton, label: row.label + ": " + row.value, selected: i == f.row})
		m.zones = append(m.zones, zone{r: rr.Add(org), act: func() {
			f.row = idx
			if rows[idx].act != nil {
				s.sfxTrack(rows[idx].act)
			}
		}})
		m.text(gtx, s.th, pad, y, lw-m.cw/2, row.label, lc)
		vx := pad + lw
		if row.step != nil {
			// Steppers for a value that is changed with Left and Right.
			stepBy := func(d int) func() {
				return func() { f.row = idx; s.sfxTrack(func() { rows[idx].step(d) }) }
			}
			s.musicIconBtn(gtx, org, fmt.Sprintf("dec%d", i), vx, y, icons.Minus, s.tr.T("sfx_tip_dec"), "←", false, stepBy(-1))
			vx += sq + m.cw/4
			m.text(gtx, s.th, vx, y, vw, row.value, c)
			s.musicIconBtn(gtx, org, fmt.Sprintf("inc%d", i), vx+vw, y, icons.Plus, s.tr.T("sfx_tip_inc"), "→", false, stepBy(1))
		} else {
			m.text(gtx, s.th, vx, y, leftW-vx-pad, row.value, c)
		}
		if row.del != nil {
			del := row.del
			s.musicIconBtn(gtx, org, fmt.Sprintf("del%d", i), vx+vw+sq+m.cw/2, y, icons.Trash2, s.tr.T("sfx_tip_del"), "Del",
				false, func() { f.row = idx; s.sfxTrack(del) })
		}
	}
	// The right side: the toolbar, the effects, then the graphs.
	rx := leftW + pad
	gw := r.Dx() - rx - pad
	if gw < 8*m.cw {
		return
	}
	x := rx
	title := s.tr.TF("sfx_effects", map[string]any{"N": len(f.bank.Effects)})
	if f.dirty {
		title += " *"
	}
	tx := s.sfxToolbar(gtx, org, rx, gw)
	m.text(gtx, s.th, x, 0, max(tx-x-m.cw, 0), title, tok().TextSecondary)
	cx := rx
	for i, e := range f.bank.Effects {
		w := (len(e.Name) + 2) * m.cw
		if cx+w > rx+gw {
			break
		}
		rr := image.Rect(cx, rh, cx+w, 2*rh)
		c := tok().TextSecondary
		if i == f.sel {
			m.box(gtx, rr, tok().Selection)
			c = tok().Text
		} else if m.hoverAt(rr, org) {
			m.box(gtx, rr, tok().Hover)
		}
		m.text(gtx, s.th, cx+m.cw, rh, w, e.Name, c)
		m.semRect(gtx, rr, sem{role: roleTab, label: e.Name, selected: i == f.sel})
		idx := i
		m.zones = append(m.zones, zone{r: rr.Add(org), act: func() { s.sfxSelect(idx) }})
		cx += w + m.cw/2
	}
	if f.problem != "" {
		m.text(gtx, s.th, rx, 2*rh, gw, f.problem, tok().Error)
	}
	// The graphs: frequency, pulse width and cutoff, one strip each, a column
	// per frame; the gate is shaded behind them. A line below marks the frame
	// being played.
	gy := 3 * rh
	gh := (visible - 4) * rh / 3
	n := len(f.frames)
	if n == 0 {
		return
	}
	e := s.sfxCur()
	colW := max(gw/n, 1)
	type series struct {
		c    color.NRGBA
		v    func(sfx.Frame) int
		max  int
		name string
	}
	graphs := []series{
		{colGraphFreq(), func(fr sfx.Frame) int { return fr.Freq }, 0, s.tr.T("sfx_g_freq")},
		{colGraphPulse(), func(fr sfx.Frame) int { return fr.Pulse }, 4095, s.tr.T("sfx_g_pulse")},
		{colGraphCut(), func(fr sfx.Frame) int { return fr.Cutoff }, 2047, s.tr.T("sfx_g_cutoff")},
	}
	for gi, g := range graphs {
		top := gy + gi*(gh+2)
		area := image.Rect(rx, top, rx+n*colW, top+gh)
		m.box(gtx, area, tok().Chrome)
		for k := 0; k < n && e != nil && k < e.Gate; k++ {
			m.box(gtx, image.Rect(rx+k*colW, top+gh-2, rx+(k+1)*colW, top+gh), colGraphGate())
		}
		hi := g.max
		if hi == 0 {
			for _, fr := range f.frames {
				hi = max(hi, g.v(fr))
			}
			hi = max(hi, 1)
		}
		if gi == 2 && (e == nil || !e.Filter.On) {
			m.text(gtx, s.th, rx+m.cw, top, gw, g.name+": "+s.tr.T("sfx_off"), tok().TextSecondary)
			continue
		}
		for k, fr := range f.frames {
			h := max(g.v(fr)*(gh-2)/hi, 1)
			m.box(gtx, image.Rect(rx+k*colW, top+gh-2-h, rx+(k+1)*colW-min(colW/4, 1), top+gh-2), g.c)
		}
		// The caption sits on a chip of the panel colour, so the bars never
		// make it unreadable.
		cw := (utf8.RuneCountInString(g.name) + 2) * m.cw
		m.box(gtx, image.Rect(rx, top, min(rx+cw, rx+gw), top+rh), tok().Chrome)
		m.text(gtx, s.th, rx+m.cw, top, gw, g.name, tok().TextSecondary)
	}
	if f.play != nil {
		k := min(f.play.Frame(), n-1)
		py := gy + 3*(gh+2)
		m.box(gtx, image.Rect(rx+k*colW, py, rx+(k+1)*colW, py+3), tok().Accent)
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(30 * time.Millisecond)})
	}
	m.text(gtx, s.th, rx, gy+3*(gh+2)+4, gw, s.tr.TF("sfx_frames", map[string]any{"N": n, "Gate": e.Gate}), tok().TextSecondary)
}

// sfxToolbar draws the icon buttons of the effects editor, right-aligned in
// the area of width gw at rx, and returns the x of the first of them. Each has
// a tooltip with its key.
func (s *state) sfxToolbar(gtx layout.Context, org image.Point, rx, gw int) int {
	m := &s.mus
	f := &m.sfx
	press := func(n key.Name) func() {
		return func() { s.sfxKey(key.Event{Name: n, State: key.Press}) }
	}
	last := len(f.bank.Effects) <= 1
	delTip := s.tr.T("sfx_tip_delete")
	if last {
		delTip = s.tr.T("sfx_tip_delete_last")
	}
	type tb struct {
		ic       icons.Icon
		tip, key string
		off      bool
		act      func()
	}
	items := []tb{
		{icons.Play, s.tr.T("sfx_tip_play"), "Space", false, press(key.NameSpace)},
		{icons.Save, s.tr.T("sfx_tip_save"), "S", false, press("S")},
		{icons.Upload, s.tr.T("sfx_tip_export"), "G", false, press("G")},
		{icons.ChevronLeft, s.tr.T("sfx_tip_prev"), "[", false, press("[")},
		{icons.ChevronRight, s.tr.T("sfx_tip_next"), "]", false, press("]")},
		{icons.Plus, s.tr.T("sfx_tip_new"), "N", len(f.bank.Effects) >= sfx.MaxEffects, press("N")},
		{icons.Copy, s.tr.T("sfx_tip_copy"), "D", len(f.bank.Effects) >= sfx.MaxEffects, press("D")},
		{icons.Trash2, delTip, "X", last, press("X")},
		{icons.Undo2, s.tr.T("sfx_tip_undo"), s.shortcut(ide.CmdEditUndo), len(f.undo) == 0, func() { s.sfxUndo(false) }},
	}
	sq := m.rowH - 2
	step := sq + m.cw/2
	x := rx + gw - len(items)*step + m.cw/2
	for x < rx && len(items) > 0 {
		items = items[:len(items)-1]
		x = rx + gw - len(items)*step + m.cw/2
	}
	x0 := x
	for i, it := range items {
		x = s.musicIconBtn(gtx, org, fmt.Sprintf("tb%d", i), x, 0, it.ic, it.tip, it.key, it.off, it.act)
	}
	return x0
}
