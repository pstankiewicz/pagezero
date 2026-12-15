package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"pagezero/internal/gfx/convert"
)

func TestImportErrTextIsTranslated(t *testing.T) {
	h := newHarnessOpts(t, Options{Path: demoProject(t)})
	s := h.s
	for _, err := range []error{
		fmt.Errorf("%w: image: unknown format", convert.ErrFormat),
		fmt.Errorf("%w: 8000x6000", convert.ErrTooBig),
		fmt.Errorf("%w (0x0)", convert.ErrEmpty),
	} {
		got := s.importErrText(err)
		if strings.Contains(got, "convert:") || strings.Contains(got, "image:") || strings.HasPrefix(got, "gfx_import_err") {
			t.Errorf("raw text for %v: %q", err, got)
		}
	}
	if got := s.importErrText(errors.New("x")); got == "" {
		t.Error("empty")
	}
}
