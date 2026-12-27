package project

import (
	"fmt"
	"strings"
)

// MaxNeeds bounds the needs list of one target.
const MaxNeeds = 64

// Issue keys of the needs field; the UI translates them.
const (
	KeyNeedsUnknown = "prj_needs_unknown"
	KeyNeedsCycle   = "prj_needs_cycle"
	KeyNeedsMany    = "prj_needs_many"
)

// NeedsProblem describes a mistake in the needs of the targets: an unknown
// target name or a cycle.
type NeedsProblem struct {
	Key string // KeyNeedsUnknown or KeyNeedsCycle
	Arg string // the text the UI shows as {{.Value}}
	Msg string // English text
}

func (e *NeedsProblem) Error() string { return e.Msg }

// NeedsOrder returns the targets that the target name needs, directly or not,
// in the order they must be built: every target comes after the targets it
// needs, each target appears once, and the target itself is not in the list.
// A name that is not a target, or a cycle, is a *NeedsProblem.
func (p *Project) NeedsOrder(name string) ([]string, error) {
	w := p.newNeedsWalk()
	t, ok := p.target(name, w.fold)
	if !ok {
		return nil, nil // the caller reports an unknown target itself
	}
	if err := w.visit(t); err != nil {
		return nil, err
	}
	return w.order, nil
}

// needsWalk is one depth-first walk over the needs graph. Targets are found
// through a name map, and every target is visited once, so a walk over all
// targets is linear in targets plus needs.
type needsWalk struct {
	p     *Project
	fold  bool
	idx   map[string]*Target
	state map[*Target]int
	order []string
	stack []string
}

const (
	needsFresh = iota
	needsActive
	needsDone
)

func (p *Project) newNeedsWalk() *needsWalk {
	w := &needsWalk{p: p, fold: FoldCase(), idx: make(map[string]*Target, len(p.Targets)), state: map[*Target]int{}}
	for i := range p.Targets {
		k := w.key(p.Targets[i].Name)
		if _, dup := w.idx[k]; !dup { // the first target of a name wins, as in target()
			w.idx[k] = &p.Targets[i]
		}
	}
	return w
}

func (w *needsWalk) key(name string) string {
	if w.fold {
		return strings.ToLower(name)
	}
	return name
}

func (w *needsWalk) visit(t *Target) error {
	w.state[t] = needsActive
	w.stack = append(w.stack, t.Name)
	for _, n := range t.Needs {
		ref, ok := w.idx[w.key(n)]
		if !ok {
			names := w.p.targetNames()
			return &NeedsProblem{Key: KeyNeedsUnknown, Arg: fmt.Sprintf("%q (known targets: %s)", n, names),
				Msg: fmt.Sprintf("target %q needs unknown target %q (known targets: %s)", t.Name, n, names)}
		}
		switch w.state[ref] {
		case needsActive:
			i := 0
			for i < len(w.stack) && !samePath(w.stack[i], ref.Name, w.fold) {
				i++
			}
			cyc := strings.Join(append(append([]string{}, w.stack[i:]...), ref.Name), " -> ")
			return &NeedsProblem{Key: KeyNeedsCycle, Arg: cyc, Msg: "targets need each other in a cycle: " + cyc}
		case needsFresh:
			if err := w.visit(ref); err != nil {
				return err
			}
			w.order = append(w.order, ref.Name)
		}
	}
	w.stack = w.stack[:len(w.stack)-1]
	w.state[t] = needsDone
	return nil
}

func (p *Project) targetNames() string {
	names := make([]string, len(p.Targets))
	for i := range p.Targets {
		names[i] = p.Targets[i].Name
	}
	return strings.Join(names, ", ")
}

// checkNeeds validates the needs of every target once all targets are known.
func checkNeeds(p *Project, add addFunc) {
	for i := range p.Targets {
		t := &p.Targets[i]
		if len(t.Needs) > MaxNeeds {
			add(fmt.Sprintf("targets[%d].needs", i), KeyNeedsMany, fmt.Sprint(MaxNeeds), "too many needs (limit %d)", MaxNeeds)
			t.Needs = t.Needs[:MaxNeeds]
		}
	}
	if len(p.Targets) > 64 {
		return // the file is refused for its target count; do not spend time on its graph
	}
	w := p.newNeedsWalk()
	for i := range p.Targets {
		t := &p.Targets[i]
		if len(t.Needs) == 0 || w.state[t] != needsFresh {
			continue
		}
		w.order, w.stack = w.order[:0], w.stack[:0]
		if err := w.visit(t); err != nil {
			if np, ok := err.(*NeedsProblem); ok {
				add(fmt.Sprintf("targets[%d].needs", i), np.Key, np.Arg, "%s", np.Msg)
				return // one report is enough: the rest repeats it
			}
		}
	}
}
