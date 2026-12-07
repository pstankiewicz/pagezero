package settings

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDialectImage(t *testing.T) {
	dir := t.TempDir()
	img := filepath.Join(dir, "tsb.crt")
	if err := os.WriteFile(img, []byte("C64 CARTRIDGE   "), 0o644); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(dir, "empty.crt")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	s, _, err := Parse([]byte("[dialects]\ntsb = '" + img + "'\nsimons = 'rel/x.crt'\ntsbneo = '" + empty + "'\n"))
	if err != nil {
		t.Fatal(err)
	}
	if p, err := s.DialectImage("tsb"); err != nil || p != img {
		t.Errorf("tsb: %q %v", p, err)
	}
	var de *DialectImageError
	if _, err := s.DialectImage("simons"); !errors.As(err, &de) || de.Why != DialectWhyRelative || !errors.Is(err, ErrDialectImageBad) {
		t.Errorf("relative: %v", err)
	}
	if _, err := s.DialectImage("tsbneo"); !errors.As(err, &de) || de.Why != DialectWhyEmpty {
		t.Errorf("empty: %v", err)
	}
	s.Dialects["tsb"] = dir
	if _, err := s.DialectImage("tsb"); !errors.As(err, &de) || de.Why != DialectWhyNotFile {
		t.Errorf("dir: %v", err)
	}
	s.Dialects["tsb"] = filepath.Join(dir, "missing")
	if _, err := s.DialectImage("tsb"); !errors.As(err, &de) || de.Why != DialectWhyUnreadable {
		t.Errorf("missing: %v", err)
	}
	if _, err := Default().DialectImage("simons"); !errors.Is(err, ErrDialectImageNotSet) {
		t.Errorf("not set: %v", err)
	}
	if _, _, err := Parse([]byte("[dialects]\nv2 = 'x'\n")); err == nil {
		t.Error("v2 has no image")
	}
	if DialectImageKey("simons") != "dialects.simons" {
		t.Error("key")
	}
}
