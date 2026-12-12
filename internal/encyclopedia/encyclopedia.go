// Package encyclopedia is the built-in C64 encyclopedia of the Help menu:
// entries about code, tricks and mechanisms of the machine, written for
// PageZero in English and Polish. Every entry explains an idea, walks
// through runnable steps (each a small PageZero project), shows how an
// algorithm evolves with exact cycle counts, lists pitfalls and references,
// and links to related entries. docs/encyclopedia.md describes the format.
//
// The entries live in data/<id>.txt (one file per entry: a header of
// metadata, text sections and the files of every step) and are embedded
// deflated (data/<id>.txt.z, see package zdata; run go run ./tools/zdata
// after editing). Screenshots are small palettized PNGs in data/shots,
// made by tools/encshots from the entries' own code running in VICE.
//
// Nothing is read at start-up. Load parses every entry and builds the search
// index the first time the window opens; Headers reads only the metadata at
// the top of each file (for F1's "In the encyclopedia" list). Everything is
// read with hand-written, linear scanners.
package encyclopedia

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Limits on what an entry can hold; the data is embedded and tested, the
// limits keep a broken file from costing unbounded memory.
const (
	MaxEntrySize = 512 << 10
	MaxStepFiles = 16
	MaxFileSize  = 64 << 10
	MaxSteps     = 16
	maxList      = 64
)

// MainFile is the source every step has; code blocks show it.
const MainFile = "src/main.asm"

// Text is a string in both languages.
type Text struct{ EN, PL string }

// In returns the text in lang ("pl" or anything else for English); the
// English text when the Polish one is missing.
func (t Text) In(lang string) string {
	if lang == "pl" && t.PL != "" {
		return t.PL
	}
	return t.EN
}

// Range is an inclusive range of addresses ($d000-$d00f), or one address.
type Range struct{ Lo, Hi uint16 }

// Has reports whether a is in the range.
func (r Range) Has(a int) bool { return a >= int(r.Lo) && a <= int(r.Hi) }

// String formats the range as written in the data.
func (r Range) String() string {
	if r.Lo == r.Hi {
		return fmt.Sprintf("$%04x", r.Lo)
	}
	return fmt.Sprintf("$%04x-$%04x", r.Lo, r.Hi)
}

// Header is the metadata of an entry: what F1 and the list need.
type Header struct {
	ID        string
	Order     int
	Title     Text
	Summary   Text
	Tags      []string
	Machine   string
	Addresses []Range
	Mnemonics []string // lower case
	Related   []string
}

// EvoRow is one row of the evolution table: a step, its approach and the
// cycles it takes, checked by the tests against the code, or the rate it
// reaches in VICE, checked by the real-VICE tests.
type EvoRow struct {
	Step  string
	Test  string // the @test of the step's source whose run gives Cycles
	Label Text
	// Cycles is what the routine takes from its first instruction to its
	// RTS, run by package asmtest with the inputs of the test.
	Cycles int
	// Loop is the sum of the gutter's cycle column over the lines of the
	// step's "loop" region (the base cycles, without the extra cycle of a
	// taken branch or a page cross); 0 when the row does not give one.
	Loop int
	// Size is the bytes of the step's "routine" region; 0 when not given.
	Size int
	// Rate is bytes a second measured in VICE (a loader's speed, for
	// example); 0 when not given. A row has a test and cycles, a rate, or
	// both.
	Rate int
}

// File is one file of a step, with a path relative to the step's folder.
type File struct {
	Path string
	Data []byte
}

// Step is a runnable project of an entry.
type Step struct {
	ID    string // "01", "02", ...
	Files []File
}

// File returns a file of the step by its step-relative path.
func (s *Step) File(p string) ([]byte, bool) {
	for _, f := range s.Files {
		if f.Path == p {
			return f.Data, true
		}
	}
	return nil, false
}

// Sections every entry has, in both languages, in the order they are shown.
var Sections = []string{"idea", "steps", "pitfalls"}

// Entry is one article.
type Entry struct {
	Header
	Text      map[string]Text // by section name
	Evolution []EvoRow
	Refs      []string
	Steps     []Step
}

// Step finds a step by ID.
func (e *Entry) Step(id string) *Step {
	for i := range e.Steps {
		if e.Steps[i].ID == id {
			return &e.Steps[i]
		}
	}
	return nil
}

// isID reports whether s is a valid entry ID: lower case letters, digits
// and dashes.
func isID(s string) bool {
	if s == "" || len(s) > 40 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

// isStepID reports whether s is a two-digit step number.
func isStepID(s string) bool {
	return len(s) == 2 && s[0] >= '0' && s[0] <= '9' && s[1] >= '0' && s[1] <= '9'
}

// splitList splits a comma separated list, trimming each item and leaving
// out empty ones.
func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" && len(out) < maxList {
			out = append(out, p)
		}
	}
	return out
}

// ParseAddress reads $d012, d012, 0xd012 or 53266 (decimal) as an address.
func ParseAddress(s string) (int, bool) {
	s = strings.TrimSpace(strings.ToLower(s))
	base := 10
	switch {
	case strings.HasPrefix(s, "$"):
		s, base = s[1:], 16
	case strings.HasPrefix(s, "0x"):
		s, base = s[2:], 16
	}
	if s == "" || len(s) > 5 {
		return 0, false
	}
	v, err := strconv.ParseUint(s, base, 32)
	if err != nil || v > 0xffff {
		return 0, false
	}
	return int(v), true
}

// parseRange reads "$d000" or "$d000-$d00f"; both ends are hexadecimal.
func parseRange(s string) (Range, error) {
	lo, hi, two := strings.Cut(s, "-")
	if !strings.HasPrefix(strings.TrimSpace(lo), "$") {
		return Range{}, fmt.Errorf("address %q: write it as $xxxx", s)
	}
	a, ok := ParseAddress(lo)
	if !ok {
		return Range{}, fmt.Errorf("bad address %q", s)
	}
	b := a
	if two {
		if b, ok = ParseAddress(hi); !ok || !strings.HasPrefix(strings.TrimSpace(hi), "$") || b < a {
			return Range{}, fmt.Errorf("bad address range %q", s)
		}
	}
	return Range{uint16(a), uint16(b)}, nil
}

// parseHeaderLine applies one "key: value" line of the header.
func parseHeaderLine(h *Header, line string) error {
	k, v, ok := strings.Cut(line, ":")
	if !ok {
		return fmt.Errorf("header line %q has no colon", line)
	}
	k, v = strings.TrimSpace(k), strings.TrimSpace(v)
	switch k {
	case "id":
		h.ID = v
	case "order":
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("order %q", v)
		}
		h.Order = n
	case "title.en":
		h.Title.EN = v
	case "title.pl":
		h.Title.PL = v
	case "summary.en":
		h.Summary.EN = v
	case "summary.pl":
		h.Summary.PL = v
	case "tags":
		h.Tags = splitList(strings.ToLower(v))
	case "machine":
		h.Machine = v
	case "addresses":
		for _, a := range splitList(v) {
			r, err := parseRange(a)
			if err != nil {
				return err
			}
			h.Addresses = append(h.Addresses, r)
		}
	case "mnemonics":
		h.Mnemonics = splitList(strings.ToLower(v))
	case "related":
		h.Related = splitList(v)
	default:
		return fmt.Errorf("unknown header key %q", k)
	}
	return nil
}

// errStop ends a header-only read.
var errStop = errors.New("stop")

// scanHeader reads the header lines of an entry text through next, which
// returns the lines one by one (without the line break) and false at the
// end. It stops at the first section or file line.
func scanHeader(next func() (string, bool)) (Header, string, error) {
	var h Header
	for {
		line, ok := next()
		if !ok {
			return h, "", nil
		}
		line = strings.TrimRight(line, "\r")
		if strings.HasPrefix(line, "==") {
			return h, line, nil
		}
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if err := parseHeaderLine(&h, t); err != nil {
			return h, "", err
		}
	}
}

// Parse reads the text of an entry. It checks the syntax only; Validate
// checks a whole catalogue.
func Parse(text string) (*Entry, error) {
	if len(text) > MaxEntrySize {
		return nil, fmt.Errorf("entry is over %d bytes", MaxEntrySize)
	}
	rest := text
	next := func() (string, bool) {
		if rest == "" {
			return "", false
		}
		line, r, found := strings.Cut(rest, "\n")
		if !found {
			r = ""
		}
		rest = r
		return line, true
	}
	h, first, err := scanHeader(next)
	if err != nil {
		return nil, err
	}
	e := &Entry{Header: h, Text: map[string]Text{}}
	var (
		section string   // the text section being read ("idea.en"), "evolution", "refs"
		body    []string // its lines
		step    *Step    // the step a file belongs to
		file    *File    // the file being read
		fbody   strings.Builder
		evo     *EvoRow
	)
	flushSection := func() error {
		if section == "" {
			return nil
		}
		txt := strings.Trim(strings.Join(body, "\n"), "\n")
		switch section {
		case "evolution", "refs":
		default:
			name, lang, ok := strings.Cut(section, ".")
			if !ok || lang != "en" && lang != "pl" {
				return fmt.Errorf("section %q: name it <section>.en or <section>.pl", section)
			}
			known := false
			for _, s := range Sections {
				known = known || s == name
			}
			if !known {
				return fmt.Errorf("unknown section %q", section)
			}
			t := e.Text[name]
			if lang == "en" {
				t.EN = txt
			} else {
				t.PL = txt
			}
			e.Text[name] = t
		}
		section, body = "", nil
		return nil
	}
	flushFile := func() error {
		if file == nil {
			return nil
		}
		if fbody.Len() > MaxFileSize {
			return fmt.Errorf("step %s: %s is over %d bytes", step.ID, file.Path, MaxFileSize)
		}
		file.Data = []byte(fbody.String())
		step.Files = append(step.Files, *file)
		file = nil
		fbody.Reset()
		return nil
	}
	handle := func(line string) error {
		if p, ok := strings.CutPrefix(line, "=== "); ok {
			if err := flushSection(); err != nil {
				return err
			}
			if err := flushFile(); err != nil {
				return err
			}
			return startFile(e, strings.TrimSpace(p), &step, &file)
		}
		if file != nil {
			fbody.WriteString(line)
			fbody.WriteByte('\n')
			return nil
		}
		if name, ok := strings.CutPrefix(line, "== "); ok {
			if err := flushSection(); err != nil {
				return err
			}
			section = strings.TrimSpace(name)
			return nil
		}
		switch section {
		case "":
			if strings.TrimSpace(line) != "" {
				return fmt.Errorf("text outside a section: %q", clip(line))
			}
		case "evolution":
			return evoLine(e, &evo, line)
		case "refs":
			if t := strings.TrimSpace(line); t != "" {
				r, ok := strings.CutPrefix(t, "- ")
				if !ok {
					return fmt.Errorf("reference %q does not start with \"- \"", clip(t))
				}
				e.Refs = append(e.Refs, strings.TrimSpace(r))
			}
		default:
			body = append(body, line)
		}
		return nil
	}
	if first != "" {
		if err := handle(first); err != nil {
			return nil, fmt.Errorf("%s: %w", e.ID, err)
		}
	}
	for {
		line, ok := next()
		if !ok {
			break
		}
		if file == nil {
			line = strings.TrimRight(line, "\r")
		}
		if err := handle(line); err != nil {
			return nil, fmt.Errorf("%s: %w", e.ID, err)
		}
	}
	if err := flushSection(); err != nil {
		return nil, err
	}
	if err := flushFile(); err != nil {
		return nil, err
	}
	return e, nil
}

// startFile begins a file "steps/NN/path" of an entry.
func startFile(e *Entry, p string, step **Step, file **File) error {
	rest, ok := strings.CutPrefix(p, "steps/")
	if !ok {
		return fmt.Errorf("file %q is not under steps/", p)
	}
	id, rel, ok := strings.Cut(rest, "/")
	if !ok || !isStepID(id) || rel == "" {
		return fmt.Errorf("file %q: write steps/NN/path", p)
	}
	s := e.Step(id)
	if s == nil {
		if len(e.Steps) >= MaxSteps {
			return fmt.Errorf("more than %d steps", MaxSteps)
		}
		e.Steps = append(e.Steps, Step{ID: id})
		s = &e.Steps[len(e.Steps)-1]
	}
	if len(s.Files) >= MaxStepFiles {
		return fmt.Errorf("step %s has more than %d files", id, MaxStepFiles)
	}
	if _, dup := s.File(rel); dup {
		return fmt.Errorf("step %s: %s twice", id, rel)
	}
	*step, *file = s, &File{Path: rel}
	return nil
}

// evoLine reads a line of the evolution section:
//
//	evo: 02 test=squares cycles=81 loop=13 size=40
//	evo: 03 bps=1400
//	en: Table of squares
//	pl: Tablica kwadratów
func evoLine(e *Entry, cur **EvoRow, line string) error {
	t := strings.TrimSpace(line)
	if t == "" || strings.HasPrefix(t, "#") {
		return nil
	}
	if v, ok := strings.CutPrefix(t, "evo:"); ok {
		f := strings.Fields(v)
		if len(f) == 0 || !isStepID(f[0]) {
			return fmt.Errorf("evolution row %q: the step comes first", clip(t))
		}
		r := EvoRow{Step: f[0]}
		for _, kv := range f[1:] {
			k, val, ok := strings.Cut(kv, "=")
			if !ok {
				return fmt.Errorf("evolution row %q: %q is not key=value", clip(t), kv)
			}
			if k == "test" {
				r.Test = val
				continue
			}
			n, err := strconv.Atoi(val)
			if err != nil || n < 0 {
				return fmt.Errorf("evolution row %q: %s=%q", clip(t), k, val)
			}
			switch k {
			case "cycles":
				r.Cycles = n
			case "loop":
				r.Loop = n
			case "size":
				r.Size = n
			case "bps":
				r.Rate = n
			default:
				return fmt.Errorf("evolution row %q: unknown key %q", clip(t), k)
			}
		}
		e.Evolution = append(e.Evolution, r)
		*cur = &e.Evolution[len(e.Evolution)-1]
		return nil
	}
	if *cur == nil {
		return fmt.Errorf("evolution text %q before a row", clip(t))
	}
	switch {
	case strings.HasPrefix(t, "en:"):
		(*cur).Label.EN = strings.TrimSpace(t[3:])
	case strings.HasPrefix(t, "pl:"):
		(*cur).Label.PL = strings.TrimSpace(t[3:])
	default:
		return fmt.Errorf("evolution line %q", clip(t))
	}
	return nil
}

func clip(s string) string {
	if len(s) > 60 {
		return s[:60] + "..."
	}
	return s
}
