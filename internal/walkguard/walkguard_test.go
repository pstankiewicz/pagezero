package walkguard

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRefused(t *testing.T) {
	cases := []struct {
		root, home string
		want       bool
	}{
		{"/Users/void", "/Users/void", true},
		{"/users/void", "/Users/void", true}, // session.json lower-cased it
		{"/Users/void/", "/Users/void", true},
		{"/Users", "/Users/void", true},
		{"/", "/Users/void", true},
		{"/Users/void/proj", "/Users/void", false},
		{"/Users/void2", "/Users/void", false},
		{"", "/Users/void", true},
		{`C:\`, `C:\Users\me`, true},
		{`C:\Users`, `C:\Users\me`, true},
		{`c:\users\ME`, `C:\Users\me`, true},
		{`D:\`, `C:\Users\me`, true},
		{`C:\Users\me\proj`, `C:\Users\me`, false},
		{`C:\work`, `C:\Users\me`, false},
		{"/home/me", "/home/me", true},
		{"/home", "/home/me", true},
		{"/home/me/src", "/home/me", false},
	}
	for _, c := range cases {
		if got := refused(norm(c.root, true), norm(c.home, true)); got != c.want {
			t.Errorf("refused(%q, %q) = %v, want %v", c.root, c.home, got, c.want)
		}
	}
}

func TestSkip(t *testing.T) {
	home := norm("/Users/void", true)
	cases := []struct {
		root, dir string
		want      bool
	}{
		{"/Users/void/proj", "/Users/void/Library", true},
		{"/Users/void/proj", "/Users/void/Music", true},
		{"/Users/void/proj", "/Users/void/Pictures", true},
		{"/Users/void/proj", "/Users/void/Movies", true},
		{"/Users/void/proj", "/Users/void/Desktop", true},
		{"/Users/void/proj", "/Users/void/Documents", true},
		{"/Users/void/proj", "/Users/void/Downloads", true},
		{"/Users/void/proj", "/Users/void/Applications", true},
		{"/Users/void/proj", "/Users/void/Library/Mobile Documents", true},
		{"/Users/void/proj", "/Users/void/proj/src", false},
		{"/Users/void/Documents/proj", "/Users/void/Documents", false}, // root inside it
		{"/Users/void/Documents", "/Users/void/Documents", false},
		{"/Users/other", "/Users/other/Library", true}, // another account
		{"/Users/other", "/Users/other/Pictures", true},
		{"/Users/other", "/Users/other/src", false},
		{"/Users/other/Music/x", "/Users/other/Music", false},
		{"/Users/void/proj", "/Volumes", true},
		{"/Volumes/disk/proj", "/Volumes", false},
		{"/Users/void/proj", "/Users/void/projects", false},
	}
	for _, c := range cases {
		if got := skip(norm(c.root, true), norm(c.dir, true), home, true); got != c.want {
			t.Errorf("skip(%q, %q) = %v, want %v", c.root, c.dir, got, c.want)
		}
	}
	if skip("/home/me/p", "/home/me/documents", "/home/me", false) {
		t.Error("only macOS skips the protected folders")
	}
}

func TestRefusedUsesHome(t *testing.T) {
	h, err := os.UserHomeDir()
	if err != nil || h == "" {
		t.Skip("no home")
	}
	if !Refused(h) {
		t.Errorf("home %q is not refused", h)
	}
	if !Refused(filepath.Dir(h)) {
		t.Errorf("parent of home is not refused")
	}
	if sub := filepath.Join(h, "proj"); Refused(sub) {
		t.Errorf("%q is refused", sub)
	}
	if !Refused(string(filepath.Separator)) {
		t.Error("root is not refused")
	}
	if runtime.GOOS == "darwin" && !Skip(filepath.Join(h, "proj"), filepath.Join(h, "Music")) {
		t.Error("Music is not skipped")
	}
}
