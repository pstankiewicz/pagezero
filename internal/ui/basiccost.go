package ui

import (
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"pagezero/internal/basiccost"
	"pagezero/internal/editor/view"
	"pagezero/internal/emu"
	"pagezero/internal/fsutil"
	"pagezero/internal/ide"
	"pagezero/internal/machine"
	"pagezero/internal/project"
	"pagezero/internal/settings"
)

// The cost of BASIC lines in the window (package basiccost):
//
//   - the static cost in the gutter of BASIC and structured BASIC files (the
//     address of the BASIC line, its LIST length, the bytes the source line
//     adds), computed on a worker about 150 ms after the text stopped
//     changing, nothing while it does not change;
//   - the BASIC line profile: started and stopped by command, exact on the
//     built-in emulator (every cycle counted for the line in CURLIN),
//     sampled on VICE under the debugger; its result is the heat in the
//     gutter, the numbers in the gutter's tooltip and the BASIC Profile
//     panel (bcpanel.go).

// bcDebounce is the quiet time after an edit before the cost is computed.
const bcDebounce = 150 * time.Millisecond

// bcMaxSource bounds the text one computation reads.
const bcMaxSource = 4 << 20

// bcMaxTargets bounds the structured BASIC targets tried for an included
// file.
const bcMaxTargets = 8

type bcSnap struct {
	ver  uint64
	proj *project.Project
	st   *basiccost.Static
	key  string // what the cells of the document are kept under
}

// bcRun is the result of a profile run with the run it belongs to.
type bcRun struct {
	p   *basiccost.Profile
	gen uint64
}

type bcResult struct {
	od   *openDoc
	snap *bcSnap
}

// The states of the BASIC line profile.
const (
	bcIdle = iota
	bcBuiltin
	bcVICE
)

type bcUI struct {
	on    bool // the [editor] basic_cost setting
	snaps map[*openDoc]*bcSnap
	// The pending computation: the document and version waiting for the
	// quiet time, and when it is due; busy while a worker runs.
	pendOD  *openDoc
	pendVer uint64
	dueAt   time.Time
	busy    bool
	done    chan bcResult

	// The profile.
	mode     int
	sess     *emu.Session       // the built-in machine measured
	sampler  *basiccost.Sampler // VICE
	stopSamp chan struct{}
	sampDone chan struct{}
	results  chan bcRun
	gen      atomic.Uint64 // bumped by every start and clear: a late result of an older run is dropped
	waitGen  uint64        // the run whose result is awaited (0: none)
	prof     *basiccost.Profile
	profAt   time.Time

	panel bcPanel
}

func (s *state) registerBasicCostCommands() {
	s.bc.snaps = map[*openDoc]*bcSnap{}
	s.bc.done = make(chan bcResult, 4)
	s.bc.results = make(chan bcRun, 4)
	s.bc.panel.sortCol = bcColWeight // hottest first
	s.disp.On(ide.CmdViewBasicCost, func() { s.setBasicCost(!s.bc.on, true) })
	s.disp.On(ide.CmdBasicProfileStart, s.basicProfileStart)
	s.disp.On(ide.CmdBasicProfileStop, s.basicProfileStop)
	s.disp.On(ide.CmdBasicProfileClear, s.basicProfileClear)
	s.disp.On(ide.CmdViewBasicProfile, s.toggleBasicProfilePanel)
}

// isBasicDoc reports whether a document is BASIC (any dialect) or
// structured BASIC.
func isBasicDoc(od *openDoc) bool {
	return od != nil && (od.doc.Lang.ID == "basic" || od.doc.Lang.ID == "sbasic")
}

// setBasicCost shows or hides the columns; save writes the choice.
func (s *state) setBasicCost(on, save bool) {
	s.bc.on = on
	if !save || s.cfg == nil {
		return
	}
	path := s.cfg.SettingsPath()
	s.saveSetting(func(x *settings.Settings) { x.Editor.BasicCost = on }, func() error { return settings.SetEditorBasicCost(path, on) },
		func() { s.setBasicCost(!on, false) }, nil)
}

// basicCostWanted says whether the static cost of a document is needed: for
// the columns or for the heat of a profile.
func (s *state) basicCostWanted(od *openDoc) bool {
	return isBasicDoc(od) && (s.bc.on || s.bc.prof != nil)
}

// basicCostFrame runs once per frame: it takes finished computations and
// starts the next one for a shown document whose text changed.
func (s *state) basicCostFrame() {
	u := &s.bc
	for {
		select {
		case r := <-u.done:
			u.busy = false
			if slices.Contains(s.docs, r.od) {
				u.snaps[r.od] = r.snap
			}
			continue
		case r := <-u.results:
			s.basicProfileResult(r)
			continue
		default:
		}
		break
	}
	if len(u.snaps) > 0 && len(u.snaps) > len(s.docs) {
		for od := range u.snaps {
			if !slices.Contains(s.docs, od) {
				delete(u.snaps, od)
			}
		}
	}
	if u.mode == bcBuiltin && u.sess != s.emu.sess {
		// The machine was closed under the profile: nothing more to read.
		u.mode, u.sess, u.waitGen = bcIdle, nil, 0
		s.status = s.tr.T("status_bc_machine_gone")
	}
	if u.busy {
		return
	}
	for _, g := range s.groups() {
		t := g.cur()
		if t == nil || !s.basicCostWanted(t.od) {
			continue
		}
		od := t.od
		ver := s.bcVersion(od)
		if sn := u.snaps[od]; sn != nil && sn.ver == ver && sn.proj == s.ws.Project {
			continue
		}
		now := time.Now()
		if u.pendOD != od || u.pendVer != ver {
			u.pendOD, u.pendVer, u.dueAt = od, ver, now.Add(bcDebounce)
			if u.snaps[od] == nil {
				u.dueAt = now // a newly shown file gets its columns at once
			} else {
				time.AfterFunc(bcDebounce, s.wake)
				return
			}
		}
		if now.Before(u.dueAt) {
			return
		}
		u.pendOD = nil
		s.basicCostStart(od, ver)
		return
	}
}

// bcVersion changes with the text of a document and, for structured BASIC,
// with the text of the other open structured BASIC files (an include).
func (s *state) bcVersion(od *openDoc) uint64 {
	v := od.doc.Buf.Version()
	if od.doc.Lang.ID != "sbasic" {
		return v
	}
	for i, o := range s.docs {
		if o != od && o.doc.Lang.ID == "sbasic" {
			v += uint64(i+1) * 0x9E3779B97F4A7C15 * (o.doc.Buf.Version() + 1)
		}
	}
	return v
}

// bcJob is what a worker needs: copies, so the UI goes on editing.
type bcJob struct {
	od      *openDoc
	ver     uint64
	proj    *project.Project
	mach    machine.Profile
	path    string // absolute
	rel     string // project-relative, slashes; "" outside the project
	text    []byte
	buffers map[string][]byte // unsaved BASIC buffers by folded absolute path
	defines map[string]int64  // defines of the default profile, as the build uses
}

func (s *state) basicCostStart(od *openDoc, ver uint64) {
	if od.doc.Buf.Len() > bcMaxSource {
		s.bc.snaps[od] = &bcSnap{ver: ver, proj: s.ws.Project}
		return
	}
	j := bcJob{od: od, ver: ver, proj: s.ws.Project, mach: s.machineProfile(), path: od.doc.Path, rel: s.relPath(od),
		text: od.doc.Buf.Bytes(), buffers: map[string][]byte{}}
	if p := s.ws.Project; p != nil {
		j.defines = p.Profiles[p.DefaultProfile].Defines
	}
	total := len(j.text)
	for _, o := range s.docs {
		if o == od || o.doc.Lang.ID != "sbasic" || !o.doc.Buf.Modified() {
			continue
		}
		if total += o.doc.Buf.Len(); total > bcMaxSource {
			break
		}
		j.buffers[bcPathKey(o.doc.Path)] = o.doc.Buf.Bytes()
	}
	j.buffers[bcPathKey(od.doc.Path)] = j.text
	s.bc.busy = true
	done, wake := s.bc.done, s.wake
	go func() {
		sn := computeBasicCost(j)
		done <- bcResult{od: j.od, snap: sn}
		wake()
	}()
}

func bcPathKey(p string) string { return strings.ToLower(filepath.ToSlash(filepath.Clean(p))) }

// bcFS reads the unsaved buffers first, then the project's files.
type bcFS struct {
	p   *project.Project
	buf map[string][]byte
}

func (f bcFS) ReadFile(path string) ([]byte, error) {
	if b, ok := f.buf[bcPathKey(filepath.FromSlash(path))]; ok {
		return b, nil
	}
	if f.p == nil {
		return nil, errOutsideProject
	}
	rel, ok := f.p.Rel(filepath.FromSlash(path))
	if !ok {
		return nil, errOutsideProject
	}
	abs, err := f.p.Resolve(rel)
	if err != nil {
		return nil, err
	}
	return fsutil.ReadCapped(abs, bcMaxSource)
}

// computeBasicCost works out the static cost of a document, on a worker.
func computeBasicCost(j bcJob) *bcSnap {
	sn := &bcSnap{ver: j.ver, proj: j.proj, key: j.rel}
	if sn.key == "" {
		sn.key = filepath.ToSlash(j.path)
	}
	structured := strings.EqualFold(filepath.Ext(j.path), ".sbas")
	src := basiccost.Source{Structured: structured, Path: j.path, Rel: sn.key, Data: j.text, Machine: j.mach,
		FS: bcFS{p: j.proj, buf: j.buffers}, Defines: j.defines}
	if j.proj != nil {
		p := j.proj
		src.Root = p.Root
		src.RelOf = func(f string) (string, bool) {
			rel, ok := p.Rel(filepath.FromSlash(f))
			return filepath.ToSlash(rel), ok
		}
	} else {
		src.RelOf = func(f string) (string, bool) { return filepath.ToSlash(f), true }
	}
	isFile := func(source string) (string, bool) {
		abs, err := j.proj.Resolve(strings.ReplaceAll(source, `\`, "/"))
		return abs, err == nil && bcPathKey(abs) == bcPathKey(j.path)
	}
	own := false
	if j.proj != nil {
		// The target that builds the file gives the dialect and the load
		// address.
		for i := range j.proj.Targets {
			if t := &j.proj.Targets[i]; len(t.Sources) == 1 {
				if _, ok := isFile(t.Sources[0]); ok {
					src.Dialect, src.BasicStart, own = t.Dialect, t.BasicStart, true
					break
				}
			}
		}
	}
	if structured && !own && j.proj != nil {
		// A file no target builds is included: its cost comes with the
		// program that includes it, at that program's addresses.
		tried := 0
		for i := range j.proj.Targets {
			t := &j.proj.Targets[i]
			if len(t.Sources) != 1 || !strings.EqualFold(filepath.Ext(t.Sources[0]), ".sbas") || tried >= bcMaxTargets {
				continue
			}
			abs, err := j.proj.Resolve(strings.ReplaceAll(t.Sources[0], `\`, "/"))
			if err != nil {
				continue
			}
			tried++
			main, err := bcFS{p: j.proj, buf: j.buffers}.ReadFile(abs)
			if err != nil {
				continue
			}
			ms := src
			ms.Path, ms.Data, ms.Dialect = abs, main, t.Dialect
			if c, _ := basiccost.Compute(ms); c.Has(sn.key) {
				sn.st = c
				return sn
			}
		}
	}
	sn.st, _ = basiccost.Compute(src) // a program of its own
	return sn
}

// bcStatic is the static cost of a document and the key of its cells.
func (s *state) bcStatic(od *openDoc) (*basiccost.Static, string) {
	sn := s.bc.snaps[od]
	if sn == nil || sn.st == nil {
		return nil, ""
	}
	return sn.st, sn.key
}

// basicCell is the info cell of a line of a BASIC document.
func (s *state) basicCell(od *openDoc, line int) view.InfoCell {
	st, key := s.bcStatic(od)
	c := st.Cell(key, line)
	if !c.OK {
		return view.InfoCell{}
	}
	return view.InfoCell{OK: true, Basic: true, Addr: c.Addr, Bytes: c.Bytes, List: c.LineListLen, Warn: c.Over, Cont: !c.First}
}

// basicTip is the tooltip of the info columns of a BASIC line: what the
// columns say in words, the program's total and what a profile measured.
func (s *state) basicTip(od *openDoc, line int) string {
	st, key := s.bcStatic(od)
	if st == nil {
		return s.tr.T("bc_tip_none")
	}
	c := st.Cell(key, line)
	tot := s.tr.TF("bc_tip_total", map[string]any{"Lines": s.plural("bc_lines", st.Total.Lines), "Bytes": s.plural("bytes", st.Total.Bytes),
		"Start": bcAddr(st.Total.Start), "End": bcAddr(st.Total.End - 1)})
	if !c.OK {
		return s.tr.T("bc_tip_nocode") + " " + tot
	}
	d := map[string]any{"Line": c.Basic, "Addr": bcAddr(c.Addr), "Bytes": s.plural("bytes", c.LineBytes),
		"Chars": s.plural("bc_chars", c.LineListLen), "Tokens": s.plural("bc_tokens", c.LineTokens),
		"Own": s.plural("bytes", c.Bytes), "OwnChars": s.plural("bc_chars", c.ListLen), "OwnTokens": s.plural("bc_tokens", c.Tokens)}
	var b strings.Builder
	b.WriteString(s.tr.TF("bc_tip_line", d))
	if c.Shared > 0 || c.Lines > 1 {
		b.WriteString(" ")
		b.WriteString(s.tr.TF("bc_tip_adds", d))
	}
	if c.Shared > 0 {
		b.WriteString(" ")
		b.WriteString(s.plural("bc_tip_shared", c.Shared))
	}
	if c.Lines > 1 {
		b.WriteString(" ")
		b.WriteString(s.plural("bc_tip_spans", c.Lines))
	}
	if c.Over {
		b.WriteString(" ")
		b.WriteString(s.tr.TF("bc_tip_over", map[string]any{"Max": st.Screen}))
	}
	if c.Back != nil {
		b.WriteString(" ")
		b.WriteString(s.tr.TF("bc_tip_back", map[string]any{"To": c.Back.To, "LinesText": s.plural("bc_lines", c.Back.Lines),
			"CyclesText": s.plural("cycles", c.Back.Cycles)}))
	}
	if p := s.bc.prof; p != nil {
		if m, _, ok := st.Measured(p, key, line); ok {
			b.WriteString(" ")
			pct := s.decimal(m.Percent, 1)
			switch {
			case p.Approximate:
				b.WriteString(s.tr.TF("bc_tip_sampled", map[string]any{"Pct": pct, "Samples": s.plural("bc_samples", int(m.Samples))}))
			default:
				b.WriteString(s.tr.TF("bc_tip_measured", map[string]any{"Pct": pct, "Cycles": s.plural("cycles", int(m.Cycles)),
					"Starts": s.plural("bc_starts", int(m.Count))}))
			}
			if c.Shared > 0 {
				b.WriteString(" ")
				b.WriteString(s.tr.T("bc_tip_whole_line"))
			}
		} else {
			b.WriteString(" ")
			b.WriteString(s.tr.T("bc_tip_not_run"))
		}
	}
	b.WriteString(" ")
	b.WriteString(tot)
	return b.String()
}

// bcAddr writes an address as "$0801".
func bcAddr(n int) string { return "$" + hex4(uint16(min(max(n, 0), 0xFFFF))) }

// basicHeat is the heat of a line of a BASIC document under a profile.
func (s *state) basicHeat(od *openDoc, line int) float32 {
	st, key := s.bcStatic(od)
	if st == nil {
		return 0
	}
	_, h, _ := st.Measured(s.bc.prof, key, line)
	return h
}

// The profile.

// bcTarget is where a profile would run now: the machine of the built-in
// debugger or emulator panel (exact), or VICE under the debugger (sampled).
func (s *state) bcTarget() (mode int, sess *emu.Session, d *ide.Debug) {
	d = s.ctl.Debug()
	if s.dbgStatus.Active && d != nil && !s.dbgStatus.Builtin && s.machineProfile().IsC64() {
		return bcVICE, nil, d
	}
	if s.emu.sess != nil {
		return bcBuiltin, s.emu.sess, nil
	}
	return bcIdle, nil, nil
}

// basicCostReason is why a command of the BASIC cost is off, "" when it can
// run.
func (s *state) basicCostReason(c ide.Command) string {
	switch c {
	case ide.CmdBasicProfileStart:
		if s.bc.mode != bcIdle {
			return s.tr.T("why_bc_running")
		}
		if m, _, _ := s.bcTarget(); m == bcIdle {
			return s.tr.T("why_bc_no_machine")
		}
	case ide.CmdBasicProfileStop:
		if s.bc.mode == bcIdle {
			return s.tr.T("why_bc_not_running")
		}
	case ide.CmdBasicProfileClear:
		if s.bc.prof == nil {
			return s.tr.T("why_bc_no_result")
		}
	}
	return ""
}

func (s *state) basicProfileStart() {
	u := &s.bc
	if why := s.basicCostReason(ide.CmdBasicProfileStart); why != "" {
		s.status = why
		return
	}
	mode, sess, d := s.bcTarget()
	gen := u.gen.Add(1)
	switch mode {
	case bcBuiltin:
		if !sess.StartBasicProfile() {
			s.status = s.tr.T("why_bc_no_machine")
			return
		}
		u.sess = sess
		s.status = s.tr.T("status_bc_started_builtin")
	case bcVICE:
		sm := basiccost.NewSampler()
		stop, done := make(chan struct{}), make(chan struct{})
		u.sampler, u.stopSamp, u.sampDone = sm, stop, done
		results, wake := u.results, s.wake
		go func() {
			defer close(done)
			err := sm.Run(stop, basiccost.SampleEvery, d.PeekBasicLine)
			if err != nil && u.gen.Load() == gen {
				// The session ended or failed: what was sampled is the result.
				results <- bcRun{sm.Profile(), gen}
				wake()
			}
		}()
		s.status = s.tr.T("status_bc_started_vice")
	}
	u.mode, u.waitGen, u.profAt = mode, gen, time.Now()
	s.showBasicProfilePanel(true)
}

func (s *state) basicProfileStop() {
	u := &s.bc
	if u.mode == bcIdle {
		s.status = s.tr.T("why_bc_not_running")
		return
	}
	gen := u.waitGen
	results, wake := u.results, s.wake
	switch u.mode {
	case bcBuiltin:
		if !u.sess.BasicProfile(true, func(p *basiccost.Profile) {
			if p == nil {
				p = &basiccost.Profile{Source: basiccost.SourceBuiltin}
			}
			results <- bcRun{p, gen}
			wake()
		}) {
			u.mode, u.sess = bcIdle, nil
			s.status = s.tr.T("status_bc_machine_gone")
			return
		}
	case bcVICE:
		stop, done, sm := u.stopSamp, u.sampDone, u.sampler
		u.stopSamp = nil
		go func() {
			if stop != nil {
				close(stop)
			}
			<-done
			results <- bcRun{sm.Profile(), gen}
			wake()
		}()
	}
	s.status = s.tr.T("status_bc_stopping")
}

// basicProfileResult takes the result of a run.
func (s *state) basicProfileResult(r bcRun) {
	u := &s.bc
	p := r.p
	if p == nil || r.gen != u.waitGen || u.waitGen == 0 {
		return // a run that was cleared or replaced
	}
	if u.stopSamp != nil { // the session ended under the sampler: let it go
		close(u.stopSamp)
		u.stopSamp = nil
	}
	u.mode, u.sess, u.sampler, u.waitGen = bcIdle, nil, nil, 0
	u.prof = p
	u.panel.reset()
	if p.Approximate {
		s.status = s.tr.TF("status_bc_done_vice", map[string]any{"Samples": s.plural("bc_samples", int(p.Total+p.Direct))})
	} else {
		s.status = s.tr.TF("status_bc_done_builtin", map[string]any{"Cycles": s.plural("cycles", int(min(p.Total, 1<<62)))})
	}
	s.showBasicProfilePanel(false)
}

func (s *state) basicProfileClear() {
	u := &s.bc
	if u.prof == nil {
		s.status = s.tr.T("why_bc_no_result")
		return
	}
	u.prof = nil
	u.panel.reset()
	s.status = s.tr.T("status_bc_cleared")
}

// basicCostCmdState is cmdState for the commands of the BASIC cost.
func (s *state) basicCostCmdState(c ide.Command) (bool, string) {
	switch c {
	case ide.CmdViewBasicCost, ide.CmdViewBasicProfile:
		return true, ""
	}
	return gate(s.basicCostReason(c) == "", whyGeneric)
}
