package settings

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"pagezero/internal/secret"
)

func writeFile(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "settings.toml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestResolveMigrates(t *testing.T) {
	p := writeFile(t, "[ui]\nlanguage = \"pl\"\n[ultimate]\nhost = \"192.168.1.64\"\npassword = \"hunter2\"\n")
	s, _, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	st := &secret.Fake{}
	state, err := s.ResolveUltimatePassword(p, st)
	if err != nil || state != PasswordMigrated {
		t.Fatal(state, err)
	}
	if got := s.Ultimate.Config().Password; got != "hunter2" {
		t.Fatalf("config password %q", got)
	}
	if v, _ := st.Get(secret.Service, secret.AccountUltimate); v != "hunter2" {
		t.Fatalf("store has %q", v)
	}
	raw, _ := os.ReadFile(p)
	if strings.Contains(string(raw), "hunter2") {
		t.Fatalf("password still in the file:\n%s", raw)
	}
	// The rest of the file is kept.
	disk, _, err := Load(p)
	if err != nil || disk.UI.Language != "pl" || disk.Ultimate.Host != "192.168.1.64" || disk.Ultimate.Password != "" {
		t.Fatalf("disk %+v, %v", disk, err)
	}
	// Saving the resolved settings does not bring the password back.
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	raw, _ = os.ReadFile(p)
	if strings.Contains(string(raw), "hunter2") {
		t.Fatalf("Save wrote the password:\n%s", raw)
	}
	// The next load reads it from the store.
	s2, _, _ := Load(p)
	state, err = s2.ResolveUltimatePassword(p, st)
	if err != nil || state != PasswordInStore || s2.Ultimate.Config().Password != "hunter2" {
		t.Fatal(state, err, s2.Ultimate.Config())
	}
}

func TestResolveChangePassword(t *testing.T) {
	p := writeFile(t, "[ultimate]\nhost = \"192.168.1.64\"\npassword = \"new\"\n")
	st := &secret.Fake{}
	_ = st.Set(secret.Service, secret.AccountUltimate, "old")
	s, _, _ := Load(p)
	if state, err := s.ResolveUltimatePassword(p, st); err != nil || state != PasswordMigrated {
		t.Fatal(state, err)
	}
	if v, _ := st.Get(secret.Service, secret.AccountUltimate); v != "new" || s.Ultimate.Config().Password != "new" {
		t.Fatalf("store %q", v)
	}
}

func TestResolveNoStore(t *testing.T) {
	p := writeFile(t, "[ultimate]\npassword = \"pw\"\n")
	for _, st := range []secret.Store{nil, secret.Unsupported()} {
		s, _, _ := Load(p)
		state, err := s.ResolveUltimatePassword(p, st)
		if err != nil || state != PasswordInFile || s.Ultimate.Config().Password != "pw" {
			t.Fatal(state, err)
		}
		raw, _ := os.ReadFile(p)
		if !strings.Contains(string(raw), "pw") {
			t.Fatal("the file was changed")
		}
	}
	s, _, _ := Parse([]byte(""))
	if state, err := s.ResolveUltimatePassword("", nil); err != nil || state != PasswordNone {
		t.Fatal(state, err)
	}
}

func TestResolveStoreFails(t *testing.T) {
	p := writeFile(t, "[ultimate]\npassword = \"topsecret\"\n")
	st := &secret.Fake{Err: errors.New("boom")}
	s, _, _ := Load(p)
	state, err := s.ResolveUltimatePassword(p, st)
	if err == nil || state != PasswordInFile || s.Ultimate.Config().Password != "topsecret" {
		t.Fatal(state, err)
	}
	if strings.Contains(err.Error(), "topsecret") {
		t.Fatal("the error has the password")
	}
	raw, _ := os.ReadFile(p)
	if !strings.Contains(string(raw), "topsecret") {
		t.Fatal("the password was removed although it was not stored")
	}
	// Reading with a failing store is an error, not a silent empty password.
	s, _, _ = Parse([]byte(""))
	if _, err := s.ResolveUltimatePassword(p, st); err == nil {
		t.Fatal("no error")
	}
}

func TestResolveFromStore(t *testing.T) {
	st := &secret.Fake{}
	_ = st.Set(secret.Service, secret.AccountUltimate, "kc")
	s, _, _ := Parse([]byte("[ultimate]\nhost = \"10.0.0.2\"\n"))
	state, err := s.ResolveUltimatePassword("", st)
	if err != nil || state != PasswordInStore || s.Ultimate.Config().Password != "kc" {
		t.Fatal(state, err)
	}
	empty := &secret.Fake{}
	s, _, _ = Parse([]byte(""))
	if state, err := s.ResolveUltimatePassword("", empty); err != nil || state != PasswordNone {
		t.Fatal(state, err)
	}
}

func TestPasswordFileSetAndRemove(t *testing.T) {
	p := writeFile(t, "# mine\n[ultimate]\nhost = \"192.168.1.64\"\n")
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SetUltimatePasswordFile(p, "hunter2"); err != nil {
		t.Fatal(err)
	}
	s, _, err := Load(p)
	if err != nil || s.Ultimate.Password != "hunter2" || s.Ultimate.Host != "192.168.1.64" {
		t.Fatalf("after set: %+v %v", s.Ultimate, err)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm()&0o077 != 0 && runtime.GOOS != "windows" {
		t.Errorf("mode %v", fi.Mode())
	}
	if err := RemoveUltimatePasswordFile(p); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(p)
	if strings.Contains(string(raw), "hunter2") || !strings.Contains(string(raw), "# mine") {
		t.Errorf("after remove:\n%s", raw)
	}
	if err := SetUltimatePasswordFile(p, "a\nb"); err == nil {
		t.Error("a password with a newline was accepted")
	}
}
