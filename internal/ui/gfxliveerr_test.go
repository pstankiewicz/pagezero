package ui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// The live-edit errors of the graphics editors are sentences in the UI's
// language, never raw Go text (audit 65B, R65B-P1).
func TestGfxLiveWriteErrIsASentence(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		if got := s.liveWriteErr(ide.ErrNoSession).Error(); got != tr.T("gfx_live_no_session") {
			t.Errorf("%s: no session: %q", lang, got)
		}
		deadline := fmt.Errorf("write $2000: binmon: command 0x02: %w", context.DeadlineExceeded)
		for _, e := range []error{deadline, fmt.Errorf("ide: no emulator is running: %w", ide.ErrNoSession)} {
			got := s.liveWriteErr(e).Error()
			if strings.Contains(got, "binmon:") || strings.Contains(got, "ide:") || strings.Contains(got, "deadline") {
				t.Errorf("%s: raw text %q", lang, got)
			}
		}
	}
}
