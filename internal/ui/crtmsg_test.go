package ui

import (
	"strings"
	"testing"

	buildres "pagezero/internal/build"
	"pagezero/internal/cart"
	"pagezero/internal/i18n"
	"pagezero/internal/project"
)

// Every problem of a cartridge target has a message in both languages, and
// the Polish one is not the English one.
func TestCartridgeMessagesTranslated(t *testing.T) {
	keys := []string{
		buildres.KeyCartRead, buildres.KeyCartShort,
		project.KeyCartType, project.KeyCartName, project.KeyCartNoInput, project.KeyCartInput,
		project.KeyCartChip, project.KeyCartBank, project.KeyCartAddress, project.KeyCartTarget,
		project.KeyCartFields, project.KeyCartSources, project.KeyCartMany, project.KeyCartEAPI,
	}
	for _, c := range []cart.Code{
		cart.CodeSignature, cart.CodeTruncated, cart.CodeTooBig, cart.CodeHeader, cart.CodeName,
		cart.CodeHardware, cart.CodeMode, cart.CodeChip, cart.CodeSize, cart.CodeAddress, cart.CodeBank,
		cart.CodeDuplicate, cart.CodeMissing, cart.CodeNoChips, cart.CodeTrailing, cart.CodeNoBoot,
		cart.CodeOverlap, cart.CodeOutside, cart.CodeBankCount, cart.CodeUnknownTyp, cart.CodeEAPI,
	} {
		keys = append(keys, string(c))
	}
	en, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	pl, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	se, sp := &state{tr: en}, &state{tr: pl}
	for _, k := range keys {
		e, ok := se.keyedMessage(k, "VALUE")
		if !ok || e == k {
			t.Errorf("%s: no English message", k)
		}
		p, ok := sp.keyedMessage(k, "VALUE")
		if !ok || p == k {
			t.Errorf("%s: no Polish message", k)
		}
		if e == p {
			t.Errorf("%s: same text in both languages: %q", k, e)
		}
		if strings.Contains(e, "{{") || strings.Contains(p, "{{") {
			t.Errorf("%s: unexpanded template", k)
		}
	}
}
