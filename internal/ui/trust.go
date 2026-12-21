package ui

import (
	"os"
	"path/filepath"
	"time"

	"pagezero/internal/settings"
)

// Trusted folders.
//
// In a folder the user trusts, PageZero runs the compilers of the user's
// settings by itself (the 6502 panel compiles C and Prog8 as you type). The
// list is in the user's settings file only (see settings.Trust): nothing in a
// project can add to it. The window keeps a copy of the list, read when the
// window starts, when the panel is shown and when the user trusts or
// untrusts a folder, and a small cache of the answers per folder.

// maxTrustCache bounds the cached answers.
const maxTrustCache = 256

type trustState struct {
	set settings.Settings
	// known says the list was read, successfully or not: a settings file
	// that cannot be read is answered once (nothing is trusted) and not read
	// again until the next invalidation (see reloadTrust).
	known bool
	// sig is the stat of the settings file when it was read.
	sig fileSig
	// by maps a folder to the trusted entry that covers it ("" for none).
	by map[string]string
}

// reloadTrust reads the user's settings again and forgets the answers.
func (s *state) reloadTrust() {
	t := &s.trust
	t.by = nil
	t.set, t.known = settings.Settings{}, false
	t.sig = s.settingsSig()
	if s.lsp.load == nil {
		return
	}
	// A failed read leaves the list empty and is remembered all the same.
	if set, err := s.lsp.load(); err == nil {
		t.set = set
	}
	t.known = true
}

// fileSig is what a stat tells of the settings file.
type fileSig struct {
	exists bool
	mod    time.Time
	size   int64
}

// settingsSig stats the user's settings file.
func (s *state) settingsSig() fileSig {
	if s.cfg == nil {
		return fileSig{}
	}
	fi, err := os.Stat(s.cfg.SettingsPath())
	if err != nil {
		return fileSig{}
	}
	return fileSig{exists: true, mod: fi.ModTime(), size: fi.Size()}
}

// trustRecheck reads the list again when the settings file changed on disk
// since it was read (an edit by the user). The window calls it when it gets
// the focus; a running clangd follows in the next frame (lspFollowTrust).
func (s *state) trustRecheck() {
	if !s.trust.known || s.settingsSig() == s.trust.sig {
		return
	}
	if s.cfg == nil {
		s.trustChanged()
		return
	}
	// The file was edited by hand: read it off the UI thread, make it the
	// snapshot, then follow the new trust list.
	path := s.cfg.SettingsPath()
	s.trust.sig = s.settingsSig() // one reload per edit
	s.bg(func() func() {
		set, _, err := settings.Load(path)
		return func() {
			if err == nil {
				s.snapshotSet(set)
			}
			s.trustChanged()
		}
	})
}

// trustedBy returns the trusted entry that covers a folder, or "".
func (s *state) trustedBy(dir string) string {
	t := &s.trust
	if dir == "" {
		return ""
	}
	if !t.known {
		s.reloadTrust()
	}
	if by, ok := t.by[dir]; ok {
		return by
	}
	if t.by == nil || len(t.by) >= maxTrustCache {
		t.by = map[string]string{}
	}
	by := t.set.TrustedBy(dir)
	t.by[dir] = by
	return by
}

// docTrusted reports whether the folder of a document is trusted. An
// unsaved document has no folder, so it is not.
func (s *state) docTrusted(od *openDoc) bool {
	if od == nil || od.doc.Path == "" {
		return false
	}
	return s.trustedBy(filepath.Dir(od.doc.Path)) != ""
}

// trustTarget is the folder the trust commands act on: the project folder,
// else the folder the explorer shows, else the folder of the shown file.
func (s *state) trustTarget() string {
	d, _ := s.trustTargetKind()
	return d
}

// trustTargetKind is trustTarget, and whether it is the folder of the shown
// file, which changes whenever another file is shown.
func (s *state) trustTargetKind() (dir string, fromFile bool) {
	if p := s.ws.Project; p != nil && p.Root != "" {
		return p.Root, false
	}
	if r := s.exp.root; r != nil && r.path != "" {
		return r.path, false
	}
	if s.cur != nil && s.cur.doc.Path != "" {
		return filepath.Dir(s.cur.doc.Path), true
	}
	return "", false
}

// lspTrusted reports whether clangd may read the configuration files of the
// project: see lsp.Config.Trusted. fromFile says the answer is about the
// folder of the shown file (no project, no folder open in the explorer).
func (s *state) lspTrusted() (trusted, fromFile bool) {
	dir, fromFile := s.trustTargetKind()
	return s.trustedBy(dir) != "", fromFile
}

// lspTrustDebounce is how long the trust of the shown file's folder must stay
// the same before a running clangd is restarted for it.
const lspTrustDebounce = 500 * time.Millisecond

// lspFollowTrust gives the manager the trust of the folder. For a folder that
// is a fixed target the manager restarts at once; for the folder of the shown
// file it does so only when the answer differs from the manager's and has
// stayed so for lspTrustDebounce, so switching between files does not
// restart clangd.
func (s *state) lspFollowTrust() {
	l := &s.lsp
	t, fromFile := s.lspTrusted()
	switch {
	case !fromFile || t == l.mgr.Trusted():
		l.trustPend = false
		l.mgr.SetTrusted(t)
	case !l.trustPend || l.trustWant != t:
		l.trustPend, l.trustWant, l.trustSince = true, t, time.Now()
		wake := s.wake
		time.AfterFunc(lspTrustDebounce, func() {
			if wake != nil {
				wake()
			}
		})
	case time.Since(l.trustSince) >= lspTrustDebounce:
		l.trustPend = false
		l.mgr.SetTrusted(t)
	}
}

// trustFolder asks whether to trust the project folder.
func (s *state) trustFolder() {
	dir := s.trustTarget()
	if dir == "" {
		s.status = s.tr.T("status_trust_no_folder")
		return
	}
	s.reloadTrust()
	if by := s.trustedBy(dir); by != "" {
		s.status = s.tr.TF("status_trust_already", map[string]any{"Dir": by})
		return
	}
	s.showModal(s.tr.T("trust_title"), s.tr.TF("trust_message", map[string]any{"Dir": dir}),
		modalBtn{label: s.tr.T("trust_yes"), act: func() { s.applyTrust(dir, true) }, def: true},
		modalBtn{label: s.tr.T("btn_cancel"), cancel: true})
}

// askTrustToBuild is the question after a KickAssembler build was refused: a
// source of KickAssembler can load Java plugins, which run code of the
// project, so the build waits for the user to trust the folder. It starts
// the build again once the folder is trusted.
func (s *state) askTrustToBuild(trse, prog8 bool) {
	dir := s.trustTarget()
	if dir == "" || s.cfg == nil {
		if prog8 {
			s.status = s.tr.T("status_trust_prog8_refused")
		} else if trse {
			s.status = s.tr.T("status_trust_trse_refused")
		} else {
			s.status = s.tr.T("status_trust_kick_refused")
		}
		return
	}
	job := s.lastJob
	msg := s.tr.TF("trust_kick_message", map[string]any{"Dir": dir})
	if prog8 {
		msg = s.tr.TF("trust_prog8_message", map[string]any{"Dir": dir})
		s.status = s.tr.T("status_trust_prog8_refused")
	} else if trse {
		msg = s.tr.TF("trust_trse_message", map[string]any{"Dir": dir})
		s.status = s.tr.T("status_trust_trse_refused")
	} else {
		s.status = s.tr.T("status_trust_kick_refused")
	}
	s.showModal(s.tr.T("trust_title"), msg,
		modalBtn{label: s.tr.T("trust_and_build"), act: func() {
			s.applyTrust(dir, true)
			if s.trustedBy(dir) != "" {
				s.startJob(job)
			}
		}, def: true},
		modalBtn{label: s.tr.T("btn_cancel"), cancel: true})
}

// untrustFolder takes the project folder off the list. It asks nothing:
// trusting less is always safe.
func (s *state) untrustFolder() {
	dir := s.trustTarget()
	if dir == "" {
		s.status = s.tr.T("status_trust_no_folder")
		return
	}
	s.reloadTrust()
	if s.trustedBy(dir) == "" {
		s.status = s.tr.T("status_untrust_not")
		return
	}
	s.applyTrust(dir, false)
}

// applyTrust writes the choice to the settings file and applies it.
func (s *state) applyTrust(dir string, on bool) {
	if s.cfg == nil {
		s.status = s.tr.TF("error_settings", map[string]any{"Err": s.tr.T("status_no_config_dir")})
		return
	}
	var err error
	if on {
		_, err = settings.AddTrustedFolder(s.cfg.SettingsPath(), dir)
	} else {
		err = settings.RemoveTrustedFolder(s.cfg.SettingsPath(), dir)
	}
	if err != nil {
		s.status = s.tr.TF("error_settings", map[string]any{"Err": s.osErrText(err)})
		return
	}
	s.trustChanged()
	switch by := s.trustedBy(dir); {
	case on:
		s.status = s.tr.TF("status_trusted", map[string]any{"Dir": dir})
	case by != "":
		s.status = s.tr.TF("status_untrust_parent", map[string]any{"Dir": by})
	default:
		s.status = s.tr.TF("status_untrusted", map[string]any{"Dir": dir})
	}
}

// trustChanged follows a change of the list: the panel that is on screen
// builds again by the new rules (a hidden one builds nothing and does so when
// it is shown).
func (s *state) trustChanged() {
	s.reloadTrust()
	s.gitDirty()
	if root := s.scriptRoot(); s.scr.started && root != "" && (s.trustedBy(root) != "") != s.scr.trusted {
		s.scriptsReload(false) // project scripts load or go with the trust
	}
	p := &s.prev
	if p.visible && p.svc != nil {
		p.seenDoc = nil // the next frame decides again: build, or wait
	}
}
