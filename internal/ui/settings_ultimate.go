package ui

import (
	"runtime"
	"strings"
	"unicode/utf8"

	"pagezero/internal/settings"
	"pagezero/internal/ultimate"
)

// The Ultimate rows of Settings > Real hardware. The address and the
// password are typed in the row itself (settingsEdit); the password goes
// straight to the system keychain and never to settings.toml.

// ultTimeouts are the choices of the timeout row, in seconds; 0 is the default.
var ultTimeouts = []int{0, 5, 10, 20, 30, 60, 120}

// maxEditRunes caps a typed value.
const maxEditRunes = 256

// settingsEdit is the text being typed in a row.
type settingsEdit struct {
	active bool
	kind   int
	text   string
}

// ultPwMarker stands for "a password is in the keychain" in the dialog's copy
// of Ultimate.Secret. It is never the password.
const ultPwMarker = "*"

func (s *state) ultPwStored() bool { return s.setd.set.Ultimate.Secret != "" }

// settingsLoadPassword runs on the reload goroutine: whether the keychain
// holds a password.
func (s *state) settingsLoadPassword(set *settings.Settings) (supported bool) {
	stored, supported := s.ctl.UltimatePasswordStored()
	if stored {
		set.Ultimate.Secret = ultPwMarker
	}
	return supported
}

func (s *state) settingsEditStart(kind int) {
	st := &s.setd
	if !st.loaded || s.cfg == nil {
		return
	}
	text := ""
	if kind == setUltHost {
		text = st.set.Ultimate.Host
	}
	st.edit = settingsEdit{active: true, kind: kind, text: text}
	st.armed = true
	st.note = ""
}

func (s *state) settingsEditCancel() {
	s.setd.edit = settingsEdit{}
}

// settingsEditType adds typed text to the value.
func (s *state) settingsEditType(text string) {
	e := &s.setd.edit
	for _, r := range text {
		if r < ' ' || r == 0x7f {
			continue
		}
		if utf8.RuneCountInString(e.text) >= maxEditRunes {
			break
		}
		e.text += string(r)
	}
}

func (s *state) settingsEditBackspace() {
	e := &s.setd.edit
	if e.text != "" {
		_, n := utf8.DecodeLastRuneInString(e.text)
		e.text = e.text[:len(e.text)-n]
	}
}

// settingsEditCommit saves the typed value. A bad value keeps the field open.
func (s *state) settingsEditCommit() {
	st := &s.setd
	e := st.edit
	if !e.active || s.cfg == nil {
		return
	}
	path := s.cfg.SettingsPath()
	switch e.kind {
	case setUltHost:
		host := strings.TrimSpace(e.text)
		if host != "" {
			if _, err := ultimate.ParseAddress(host); err != nil {
				st.note = s.tr.TF("settings_hw_ult_bad_address", map[string]any{"Err": s.ultimateErr(err)})
				return
			}
		}
		st.edit = settingsEdit{}
		s.settingsWrite(func(x *settings.Settings) { x.Ultimate.Host = host },
			func() error { return settings.SetUltimateHost(path, host) })
	case setUltPassword:
		pw := e.text
		if pw == "" {
			st.edit = settingsEdit{}
			return
		}
		if !st.pwSupported {
			st.edit = settingsEdit{}
			st.note = s.ultPick(s.tr.T("settings_hw_ult_pw_nostore_err"), s.tr.T("settings_hw_ult_pw_nostore_err_linux"))
			return
		}
		if len(pw) > 256 {
			st.note = s.tr.T("settings_hw_ult_pw_bad")
			return
		}
		st.edit = settingsEdit{}
		ctl := s.ctl
		s.settingsWrite(func(x *settings.Settings) { x.Ultimate.Secret = ultPwMarker },
			func() error { return ctl.SetUltimatePassword(pw) })
		st.note = s.tr.T("settings_hw_ult_pw_saved")
	}
}

// ultClearPassword removes the password from the keychain.
func (s *state) ultClearPassword() {
	st := &s.setd
	if !st.loaded || s.cfg == nil {
		return
	}
	if !s.ultPwStored() {
		st.note = s.tr.T("settings_hw_ult_clear_none")
		return
	}
	ctl := s.ctl
	s.settingsWrite(func(x *settings.Settings) { x.Ultimate.Secret = "" },
		func() error { return ctl.ClearUltimatePassword() })
	st.note = s.tr.T("settings_hw_ult_pw_cleared")
}

// ultTimeoutStep chooses the next or previous timeout.
func (s *state) ultTimeoutStep(dir int) {
	cur := s.setd.set.Ultimate.TimeoutSeconds
	i := 0
	for j, v := range ultTimeouts {
		if v == cur {
			i = j
		}
	}
	next := ultTimeouts[(i+dir+len(ultTimeouts))%len(ultTimeouts)]
	path := s.cfg.SettingsPath()
	s.hwSetting(func(x *settings.Settings) { x.Ultimate.TimeoutSeconds = next },
		func() error { return settings.SetUltimateTimeout(path, next) })
}

func (s *state) ultHostValue() string {
	st := &s.setd
	if st.edit.active && st.edit.kind == setUltHost {
		return st.edit.text + "_"
	}
	if h := st.set.Ultimate.Host; h != "" {
		return h
	}
	return s.tr.T("settings_hw_not_set")
}

func (s *state) ultPasswordValue() string {
	st := &s.setd
	if st.edit.active && st.edit.kind == setUltPassword {
		// One dot per typed character, as in any password field, while the
		// field is open; a long paste shows at most 32. Once saved, the row
		// says "stored in keychain", whatever the length was.
		return strings.Repeat("•", min(utf8.RuneCountInString(st.edit.text), 32)) + "_"
	}
	switch {
	case s.ultPwStored():
		return s.tr.T("settings_hw_ult_pw_stored")
	case st.set.Ultimate.Password != "":
		return s.tr.T("settings_hw_ult_pw_file")
	case !st.pwSupported && st.loaded:
		return s.ultPick(s.tr.T("settings_hw_ult_pw_nostore"), s.tr.T("settings_hw_ult_pw_nostore_linux"))
	}
	return s.tr.T("settings_hw_not_set")
}

func (s *state) ultTimeoutValue() string {
	n := s.setd.set.Ultimate.TimeoutSeconds
	if n == 0 {
		return s.tr.TF("settings_hw_ult_default", map[string]any{"Seconds": int(ultimate.DefaultTimeout.Seconds())})
	}
	return s.tr.TF("settings_hw_ult_seconds", map[string]any{"Seconds": n})
}

func (s *state) ultClearValue() string {
	if s.ultPwStored() {
		return s.tr.T("settings_hw_ult_clear_value")
	}
	return s.tr.T("settings_hw_ult_clear_none")
}

// ultPick returns the Linux wording of a keychain text on Linux: there the
// keychain is a Secret Service keyring that PageZero cannot use yet.
func (s *state) ultPick(general, linux string) string {
	if runtime.GOOS == "linux" {
		return linux
	}
	return general
}
