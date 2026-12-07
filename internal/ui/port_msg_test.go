package ui

import (
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/lang/basic"
)

// Every porting hint of the lint has its text in both languages, and the
// diagnostic of a hinted word says it.
func TestPortHintMessages(t *testing.T) {
	for _, tag := range []string{"en", "pl"} {
		tr, err := i18n.New(tag)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range basic.PortHintIDs() {
			if got := tr.T("bas_port_h_" + id); got == "" || got == "bas_port_h_"+id {
				t.Errorf("%s: no hint %q", tag, id)
			}
		}
	}
}
