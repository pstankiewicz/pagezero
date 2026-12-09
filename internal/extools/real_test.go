package extools

import (
	"context"
	"os"
	"testing"
)

// TestRealDownloads downloads every small direct recipe (under 10 MB) of
// the table through Install, to check that the pinned addresses still
// answer and still match their SHA-256. It uses the network, so it runs only
// with PAGEZERO_EXTOOLS_NET=1; nothing is installed outside a temporary
// folder.
func TestRealDownloads(t *testing.T) {
	if os.Getenv("PAGEZERO_EXTOOLS_NET") != "1" {
		t.Skip("set PAGEZERO_EXTOOLS_NET=1 to download the pinned releases")
	}
	client := NewClient(nil)
	done := map[string]bool{}
	for _, tl := range All() {
		for _, r := range tl.Recipes {
			if r.Method != Download || r.Size > 10<<20 || done[r.URL] {
				continue
			}
			done[r.URL] = true
			var log Log
			p, err := Install(context.Background(), client, r, t.TempDir(), &log)
			if err != nil {
				t.Errorf("%s %s: %v\n%s", tl.ID, r.URL, err, log.Text())
				continue
			}
			t.Logf("%s: %s", tl.ID, p)
		}
	}
}
