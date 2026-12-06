package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/hvsc"
	"pagezero/internal/i18n"
	"pagezero/internal/sid"
	"pagezero/internal/sidplay"
)

// Every error the SID panel can show has a text in both languages, and none
// of them is the English text of the error or a bare message ID.
func TestSIDErrorTextsAreTranslated(t *testing.T) {
	errs := []error{
		fmt.Errorf("%w: A.sid is larger than 5 bytes", sidplay.ErrTooLarge),
		sidplay.ErrNoTune,
		fmt.Errorf("%w: no device", sidplay.ErrOutput),
		&os.PathError{Op: "open", Path: filepath.Join("x", "A.sid"), Err: os.ErrNotExist},
		&os.PathError{Op: "open", Path: filepath.Join("x", "A.sid"), Err: os.ErrPermission},
		sid.ErrNotSID, sid.ErrPosition, sid.ErrBadLoop, sid.ErrNoSong,
		fmt.Errorf("%w: x", sid.ErrMalformed),
	}
	hverrs := []error{
		hvsc.ErrNoFolder, fmt.Errorf("%w: /x", hvsc.ErrNotFolder),
		fmt.Errorf("%w: %q", hvsc.ErrBadPath, "../x"),
		&os.PathError{Op: "stat", Path: "/x", Err: os.ErrNotExist},
		&os.PathError{Op: "open", Path: "/x", Err: os.ErrPermission},
		context.Canceled,
	}
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		check := func(what string, err error, got string) {
			if got == "" || got == err.Error() || strings.HasPrefix(got, "sid_") || strings.Contains(got, "<no value>") {
				t.Errorf("%s %s %v: text %q", lang, what, err, got)
			}
		}
		for _, e := range errs {
			check("sid", e, s.sidErrorText(e))
		}
		for _, e := range hverrs {
			check("hvsc", e, s.hvscErrorText(e))
		}
	}
	tr, _ := i18n.New("pl")
	s := &state{tr: tr}
	got := s.sidErrorText(&os.PathError{Op: "open", Path: filepath.Join("x", "A.sid"), Err: os.ErrNotExist})
	if !strings.Contains(got, "A.sid") || !strings.Contains(got, "Nie znaleziono") {
		t.Errorf("not found text %q", got)
	}
}
