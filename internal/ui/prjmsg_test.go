package ui

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/project"
)

// Every problem of the project file, of paths, disks and builds has a message
// in both languages, distinct from each other.
func TestProjectMessagesTranslated(t *testing.T) {
	en, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	pl, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	se, sp := &state{tr: en}, &state{tr: pl}
	check := func(what, key, arg string) {
		t.Helper()
		e, ok := se.keyedMessage(key, arg)
		if !ok || e == key {
			t.Errorf("%s: %s has no English message", what, key)
			return
		}
		p, ok := sp.keyedMessage(key, arg)
		if !ok || p == key || p == e {
			t.Errorf("%s: %s: Polish %q, English %q", what, key, p, e)
		}
		if strings.Contains(e, "{{") || strings.Contains(p, "{{") {
			t.Errorf("%s: %s: unexpanded template", what, key)
		}
	}
	for _, k := range prjKeys {
		check("table", k, "VALUE")
	}
	// The issues of every bad project of the project package's corpus carry a key.
	files, err := filepath.Glob(filepath.Join("..", "project", "testdata", "errors", "*.toml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no corpus: %v", err)
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		_, err = project.Parse(data, t.TempDir())
		var ve *project.ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("%s: %v", f, err)
		}
		for _, is := range ve.Issues {
			if is.Key == "" {
				t.Errorf("%s: the issue %q has no message ID", filepath.Base(f), is)
				continue
			}
			check(filepath.Base(f), is.Key, is.Arg)
		}
	}
}

// The tracker, exporter and packer messages name the section of the Settings
// file, not "the settings".
func TestToolMessagesNameTheSettingsFileSection(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"bld_pack_bad_program", "music_tracker_not_set", "music_exporter_not_set", "music_no_export_args"} {
			got := tr.TF(k, map[string]any{"Value": "p", "Name": "N", "ID": "goattracker"})
			if !strings.Contains(got, "[packers.") && !strings.Contains(got, "[trackers.") || !strings.Contains(got, "settings.toml") {
				t.Errorf("%s %s: %q", lang, k, got)
			}
		}
	}
}

// A broken pagezero.toml says where the mistake is, in the UI's language, and
// never shows the English text of the TOML library.
func TestSyntaxIssueNamesLineAndColumn(t *testing.T) {
	_, err := project.Parse([]byte("name = \"x\"\nmachine = = 3\n"), t.TempDir())
	var ve *project.ValidationError
	if !errors.As(err, &ve) || len(ve.Issues) != 1 {
		t.Fatalf("err %v", err)
	}
	is := ve.Issues[0]
	pl, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	s := &state{tr: pl}
	got, ok := s.keyedMessage(is.Key, is.Arg)
	want := fmt.Sprintf("linii %d, kolumnie %d", is.Line, is.Col)
	if !ok || !strings.Contains(got, want) || is.Line != 2 || strings.Contains(got, "expected") {
		t.Fatalf("got %q, want it to contain %q (line %d col %d)", got, want, is.Line, is.Col)
	}
}

func TestTomlFailedOffersToOpenTheFile(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	s.tomlFailed("could not change", errors.New("other"))
	acts := toastActLabels(s, "toml-edit")
	if len(acts) != 1 || acts[0].label != s.tr.T("toml_open_action") {
		t.Fatalf("acts %+v", acts)
	}
	acts[0].act()
	if od := s.tomlDoc(); od == nil {
		t.Fatal("pagezero.toml was not opened")
	}
}

func TestBrokenProjectToastOpensPagezeroToml(t *testing.T) {
	root := writeProject(t, map[string]string{"pagezero.toml": "name = \"demo\"\n[[targets\nx = 1\n", "main.asm": "nop\n"})
	h := newHarnessOpts(t, Options{Path: root})
	h.waitFor("problems", func() bool { return h.s.probs.Len() > 0 })
	acts := toastActLabels(h.s, "toml-edit")
	if len(acts) == 0 {
		t.Fatal("no Open pagezero.toml action on the load failure")
	}
	acts[0].act()
	if h.s.docByPath(filepath.Join(root, "pagezero.toml")) == nil {
		t.Fatal("pagezero.toml was not opened")
	}
}

func TestUnreadableProjectToastHasNoOpenAction(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	s.applyWorkspace(ide.Workspace{Root: root, Err: fs.ErrPermission})
	if acts := toastActLabels(s, "toml-edit"); len(acts) != 0 {
		t.Fatalf("an unreadable folder offers %+v", acts)
	}
}
