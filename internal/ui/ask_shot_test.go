package ui

import (
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// TestAskQueueScreenshots renders the question strip with a waiting question.
// It runs only with PZ_SHOTS=<dir>.
func TestAskQueueScreenshots(t *testing.T) {
	dir := showcaseDir(t)
	for _, lang := range []string{"en", "pl"} {
		r := newDebugRig(t)
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		r.s.tr = tr
		r.s.askApplyRefused(ide.ReloadInfo{Reason: ide.ReloadWritable, At: 0x0820})
		r.s.askApplyRefused(ide.ReloadInfo{Reason: ide.ReloadPC, At: 0x0830})
		r.frame()
		r.frame()
		r.shot(t, dir, "ask-queue-"+lang+".png")
	}
}
