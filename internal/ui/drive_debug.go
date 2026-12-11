package ui

import (
	"errors"
	"fmt"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
)

// This file is the window's part of debugging code that runs inside a disk
// drive: the target selector (Computer / Drive 8 / Drive 9), the offer to
// turn true drive emulation on, and the drive's registers.

// targetName names the debugger's target: "Computer" or "Drive 8".
func (s *state) targetName(unit int) string {
	if unit == 0 {
		return s.tr.T("dbg_target_computer")
	}
	return s.tr.TF("dbg_target_drive", map[string]any{"Unit": unit})
}

// switchDebugTarget is debug.switchTarget: Computer, Drive 8, Drive 9 (when
// it is attached), and round again.
func (s *state) switchDebugTarget() {
	d := s.ctl.Debug()
	if d == nil {
		s.status = s.tr.T("dbg_target_no_session")
		return
	}
	if !d.DriveDebug() {
		s.status = s.tr.T("dbg_target_unsupported")
		return
	}
	if !d.Status().Stopped() {
		s.status = s.tr.T("dbg_target_running")
		return
	}
	next := 8
	switch d.TargetUnit() {
	case 8:
		next = 9
	case 9:
		next = 0
	}
	s.setDebugTarget(d, next)
}

// setDebugTarget switches in the background; a missing drive 9 falls back
// to the computer, a drive without true drive emulation brings the offer.
func (s *state) setDebugTarget(d *ide.Debug, unit int) {
	s.bg(func() func() {
		ch := make(chan error, 1)
		d.SetTarget(unit, func(err error) { ch <- err })
		err := <-ch
		if errors.Is(err, debugger.ErrNoDrive) && unit == 9 {
			unit = 0
			d.SetTarget(0, func(err error) { ch <- err })
			err = <-ch
		}
		return func() { s.targetSet(d, unit, err) }
	})
}

func (s *state) targetSet(d *ide.Debug, unit int, err error) {
	switch {
	case err == nil:
		s.status = s.tr.TF("dbg_target_now", map[string]any{"Target": s.targetName(unit)})
		s.refreshDebug()
	case errors.Is(err, debugger.ErrNoTrueDrive):
		s.offerTrueDrive(d, unit)
	case errors.Is(err, debugger.ErrNoDrive):
		s.status = s.tr.TF("dbg_target_no_drive", map[string]any{"Unit": unit})
	case errors.Is(err, debugger.ErrNoDriveMonitor):
		s.status = s.tr.T("dbg_target_no_monitor")
	default:
		s.status = s.tr.TF("dbg_target_failed", map[string]any{"Err": err.Error()})
	}
}

// offerTrueDrive asks to turn true drive emulation on for this session.
func (s *state) offerTrueDrive(d *ide.Debug, unit int) {
	s.showModal(s.tr.T("dbg_tde_title"), s.tr.TF("dbg_tde_message", map[string]any{"Unit": unit}),
		modalBtn{label: s.tr.T("dbg_tde_enable"), def: true, act: func() {
			s.bg(func() func() {
				ch := make(chan error, 1)
				d.EnableTrueDrive(unit, func(err error) { ch <- err })
				if err := <-ch; err != nil {
					return func() { s.status = s.tr.TF("dbg_target_failed", map[string]any{"Err": err.Error()}) }
				}
				d.SetTarget(unit, func(err error) { ch <- err })
				err := <-ch
				return func() { s.targetSet(d, unit, err) }
			})
		}},
		modalBtn{label: s.tr.T("dbg_tde_cancel"), cancel: true})
}

// layoutRegsTitle names the CPU the registers panel shows: "Registers",
// or with drive debugging "Computer — 6510 CPU" or "Drive 8 — 1541 CPU" in
// the colour of that CPU's arrow in the editor. The toolbar switches it.
func (s *state) layoutRegsTitle(pp *dockPainter, pad int) {
	d := s.dbg
	dbg := s.ctl.Debug()
	switch {
	case d.have && d.snap.DriveUnit != 0:
		pp.cols(pad, 0, 0, s.tr.TF("dbg_regs_drive", map[string]any{"Unit": d.snap.DriveUnit}), tok().Editor.DriveArrow)
	case dbg != nil && dbg.DriveDebug():
		pp.cols(pad, 0, 0, s.tr.T("dbg_regs_computer"), tok().Accent)
	default:
		pp.cols(pad, 0, 0, s.tr.T("dbg_regs_title"), tok().Accent)
	}
}

// layoutDriveRegisters draws a drive's registers; they are read only (the
// text monitor is the drive's only way in, and the computer's register
// editing must not reach it).
func (s *state) layoutDriveRegisters(pp *dockPainter, pad int) {
	d := s.dbg
	regs, ch := d.snap.Regs, d.snap.Change
	rows := []struct {
		name, val string
		changed   bool
	}{
		{"PC", fmt.Sprintf("$%04X", regs.PC), ch.PC},
		{"A", fmt.Sprintf("$%02X  %3d", regs.A, regs.A), ch.A},
		{"X", fmt.Sprintf("$%02X  %3d", regs.X, regs.X), ch.X},
		{"Y", fmt.Sprintf("$%02X  %3d", regs.Y, regs.Y), ch.Y},
		{"SP", fmt.Sprintf("$%02X  %3d", regs.SP, regs.SP), ch.SP},
	}
	for i, rg := range rows {
		c := tok().Text
		if rg.changed {
			c = tok().Changed
		}
		pp.cols(pad, i+1, 0, rg.name, tok().TextSecondary)
		pp.cols(pad, i+1, 3, rg.val, c)
	}
	row := len(rows) + 1
	pp.cols(pad, row, 0, "P", tok().TextSecondary)
	for i, f := range flagBits {
		c := tok().TextSecondary
		set := regs.P&f.mask != 0
		if set {
			c = tok().Text
		}
		if ch.Flags&f.mask != 0 {
			c = tok().Changed
		}
		ch1 := string(f.ch)
		if !set && f.ch != '-' {
			ch1 = string(rune(f.ch + 'a' - 'A'))
		}
		pp.cols(pad, row, 3+i*2, ch1, c)
	}
	pp.cols(pad, row, 20, fmt.Sprintf("$%02X", regs.P), tok().TextSecondary)
	pp.cols(pad, row+1, 0, s.tr.T("dbg_target_drive_ro"), tok().TextSecondary)
	if st := d.snapStop(); st != nil {
		pp.cols(pad, row+2, 0, s.stopText(st), tok().TextSecondary)
	}
}
