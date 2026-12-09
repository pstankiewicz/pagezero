package settings

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"pagezero/internal/secret"
)

func TestRemovePasswordKeepsEveryOtherByte(t *testing.T) {
	for _, eol := range []string{"\n", "\r\n"} {
		lines := []string{
			"# my settings",
			"[ui]",
			"language = \"pl\"  # keep",
			"",
			"[editor]",
			"note = \"\"\"",
			"[ultimate]",
			"password = \"inside a string\"",
			"\"\"\"",
			"list = [",
			"  \"a\", # c",
			"  \"[ultimate]\",",
			"]",
			"",
			"# the device",
			"[ultimate]   # trailing comment",
			"host = \"192.168.1.64\"  # lan",
			"  password = 'p\\w#1'   # secret",
			"timeout_seconds = 5",
			"",
			"[trust]",
			"folders = [\"/a\"]",
			"password = \"not ours\"",
		}
		in := strings.Join(lines, eol) + eol
		var want []string
		for _, l := range lines {
			if !strings.HasPrefix(l, "  password = 'p") {
				want = append(want, l)
			}
		}
		wantStr := strings.Join(want, eol) + eol
		p := writeFile(t, in)
		if err := os.Chmod(p, 0o640); err != nil {
			t.Fatal(err)
		}
		s, _, err := Load(p)
		if err != nil {
			t.Fatal(err)
		}
		if s.Ultimate.Password != `p\w#1` {
			t.Fatalf("parsed password %q", s.Ultimate.Password)
		}
		state, err := s.ResolveUltimatePassword(p, &secret.Fake{})
		if err != nil || state != PasswordMigrated {
			t.Fatal(state, err)
		}
		got, _ := os.ReadFile(p)
		if string(got) != wantStr {
			t.Fatalf("eol %q: file changed beyond the password line:\n%q\nwant\n%q", eol, got, wantStr)
		}
		if runtime.GOOS != "windows" {
			if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o640 {
				t.Fatalf("mode %v", fi.Mode())
			}
		}
		entries, _ := os.ReadDir(filepath.Dir(p))
		if len(entries) != 1 {
			t.Fatalf("temporary file left: %v", entries)
		}
	}
}

func TestRemovePasswordTopLevelDottedAndLastLine(t *testing.T) {
	p := writeFile(t, "ultimate.host = \"10.0.0.2\"\nultimate.password = \"x\"")
	s, _, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ResolveUltimatePassword(p, &secret.Fake{}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	if string(got) != "ultimate.host = \"10.0.0.2\"\n" {
		t.Fatalf("%q", got)
	}
}

func TestRemovePasswordInlineTableLeftAlone(t *testing.T) {
	p := writeFile(t, "ultimate = { host = \"10.0.0.2\", password = \"x\" }\n")
	s, _, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	state, err := s.ResolveUltimatePassword(p, &secret.Fake{})
	if state != PasswordMigrated || err == nil {
		t.Fatal(state, err)
	}
	got, _ := os.ReadFile(p)
	if !strings.Contains(string(got), "password") {
		t.Fatal("file was changed")
	}
}
