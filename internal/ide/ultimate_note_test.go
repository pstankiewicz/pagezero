package ide

import (
	"testing"

	"pagezero/internal/secret"
	"pagezero/internal/settings"
)

func TestPlainPasswordNoteOncePerSession(t *testing.T) {
	r, _ := ultRig(t)
	r.ctl.deps.Secrets = secret.Unsupported()
	r.startUltimate()
	if st := r.wait("first", idle); st.Kind != KindSent || st.Password != settings.PasswordInFile {
		t.Fatalf("status %+v", st)
	}
	r.startUltimate()
	st := r.wait("second", func(s Status) bool { return !s.Busy && s.Kind == KindSent && s.Password == settings.PasswordNone })
	if st.PasswordWarn {
		t.Fatalf("status %+v", st)
	}
}
