// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"strings"
	"testing"
)

func TestKeyLogOffByDefaultAndBounded(t *testing.T) {
	var got []string
	keyLog.w = func(s string) { got = append(got, s) }
	keyLog.once.Do(func() {})
	keyLog.on = false
	keyLogf("x %d", 1)
	if len(got) != 0 {
		t.Fatal("logged while off")
	}
	keyLog.on, keyLog.n = true, 0
	for i := 0; i < keyLogMax+50; i++ {
		keyLogf("key %d", i)
	}
	if len(got) != keyLogMax || !strings.Contains(got[len(got)-1], "limit reached") {
		t.Fatalf("%d lines, last %q", len(got), got[len(got)-1])
	}
	keyLog.on = false
}
