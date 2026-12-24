package ui

import (
	"errors"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
)

// This file is the window's part of debugging code that runs inside a disk
// drive: the target selector (Computer / Drive 8 / Drive 9), the offer to
// turn true drive emulation on, and the drive's registers.

// targetTip says what a debug target button does.
func (s *state) targetTip(unit int) string {
	if unit == 0 {
		return s.tr.T("dbg_target_computer_tip")
	}
	return s.tr.T("dbg_target_drive_tip")
}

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

// setDebugTarget switches in the background; a missing drive 8 goes on to
// drive 9, a missing drive 9 falls back to the computer, a drive without
// true drive emulation brings the offer.
func (s *state) setDebugTarget(d *ide.Debug, unit int) {
	s.bg(func() func() {
		ch := make(chan error, 1)
		d.SetTarget(unit, func(err error) { ch <- err })
		err := <-ch
		if errors.Is(err, debugger.ErrNoDrive) && unit == 8 {
			// A setup with only drive 9: the cycle must still reach it. With
			// no drive 9 either, the message names drive 8.
			d.SetTarget(9, func(err error) { ch <- err })
			if err9 := <-ch; !errors.Is(err9, debugger.ErrNoDrive) {
				unit, err = 9, err9
			}
		}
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
		s.status = s.tr.TF("dbg_target_failed", map[string]any{"Err": s.errText(err)})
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
					return func() { s.status = s.tr.TF("dbg_target_failed", map[string]any{"Err": s.errText(err)}) }
				}
				d.SetTarget(unit, func(err error) { ch <- err })
				err := <-ch
				return func() { s.targetSet(d, unit, err) }
			})
		}},
		modalBtn{label: s.tr.T("dbg_tde_cancel"), cancel: true})
}
