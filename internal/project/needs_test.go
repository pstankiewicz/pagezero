package project

import (
	"strings"
	"testing"
)

func parseNeeds(t *testing.T, body string) error {
	t.Helper()
	_, err := Parse([]byte(body), t.TempDir())
	return err
}

const needsBase = "[[targets]]\nname = \"main\"\nsources = [\"m.asm\"]\n"

func TestParseNeeds(t *testing.T) {
	ok := needsBase + "needs = [\"drive\"]\n\n[[targets]]\nname = \"drive\"\nsources = [\"d.asm\"]\n"
	if err := parseNeeds(t, ok); err != nil {
		t.Fatal(err)
	}
	err := parseNeeds(t, needsBase+"needs = [\"nope\"]\n")
	if err == nil || !strings.Contains(err.Error(), `"nope"`) || !strings.Contains(err.Error(), "known targets: main") {
		t.Fatalf("unknown: %v", err)
	}
	err = parseNeeds(t, needsBase+"needs = [\"main\"]\n")
	if err == nil || !strings.Contains(err.Error(), "main -> main") {
		t.Fatalf("self: %v", err)
	}
	cyc := needsBase + "needs = [\"b\"]\n\n[[targets]]\nname = \"b\"\nneeds = [\"main\"]\nsources = [\"b.asm\"]\n"
	err = parseNeeds(t, cyc)
	if err == nil || !strings.Contains(err.Error(), "main -> b -> main") {
		t.Fatalf("cycle: %v", err)
	}
}
