package project

import (
	"fmt"
	"strings"
	"testing"
	"time"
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

// A long needs chain must not cost more than linear time: the file is refused
// for its target count, and the graph walk itself is one DFS with a name map.
func TestNeedsScalesLinearly(t *testing.T) {
	const n = 20000
	p := &Project{Targets: make([]Target, n)}
	for i := range p.Targets {
		p.Targets[i].Name = fmt.Sprintf("t%d", i)
		if i+1 < n {
			p.Targets[i].Needs = []string{fmt.Sprintf("t%d", i+1)}
		}
	}
	start := time.Now()
	order, err := p.NeedsOrder("t0")
	if err != nil || len(order) != n-1 || order[0] != fmt.Sprintf("t%d", n-1) {
		t.Fatalf("order len %d err %v", len(order), err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("NeedsOrder of %d targets took %v", n, d)
	}

	var b strings.Builder
	for i := 0; i < 3000; i++ {
		fmt.Fprintf(&b, "[[targets]]\nname = \"t%d\"\nsources = [\"m.asm\"]\n", i)
		if i+1 < 3000 {
			fmt.Fprintf(&b, "needs = [\"t%d\"]\n", i+1)
		}
		b.WriteString("\n")
	}
	start = time.Now()
	err = parseNeeds(t, b.String())
	if err == nil || !strings.Contains(err.Error(), "too many targets") {
		t.Fatalf("want target limit error, got %v", err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("Parse of 3000 chained targets took %v", d)
	}
}
