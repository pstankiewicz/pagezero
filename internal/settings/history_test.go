package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHistoryDefaultsAndParse(t *testing.T) {
	if h := Default().History; !h.Enabled || h.MaxVersions != 0 {
		t.Fatalf("defaults %+v", h)
	}
	s, unknown, err := Parse([]byte("[history]\nmax_days = 7\n"))
	if err != nil || len(unknown) != 0 || !s.History.Enabled || s.History.MaxDays != 7 {
		t.Fatalf("%+v %v %v", s.History, unknown, err)
	}
	s, _, err = Parse([]byte("[history]\nenabled = false\nmax_mb = 5\nmax_versions = 9\n"))
	if err != nil || s.History.Enabled || s.History.MaxMB != 5 || s.History.MaxVersions != 9 {
		t.Fatalf("%+v %v", s.History, err)
	}
}

func TestHistoryValidate(t *testing.T) {
	for _, bad := range []string{"max_versions = -1", "max_versions = 5000", "max_days = 99999", "max_mb = -3", "max_mb = 99999"} {
		if _, _, err := Parse([]byte("[history]\n" + bad + "\n")); err == nil || !strings.Contains(err.Error(), "history.") {
			t.Fatalf("%s: %v", bad, err)
		}
	}
}

func TestSetHistoryEnabled(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.toml")
	if err := os.WriteFile(p, []byte("[git]\npull = \"merge\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SetHistoryEnabled(p, false); err != nil {
		t.Fatal(err)
	}
	s, _, err := Load(p)
	if err != nil || s.History.Enabled || s.Git.Pull != "merge" {
		t.Fatalf("%+v %v", s, err)
	}
}
