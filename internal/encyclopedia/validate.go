package encyclopedia

import (
	"fmt"
	"strings"

	"pagezero/internal/m6502"
	"pagezero/internal/project"
)

// Validate checks a catalogue: every entry has both titles and summaries,
// tags, a machine and every section in both languages; IDs, links and
// related entries resolve; every code block and screenshot names a step
// that exists, and every step is shown by a code block in both languages;
// evolution rows name existing steps; step files have safe paths and a main
// source; screenshots exist. It returns every problem found.
func (c *Catalogue) Validate() []error {
	var errs []error
	bad := func(e *Entry, f string, a ...any) {
		errs = append(errs, fmt.Errorf("%s: %s", e.ID, fmt.Sprintf(f, a...)))
	}
	errs = append(errs, c.errs...)
	seen := map[string]bool{}
	for _, e := range c.entries {
		if !isID(e.ID) {
			bad(e, "bad id")
		}
		if seen[e.ID] {
			bad(e, "duplicate id")
		}
		seen[e.ID] = true
		if e.Title.EN == "" || e.Title.PL == "" {
			bad(e, "a title is missing")
		}
		if e.Summary.EN == "" || e.Summary.PL == "" {
			bad(e, "a summary is missing")
		}
		if len(e.Tags) == 0 {
			bad(e, "no tags")
		}
		if e.Machine == "" {
			bad(e, "no machine")
		}
		for _, m := range e.Mnemonics {
			if !m6502.IsMnemonic(m) {
				bad(e, "%q is not a 6502 mnemonic", m)
			}
		}
		for _, id := range e.Related {
			if c.byID[id] == nil || id == e.ID {
				bad(e, "related entry %q", id)
			}
		}
		if len(e.Steps) == 0 {
			bad(e, "no steps")
		}
		for _, sec := range Sections {
			t := e.Text[sec]
			if strings.TrimSpace(t.EN) == "" || strings.TrimSpace(t.PL) == "" {
				bad(e, "section %s is missing in a language", sec)
			}
		}
		for _, lang := range []string{"en", "pl"} {
			shown := map[string]bool{}
			texts := []string{e.Summary.In(lang)}
			for _, sec := range Sections {
				texts = append(texts, e.Text[sec].In(lang))
			}
			for _, t := range texts {
				for _, id := range Links(t) {
					if c.byID[id] == nil {
						bad(e, "link [[%s]] (%s)", id, lang)
					}
				}
				code, shots := directives(t)
				for _, ref := range code {
					s, file := ref[0], ref[1]
					st := e.Step(s)
					if st == nil {
						bad(e, "@code %s: no such step (%s)", s, lang)
					} else if _, ok := st.File(file); !ok {
						bad(e, "@code %s %s: no such file (%s)", s, file, lang)
					}
					shown[s] = true
				}
				for _, s := range shots {
					if e.Step(s) == nil {
						bad(e, "@shot %s: no such step (%s)", s, lang)
					} else if _, ok := c.Shot(e.ID, s); !ok {
						bad(e, "@shot %s: no screenshot %s", s, ShotName(e.ID, s))
					}
				}
			}
			for _, s := range e.Steps {
				if !shown[s.ID] {
					bad(e, "step %s has no code block (%s)", s.ID, lang)
				}
			}
		}
		for _, r := range e.Refs {
			for _, id := range Links(r) {
				if c.byID[id] == nil {
					bad(e, "link [[%s]] in the references", id)
				}
			}
		}
		for _, r := range e.Evolution {
			s := e.Step(r.Step)
			switch {
			case s == nil:
				bad(e, "evolution row of step %s: no such step", r.Step)
			case r.Label.EN == "" || r.Label.PL == "":
				bad(e, "evolution row of step %s: a label is missing", r.Step)
			case (r.Test == "") != (r.Cycles == 0):
				bad(e, "evolution row of step %s: test and cycles go together", r.Step)
			case r.Test == "" && r.Rate == 0:
				bad(e, "evolution row of step %s: test and cycles, or bps, are required", r.Step)
			}
			if s != nil && r.Loop > 0 {
				if _, _, ok := e.Region(r.Step, "loop"); !ok {
					bad(e, "evolution row of step %s: loop= without a loop region", r.Step)
				}
			}
			if s != nil && r.Size > 0 {
				if _, _, ok := e.Region(r.Step, "routine"); !ok {
					bad(e, "evolution row of step %s: size= without a routine region", r.Step)
				}
			}
		}
		for _, s := range e.Steps {
			if _, ok := s.File(MainFile); !ok {
				bad(e, "step %s has no %s", s.ID, MainFile)
			}
			for _, f := range s.Files {
				if err := project.CheckRelPath(f.Path); err != nil {
					bad(e, "step %s: %q: %v", s.ID, f.Path, err)
				}
			}
		}
	}
	return errs
}
