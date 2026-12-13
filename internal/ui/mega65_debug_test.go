package ui

import (
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/project"
	"pagezero/internal/xmega65"
)

// Every MEGA65 debug start on Windows shows the network warning with
// Continue and Cancel (Cancel the default); Continue starts the job with
// the user's consent. Nowhere else is it shown.
func TestMEGA65NetworkWarning(t *testing.T) {
	old := mega65GOOS
	defer func() { mega65GOOS = old }()
	for _, tag := range []string{"en", "pl"} {
		tr, err := i18n.New(tag)
		if err != nil {
			t.Fatal(err)
		}
		m65 := &project.Project{Machine: "mega65"}
		c64 := &project.Project{Machine: "c64"}
		for _, c := range []struct {
			goos string
			proj *project.Project
			kind jobKind
			want bool
		}{
			{"windows", m65, jobDebug, true},
			{"windows", m65, jobRun, false},
			{"windows", c64, jobDebug, false},
			{"darwin", m65, jobDebug, false},
			{"linux", m65, jobDebug, false},
		} {
			mega65GOOS = c.goos
			s := newState(Options{Tr: tr}, func() {})
			s.ws.Project = c.proj
			ran := 0
			if got := s.mega65NetWarning(c.kind, func() { ran++ }); got != c.want || (s.modal != nil) != c.want {
				t.Fatalf("%s %s %s kind %d: shown %v", tag, c.goos, c.proj.Machine, c.kind, got)
			}
			if !c.want {
				continue
			}
			m := s.modal
			if len(m.btns) != 2 || !m.btns[1].cancel || !m.btns[1].def || m.btns[0].def {
				t.Fatalf("buttons %+v", m.btns)
			}
			for _, txt := range []string{m.title, m.msg, m.btns[0].label} {
				if txt == "" || strings.HasPrefix(txt, "mega65_") {
					t.Fatalf("%s: untranslated %q", tag, txt)
				}
			}
			if tag == "en" && (!strings.Contains(m.msg, "local network") || !strings.Contains(m.msg, "Windows Firewall")) {
				t.Fatalf("message %q", m.msg)
			}
			if tag == "pl" && !strings.Contains(m.msg, "sieci lokalnej") {
				t.Fatalf("message %q", m.msg)
			}
			s.cancelModal()
			if ran != 0 || s.modal != nil {
				t.Fatal("Cancel ran the job")
			}
			s.mega65NetWarning(c.kind, func() { ran++ })
			s.answerModal(0)
			if ran != 1 {
				t.Fatal("Continue did not run the job")
			}
		}
	}
}

// The MEGA65 debugger's breakpoint refusals are translated.
func TestMEGA65PointErrors(t *testing.T) {
	for _, tag := range []string{"en", "pl"} {
		tr, err := i18n.New(tag)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		for _, e := range []error{xmega65.ErrOneBreakpoint, xmega65.ErrManyAddrs, xmega65.ErrNoConditions, xmega65.ErrNoLogpoints} {
			msg := e.Error()
			got := s.pointErrText(msg)
			if got == "" || strings.HasPrefix(got, "dbg_m65_") || (tag == "pl" && got == msg) {
				t.Errorf("%s %q: %q", tag, msg, got)
			}
		}
		if s.pointErrText("other") != "other" {
			t.Error("other errors are kept")
		}
	}
}

// Continue is remembered until the IDE ends: the warning is not shown again.
func TestMEGA65NetworkWarningOncePerRun(t *testing.T) {
	old := mega65GOOS
	defer func() { mega65GOOS = old }()
	mega65GOOS = "windows"
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	s := newState(Options{Tr: tr}, func() {})
	s.ws.Project = &project.Project{Machine: "mega65"}
	ran := 0
	if !s.mega65NetWarning(jobDebug, func() { ran++ }) {
		t.Fatal("no warning at the first start")
	}
	s.modal.btns[1].act = nil
	s.modal.btns[0].act() // Continue
	if ran != 1 {
		t.Fatal("Continue did not run the job")
	}
	s.modal = nil
	if s.mega65NetWarning(jobDebug, func() {}) {
		t.Fatal("the warning came again")
	}
}
