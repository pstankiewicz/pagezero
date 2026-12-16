package vicii

import (
	"context"
	"testing"

	"pagezero/internal/zpasm"
)

// assemble builds an ACME source and returns the program file and the labels.
func assemble(t testing.TB, src string) ([]byte, map[string]int) {
	t.Helper()
	r := zpasm.Assemble(zpasm.Options{Entry: "main.asm", Files: zpasm.MapSource{"main.asm": src}})
	if !r.OK() {
		t.Fatalf("assembly: %v", r.Diagnostics)
	}
	labels := map[string]int{}
	for _, l := range r.Labels {
		labels[l.Name] = int(l.Value)
	}
	return r.PRG(), labels
}

// run assembles src and runs it on a machine, recording frames
// [from, from+n).
func run(t testing.TB, v Variant, src string, from, n int) (*Machine, map[string]int) {
	t.Helper()
	prg, labels := assemble(t, src)
	m := NewMachine(Options{Variant: v, RecordFrom: from, RecordFrames: n, NoSystemIRQ: true})
	start := uint16(0)
	if a, ok := labels["start"]; ok {
		start = uint16(a)
	}
	if _, err := m.LoadPRG(prg, start); err != nil {
		t.Fatal(err)
	}
	if err := m.RunFrames(context.Background()); err != nil {
		t.Fatal(err)
	}
	return m, labels
}

// at returns the record of cycle x of line l of the first recorded frame.
func at(m *Machine, l, x int) *CycleRec {
	t := m.rec.Timing
	return &m.rec.Cycles[l*t.Cycles+x-1]
}
