package settings

import (
	"path/filepath"
	"testing"
)

func TestAutoNumberSettings(t *testing.T) {
	d := Default()
	if !d.Editor.AutoNumber || d.Editor.AutoStep() != 10 {
		t.Fatalf("defaults: %+v", d.Editor)
	}
	for step, want := range map[int]int{0: 10, 1: 1, 1000: 1000} {
		if got := (Editor{AutoNumberStep: step}).AutoStep(); got != want {
			t.Errorf("step %d: %d, want %d", step, got, want)
		}
		if err := (Settings{Editor: Editor{AutoNumberStep: step}}).Validate(); err != nil {
			t.Errorf("step %d: %v", step, err)
		}
	}
	for _, step := range []int{-1, 1001} {
		if err := (Settings{Editor: Editor{AutoNumberStep: step}}).Validate(); err == nil {
			t.Errorf("step %d accepted", step)
		}
	}
	path := filepath.Join(t.TempDir(), "settings.toml")
	if err := SetEditorAutoNumber(path, false); err != nil {
		t.Fatal(err)
	}
	s, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.Editor.AutoNumber {
		t.Error("auto_number = false was not read")
	}
}
