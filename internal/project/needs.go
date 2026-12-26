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
	fold := FoldCase()
	t, ok := p.target(name, fold)
	if !ok {
		return nil, nil // the caller reports an unknown target itself
	}
	const (
		fresh = iota
		active
		done
	)
	state := map[*Target]int{}
	var order, stack []string
	var visit func(t *Target) error
	visit = func(t *Target) error {
		state[t] = active
		stack = append(stack, t.Name)
		for _, n := range t.Needs {
			ref, ok := p.target(n, fold)
			if !ok {
				return &NeedsProblem{Key: KeyNeedsUnknown, Arg: fmt.Sprintf("%q (known targets: %s)", n, p.targetNames()),
					Msg: fmt.Sprintf("target %q needs unknown target %q (known targets: %s)", t.Name, n, p.targetNames())}
			}
			switch state[ref] {
			case active:
				i := 0
				for i < len(stack) && !samePath(stack[i], ref.Name, fold) {
					i++
				}
				cyc := strings.Join(append(append([]string{}, stack[i:]...), ref.Name), " -> ")
				return &NeedsProblem{Key: KeyNeedsCycle, Arg: cyc, Msg: "targets need each other in a cycle: " + cyc}
			case fresh:
				if err := visit(ref); err != nil {
					return err
				}
				order = append(order, ref.Name)
			}
		}
		stack = stack[:len(stack)-1]
		state[t] = done
		return nil
	}
	if err := visit(t); err != nil {
		return nil, err
	}
	return order, nil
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
	for i := range p.Targets {
		if len(p.Targets[i].Needs) == 0 {
			continue
		}
		if _, err := p.NeedsOrder(p.Targets[i].Name); err != nil {
			if np, ok := err.(*NeedsProblem); ok {
				add(fmt.Sprintf("targets[%d].needs", i), np.Key, np.Arg, "%s", np.Msg)
				return // one report is enough: the rest repeats it
			}
		}
	}
}
