package gfxed

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"pagezero/internal/i18n"
)

// With no session the editor shows gfx_live_no_session alone; a real write
// failure keeps the gfx_live_error wrapper.
func TestLiveErrMsg(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		e := &Editor{tr: tr}
		if got := e.liveErrMsg(fmt.Errorf("x: %w", ErrLiveNoSession)); got != tr.T("gfx_live_no_session") {
			t.Errorf("%s: no session: %q", lang, got)
		}
		got := e.liveErrMsg(errors.New("boom"))
		if !strings.Contains(got, "boom") || got == tr.T("gfx_live_no_session") {
			t.Errorf("%s: failure: %q", lang, got)
		}
	}
}
