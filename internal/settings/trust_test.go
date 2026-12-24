package settings

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestTrustKey(t *testing.T) {
	for _, c := range []struct {
		in           string
		windows, fld bool
		want         string
	}{
		{`C:\Users\Me\proj\`, true, true, "c:/users/me/proj"},
		{`c:/users/me/proj`, true, true, "c:/users/me/proj"},
		{`C:\a\.\b\..\proj`, true, true, "c:/a/proj"},
		{`\\Host\Share\Proj`, true, true, "//host/share/proj"},
		{"/a/proj//x/", false, false, "/a/proj/x"},
		{"/A/Proj", false, false, "/A/Proj"},
		{"/A/Proj", false, true, "/a/proj"},
		{`/a/b\c`, false, false, `/a/b\c`}, // a backslash is a name character off Windows
	} {
		if got := trustKey(c.in, c.windows, c.fld); got != c.want {
			t.Errorf("trustKey(%q, %v, %v) = %q, want %q", c.in, c.windows, c.fld, got, c.want)
		}
	}
}

func TestBelow(t *testing.T) {
	for _, c := range []struct {
		p, dir string
		want   bool
	}{
		{"/a/proj", "/a/proj", true},
		{"/a/proj/src/x", "/a/proj", true},
		{"/a/projx", "/a/proj", false},
		{"/a/projx/y", "/a/proj", false},
		{"/a", "/a/proj", false},
		{"c:/users/me/proj/src", "c:/users/me/proj", true},
		{"c:/users/me/projx", "c:/users/me/proj", false},
	} {
		if got := below(c.p, c.dir); got != c.want {
			t.Errorf("below(%q, %q) = %v", c.p, c.dir, got)
		}
	}
}

func TestRootsAreNeverTrusted(t *testing.T) {
	for _, r := range []string{"/", "c:", "c:/", ""} {
		if matchTrust(r, "/anything") || matchTrust(r, "c:/anything") {
			t.Errorf("root %q trusts", r)
		}
		if !isRootKey(r) {
			t.Errorf("%q is a root", r)
		}
	}
}

func TestTrustedByFolderAndSubfolderNotSibling(t *testing.T) {
	base := t.TempDir()
	proj := filepath.Join(base, "proj")
	for _, d := range []string{proj, filepath.Join(proj, "src", "deep"), proj + "x"} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	c, err := CanonicalFolder(proj)
	if err != nil {
		t.Fatal(err)
	}
	s := Default()
	s.Trust.Folders = []string{c}
	if !s.Trusts(proj) || !s.Trusts(filepath.Join(proj, "src", "deep")) {
		t.Error("folder or subfolder not trusted")
	}
	if s.Trusts(proj + "x") {
		t.Error("sibling with a shared prefix is trusted")
	}
	if s.Trusts(base) {
		t.Error("parent is trusted")
	}
	if s.Trusts(filepath.Join(proj, "not", "yet")) != true {
		t.Error("a folder below a trusted one that does not exist yet is not trusted")
	}
	if got := s.TrustedBy(filepath.Join(proj, "src")); got != c {
		t.Errorf("TrustedBy = %q", got)
	}
	if Default().Trusts(proj) {
		t.Error("empty list trusts")
	}
}

func TestTrustFollowsSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need a privilege on Windows")
	}
	base := t.TempDir()
	real := filepath.Join(base, "real")
	if err := os.MkdirAll(filepath.Join(real, "p"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(base, "other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	// A link inside a trusted folder that points out of it is not trusted.
	escape := filepath.Join(real, "p", "out")
	if err := os.Symlink(other, escape); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "settings.toml")
	c, err := AddTrustedFolder(file, link) // trusted through the link: stored resolved
	if err != nil {
		t.Fatal(err)
	}
	rc, _ := CanonicalFolder(real)
	if c != rc {
		t.Errorf("stored %q, want %q", c, rc)
	}
	s, _, err := Load(file)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Trusts(real) || !s.Trusts(link) || !s.Trusts(filepath.Join(link, "p")) {
		t.Error("the folder is trusted by either name")
	}
	if s.Trusts(escape) {
		t.Error("a link that leaves the trusted folder is trusted")
	}
}

func TestAddAndRemoveTrustedFolder(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, `b "q" \x`)
	for _, d := range []string{a, b} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Skipf("odd folder name: %v", err)
		}
	}
	file := filepath.Join(dir, "cfg", "settings.toml")
	if _, err := AddTrustedFolder(file, a); err != nil {
		t.Fatal(err)
	}
	if _, err := AddTrustedFolder(file, a); err != nil { // twice: one entry
		t.Fatal(err)
	}
	if _, err := AddTrustedFolder(file, b); err != nil {
		t.Fatal(err)
	}
	s, _, err := Load(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Trust.Folders) != 2 || !s.Trusts(a) || !s.Trusts(b) {
		t.Fatalf("folders = %q", s.Trust.Folders)
	}
	if err := RemoveTrustedFolder(file, a); err != nil {
		t.Fatal(err)
	}
	s, _, _ = Load(file)
	if s.Trusts(a) || !s.Trusts(b) || len(s.Trust.Folders) != 1 {
		t.Fatalf("after remove: %q", s.Trust.Folders)
	}
	if err := RemoveTrustedFolder(file, b); err != nil {
		t.Fatal(err)
	}
	s, _, _ = Load(file)
	if len(s.Trust.Folders) != 0 {
		t.Fatalf("after remove: %q", s.Trust.Folders)
	}
}

func TestAddTrustedFolderKeepsTheFile(t *testing.T) {
	dir := t.TempDir()
	proj := filepath.Join(dir, "p")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "settings.toml")
	// A hand-written multi-line list, a comment and another table after it.
	text := "# mine\n[ui]\nlanguage = \"pl\"\n\n[trust]\nfolders = [\n  \"/old/one\", # keep ] this\n  \"/old/two\",\n]\n\n[editor]\nminimap = true\n"
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := AddTrustedFolder(file, proj); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(file)
	got := string(data)
	for _, want := range []string{"# mine\n", "language = \"pl\"", "[editor]\nminimap = true", `"/old/one"`, `"/old/two"`} {
		if !strings.Contains(got, want) {
			t.Errorf("lost %q:\n%s", want, got)
		}
	}
	s, _, err := Load(file)
	if err != nil {
		t.Fatalf("%v\n%s", err, got)
	}
	if len(s.Trust.Folders) != 3 || !s.Trusts(proj) || !s.Editor.Minimap || s.UI.Language != "pl" {
		t.Errorf("settings = %+v\n%s", s, got)
	}
}

func TestEditRefusesABrokenFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "settings.toml")
	if err := os.WriteFile(file, []byte("[ui\nbroken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := AddTrustedFolder(file, dir); err == nil {
		t.Fatal("a broken settings file was overwritten")
	}
	if data, _ := os.ReadFile(file); string(data) != "[ui\nbroken" {
		t.Errorf("file changed: %q", data)
	}
}

func TestAddTrustedFolderRefusesARoot(t *testing.T) {
	root := string(filepath.Separator)
	if v := filepath.VolumeName(os.TempDir()); v != "" {
		root = v + root
	}
	if _, err := AddTrustedFolder(filepath.Join(t.TempDir(), "s.toml"), root); err != ErrTrustRoot {
		t.Fatalf("err = %v", err)
	}
}

func TestTrustValidate(t *testing.T) {
	if _, _, err := Parse([]byte("[trust]\nfolders = [\"/a\\nb\"]\n")); err == nil {
		t.Error("a control character in a folder was accepted")
	}
	var b strings.Builder
	b.WriteString("[trust]\nfolders = [")
	for range MaxTrustedFolders + 1 {
		b.WriteString("\"/a\",")
	}
	b.WriteString("]\n")
	if _, _, err := Parse([]byte(b.String())); err == nil {
		t.Error("too many folders were accepted")
	}
}

func TestSetTableKeyReplacesAMultiLineValue(t *testing.T) {
	in := "[t]\nk = [\n \"a]\",\n \"b\"\n]\nz = 1\n"
	want := "[t]\nk = [\"c\"]\nz = 1\n"
	if got, _ := setTableKey(in, "t", "k", `["c"]`); got != want {
		t.Errorf("got %q", got)
	}
	in = "[t]\nk = \"\"\"\nx = [\n\"\"\"\nz = 1\n"
	want = "[t]\nk = 2\nz = 1\n"
	if got, _ := setTableKey(in, "t", "k", "2"); got != want {
		t.Errorf("got %q", got)
	}
}
