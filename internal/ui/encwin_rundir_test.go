package ui

import (
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/i18n"
)

// R65E-P4: the folder of a Run step that is still building or starting is
// not removed when the Encyclopedia closes or the next step runs; it goes
// when the run has ended, and at exit.
func TestEncyclopediaRunDirWaitsForTheRun(t *testing.T) {
	tr, _ := i18n.New("en")
	s := newState(Options{Tr: tr}, func() {})
	busy := true
	encRunActiveHook = func() bool { return busy }
	defer func() { encRunActiveHook = nil }()
	mk := func() string {
		d, err := os.MkdirTemp(t.TempDir(), "enc-")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "main.prg"), []byte{1, 8}, 0o600); err != nil {
			t.Fatal(err)
		}
		return d
	}
	exists := func(d string) bool { _, err := os.Stat(d); return err == nil }

	first := mk()
	s.enc.runDir = first
	s.enc.open = true
	s.closeEncyclopedia()
	if !exists(first) {
		t.Fatal("the folder of a run that is still building was removed on close")
	}
	second := mk()
	s.encAdoptRunDir(second) // the next Run step
	s.poll()
	if !exists(first) || !exists(second) {
		t.Fatal("a folder was removed while the run is under way")
	}
	busy = false
	s.poll()
	if exists(first) {
		t.Error("the old folder was not removed after the run ended")
	}
	if !exists(second) {
		t.Error("the folder of the current step was removed")
	}
	busy = true
	s.cleanEncRunDir() // exit: everything goes
	if exists(second) {
		t.Error("the folder was kept at exit")
	}
}
