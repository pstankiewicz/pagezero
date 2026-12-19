package ui

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"

	pzbuild "pagezero/internal/build"
	"pagezero/internal/packcmp"
	"pagezero/internal/project"
)

// Compare Packers (Build > Compare Packers…): builds the target once
// without its packer, packs the program with every installed packer in a
// temporary folder, measures how long each packed program takes to unpack on
// the built-in 6502 core, and lists the results in a box. All of it runs in
// the background, with progress in the status bar and a Cancel button. The
// box has a "Use this packer" button that writes pack = "<id>" into the
// target (with an Undo in the toast that follows).

// packCmpState is the state of a comparison.
type packCmpState struct {
	running     bool
	cancel      context.CancelFunc
	done, total atomic.Int32
	cur         atomic.Value // string: the ID of the packer that runs ("" while building)
}

func (c *packCmpState) name() string {
	if v, ok := c.cur.Load().(string); ok && v != "" {
		return v
	}
	return "…"
}

func (c *packCmpState) stop() {
	if c.cancel != nil {
		c.cancel()
	}
}

// packCmpWhy says why Compare Packers cannot run now: the why key of cmdState
// and, for a reason of its own, its text. Both are empty when it can.
func (s *state) packCmpWhy() (key, msg string) {
	p := s.ws.Project
	switch {
	case !s.wsLoaded || p == nil:
		return whyProject, ""
	case s.pcmp.running:
		return whyGeneric, s.tr.T("pc_why_running")
	case s.ctl.Status().Busy:
		return whyGeneric, s.tr.T("pc_why_busy")
	}
	if t, ok := p.Target(s.buildTarget()); !ok || !packcmp.ComparableTarget(t) {
		return whyGeneric, s.tr.T("pc_why_no_prg")
	}
	return "", ""
}

// comparePackers starts the comparison for the build target.
func (s *state) comparePackers() {
	if s.pcmp.running {
		s.status = s.tr.T("pc_why_running")
		return
	}
	if key, msg := s.packCmpWhy(); key != "" {
		if msg != "" {
			s.status = msg
		}
		return
	}
	if !s.saveAllThen(s.comparePackers) {
		return
	}
	p, name := s.ws.Project, s.buildTarget()
	trusted := s.trustedBy(p.Root) != ""
	ctx, cancel := context.WithCancel(context.Background())
	c := &s.pcmp
	c.running, c.cancel = true, cancel
	c.done.Store(0)
	c.total.Store(int32(len(packcmp.IDs()) + 1))
	c.cur.Store("")
	wake := s.wake
	s.status = s.tr.TF("pc_started", map[string]any{"Target": name})
	s.bg(func() func() {
		set := s.loadSettingsFile() // read here, off the UI thread
		var rows []packcmp.Row
		built, err := packcmp.BuildTarget(ctx, p, name, func(ctx context.Context, bp *project.Project, target string) (*pzbuild.Result, error) {
			return s.ctl.BuildOnce(ctx, bp, target, trusted)
		})
		if err == nil {
			defer built.Cleanup()
			c.done.Store(1)
			if wake != nil {
				wake()
			}
			rows, err = packcmp.Compare(ctx, packcmp.Input{Settings: set, Program: built.Program, Entry: built.Entry,
				Start: built.Start, HasStart: built.HasStart, Options: built.Options},
				func(done, _ int, id string) {
					c.done.Store(int32(done + 1))
					c.cur.Store(id)
					if wake != nil {
						wake()
					}
				})
		}
		return func() {
			cancel()
			c.running, c.cancel = false, nil
			s.packCmpDone(name, rows, err)
		}
	})
}

func (s *state) packCmpDone(target string, rows []packcmp.Row, err error) {
	switch {
	case errors.Is(err, context.Canceled):
		s.status = s.tr.T("pc_cancelled")
		return
	case errors.Is(err, packcmp.ErrBuildFailed):
		s.status = s.tr.T("pc_build_failed")
		return
	case errors.Is(err, packcmp.ErrNoEntry):
		s.status = s.tr.T("pc_no_entry")
		return
	case errors.Is(err, packcmp.ErrNotProgram), errors.Is(err, packcmp.ErrNoTarget):
		s.status = s.tr.T("pc_why_no_prg")
		return
	case err != nil:
		s.status = s.tr.TF("pc_failed", map[string]any{"Err": s.compilerErrText(err)})
		return
	}
	s.status = s.tr.TF("pc_done", map[string]any{"Target": target})
	s.showPackCompare(target, rows)
}

// packRowText is the line of a packer in the result box.
func (s *state) packRowText(r packcmp.Row) modalRow {
	data := map[string]any{"Name": r.ID, "Size": r.Size, "Percent": s.decimal(r.Percent, 1),
		"Cycles": r.Cycles, "Frames": s.decimal(r.Frames, 1), "Text": cleanToolText(r.Detail)}
	switch r.Status {
	case packcmp.OK:
		return modalRow{text: s.tr.TF("pc_row_ok", data)}
	case packcmp.DataOnly:
		return modalRow{text: s.tr.TF("pc_row_data", data)}
	case packcmp.Timeout:
		return modalRow{text: s.tr.TF("pc_row_timeout", data)}
	case packcmp.Missing:
		// greyed: the whole line is the muted prefix
		return modalRow{prefix: s.tr.TF("pc_row_missing", data)}
	}
	switch r.Key {
	case "pc_err_nosys":
		return modalRow{text: s.tr.TF("pc_row_err_nosys", data)}
	case "pc_err_jam":
		return modalRow{text: s.tr.TF("pc_row_err_jam", data)}
	case "bld_pack_no_start":
		return modalRow{text: s.tr.TF("pc_row_nostart", data)}
	}
	return modalRow{text: s.tr.TF("pc_row_failed", data)}
}

// cleanToolText quotes what a tool printed: one line, no control characters.
func cleanToolText(t string) string {
	t = strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\t' || r == 0x7f {
			return -1
		}
		return r
	}, t)
	return strings.Join(strings.Fields(t), " ")
}

// showPackCompare opens the result box.
func (s *state) showPackCompare(target string, rows []packcmp.Row) {
	var lines []modalRow
	var usable []string
	best, bestSize, missing := -1, 0, ""
	for _, r := range rows {
		lines = append(lines, s.packRowText(r))
		if r.Status == packcmp.OK && r.Differs {
			// The reason for the warning has its own line, so it is never cut.
			lines = append(lines, modalRow{prefix: "    ", text: s.tr.T("pc_row_differs_note")})
		}
		if r.Status == packcmp.Missing && missing == "" {
			missing = r.ID
		}
		if r.Status == packcmp.OK || r.Status == packcmp.Timeout {
			if packcmp.SFX(r.ID) {
				usable = append(usable, r.ID)
				if r.Status == packcmp.OK && (best < 0 || r.Size < bestSize) {
					best, bestSize = len(usable)-1, r.Size
				}
			}
		}
	}
	var btns []modalBtn
	var opts []*modalOpt
	if len(usable) > 0 {
		o := &modalOpt{label: s.tr.T("pc_choice"), choices: usable}
		if best >= 0 {
			o.sel = best
		}
		opts = []*modalOpt{o}
		btns = append(btns, modalBtn{label: s.tr.T("pc_use"), def: true, act: func() { s.usePacker(target, o.choices[o.sel]) }})
	}
	if missing != "" {
		btns = append(btns, modalBtn{label: s.tr.T("toast_open_tools"), act: func() { s.openTools(missing) }})
	}
	btns = append(btns, modalBtn{label: s.tr.T("btn_close"), cancel: true, def: len(usable) == 0})
	s.showModalFull(s.tr.TF("pc_title", map[string]any{"Target": target}), s.tr.T("pc_msg"), lines, opts, btns...)
}

// usePacker writes pack = "<id>" into the target, with an Undo.
func (s *state) usePacker(target, id string) {
	p := s.ws.Project
	if p == nil {
		return
	}
	if msg := s.tomlEditBlocked(); msg != "" {
		s.status = msg
		return
	}
	if !s.saveAllThen(func() { s.usePacker(target, id) }) {
		return
	}
	prev, err := project.SetTargetPack(p.Root, target, id)
	if err != nil {
		if errors.Is(err, project.ErrUnsafeEdit) {
			s.tomlFailed(s.tr.T("pc_use_unsafe"), err)
		} else {
			s.tomlFailed(s.tr.TF("pc_use_failed", map[string]any{"Err": s.fileEditErr(err)}), err)
		}
		return
	}
	s.tomlEdited()
	s.reloadProject()
	s.status = s.tr.TF("pc_used", map[string]any{"Target": target, "Packer": id})
	s.notify(notice{kind: toastSuccess, key: "packcmp-use", text: s.status, acts: []toastAct{{label: s.tr.T("toast_undo"), act: func() {
		if _, err := project.SetTargetPack(p.Root, target, prev); err != nil {
			s.tomlFailed(s.tr.TF("pc_use_failed", map[string]any{"Err": s.fileEditErr(err)}), err)
			return
		}
		s.tomlEdited()
		s.reloadProject()
		s.status = s.tr.T("pc_undone")
	}}}})
}
