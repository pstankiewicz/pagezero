// Package routines is the library of game routines of Help > Game Routines:
// ready, commented 6502 routines (joystick, mouse, keyboard, sprites,
// collisions, raster IRQ, scrolling, text, random numbers, score) that the
// user inserts at the cursor or adds to the project as files.
//
// Each routine is one embedded text (data/<id>.txt, stored deflated like the
// other embedded text, see package zdata; run go run ./tools/zdata after
// editing). Its source is written once, in the syntax of 64tass and of the
// built-in assembler; the ACME and KickAssembler texts are made from it by a
// small line converter (convert.go), so the three cannot drift apart. Every
// routine has a 6502 unit test (the format of package asmtest) and help
// pages in English and Polish; the cycle counts in the help are checked
// against the tests by the tests of this package.
//
// File format: a header of "key: value" lines (lines starting with # are
// comments), then sections that start with "== name":
//
//	== help.en, == help.pl      prose; paragraphs are separated by blank lines
//	== routine <label>          one entry point: in.en, in.pl, out.en, out.pl,
//	                            clobbers and any number of cycles lines
//	                            "cycles: N | test name | label en | label pl"
//	== code                     the source (the placeholder @ZP@ is the zero
//	                            page base)
//	== test                     the source of the test file after its include:
//	                            helper code and "; @test" lines
package routines

import (
	"embed"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"pagezero/internal/zdata"
)

//go:embed data/*.z
var dataFS embed.FS

// Limits on what the data can hold (a test keeps the data inside them).
const (
	MaxText = 24 << 10 // one routine file, inflated
	// ZPPlaceholder is replaced by the zero page base in the source.
	ZPPlaceholder = "@ZP@"
	// TestOrigin is where the test file puts the routine.
	TestOrigin = 0xC000
)

// CycleRow is one measured case of a routine: the number is the cycles of
// the unit test named Test.
type CycleRow struct {
	N       int
	Test    string
	LabelEN string
	LabelPL string
}

// Label returns the description of the case in lang.
func (c CycleRow) Label(lang string) string {
	if lang == "pl" && c.LabelPL != "" {
		return c.LabelPL
	}
	return c.LabelEN
}

// Func is an entry point of a routine.
type Func struct {
	Label    string
	Clobbers string
	InEN     string
	InPL     string
	OutEN    string
	OutPL    string
	Cycles   []CycleRow
	// Template marks a routine that is a starting point for the user's own
	// code (an interrupt handler): its cost is the user's, so it has no cycles.
	Template bool
}

// In returns what the routine takes, in lang.
func (f Func) In(lang string) string { return pick(lang, f.InEN, f.InPL) }

// Out returns what the routine gives, in lang.
func (f Func) Out(lang string) string { return pick(lang, f.OutEN, f.OutPL) }

// Routine is one entry of the library.
type Routine struct {
	ID        string
	Order     int
	TitleEN   string
	TitlePL   string
	SummaryEN string
	SummaryPL string
	Tags      []string
	// ZPSize is the number of zero page bytes the routine uses and ZPDefault
	// the address it uses unless the user picks another one.
	ZPSize    int
	ZPDefault int
	ZPNoteEN  string
	ZPNotePL  string
	HelpEN    string
	HelpPL    string
	Funcs     []Func
	// Code and Test are the masters (64tass syntax, with @ZP@).
	Code string
	Test string
}

func pick(lang, en, pl string) string {
	if lang == "pl" && pl != "" {
		return pl
	}
	return en
}

// Title returns the title in lang ("pl" or anything else for English).
func (r Routine) Title(lang string) string { return pick(lang, r.TitleEN, r.TitlePL) }

// Summary returns the one-line description in lang.
func (r Routine) Summary(lang string) string { return pick(lang, r.SummaryEN, r.SummaryPL) }

// Help returns the help text in lang.
func (r Routine) Help(lang string) string { return pick(lang, r.HelpEN, r.HelpPL) }

// ZPNote returns the description of the zero page bytes in lang.
func (r Routine) ZPNote(lang string) string { return pick(lang, r.ZPNoteEN, r.ZPNotePL) }

var (
	once sync.Once
	list []Routine
	errs []error
)

func load() {
	ents, err := dataFS.ReadDir("data")
	if err != nil {
		errs = append(errs, err)
		return
	}
	for _, e := range ents {
		z, err := dataFS.ReadFile("data/" + e.Name())
		if err == nil {
			var b []byte
			if b, err = zdata.Inflate(z); err == nil {
				var r Routine
				if r, err = Parse(string(b)); err == nil {
					list = append(list, r)
					continue
				}
			}
		}
		errs = append(errs, fmt.Errorf("%s: %w", e.Name(), err))
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Order != list[j].Order {
			return list[i].Order < list[j].Order
		}
		return list[i].ID < list[j].ID
	})
}

// All lists the routines in their order.
func All() []Routine {
	once.Do(load)
	return append([]Routine(nil), list...)
}

// Get finds a routine by ID.
func Get(id string) (Routine, bool) {
	for _, r := range All() {
		if r.ID == id {
			return r, true
		}
	}
	return Routine{}, false
}

// Errs reports problems with the embedded data (a bug, tested).
func Errs() []error { once.Do(load); return errs }

// Parse reads one routine file.
func Parse(text string) (Routine, error) {
	if len(text) > MaxText {
		return Routine{}, errors.New("the routine is too large")
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var r Routine
	type sec struct {
		kind, arg string
		lines     []string
	}
	var secs []sec
	var head []string
	for _, ln := range strings.Split(text, "\n") {
		if name, ok := strings.CutPrefix(ln, "== "); ok {
			k, a, _ := strings.Cut(strings.TrimSpace(name), " ")
			secs = append(secs, sec{kind: k, arg: strings.TrimSpace(a)})
			continue
		}
		if len(secs) == 0 {
			head = append(head, ln)
		} else {
			s := &secs[len(secs)-1]
			s.lines = append(s.lines, ln)
		}
	}
	kv := func(ln string) (string, string, bool) {
		ln = strings.TrimSpace(ln)
		if ln == "" || ln[0] == '#' {
			return "", "", false
		}
		k, v, ok := strings.Cut(ln, ":")
		return strings.TrimSpace(k), strings.TrimSpace(v), ok
	}
	for _, ln := range head {
		k, v, ok := kv(ln)
		if !ok {
			continue
		}
		switch k {
		case "id":
			r.ID = v
		case "order":
			r.Order, _ = strconv.Atoi(v)
		case "title.en":
			r.TitleEN = v
		case "title.pl":
			r.TitlePL = v
		case "summary.en":
			r.SummaryEN = v
		case "summary.pl":
			r.SummaryPL = v
		case "tags":
			for _, t := range strings.Split(v, ",") {
				if t = strings.TrimSpace(t); t != "" {
					r.Tags = append(r.Tags, t)
				}
			}
		case "zp":
			for _, f := range strings.Fields(v) {
				a, b, _ := strings.Cut(f, "=")
				n, ok := ParseNumber(b)
				switch {
				case a == "size" && ok:
					r.ZPSize = n
				case a == "default" && ok:
					r.ZPDefault = n
				default:
					return r, fmt.Errorf("bad zp field %q", f)
				}
			}
		case "zpnote.en":
			r.ZPNoteEN = v
		case "zpnote.pl":
			r.ZPNotePL = v
		default:
			return r, fmt.Errorf("unknown header key %q", k)
		}
	}
	body := func(s sec) string {
		return strings.Trim(strings.Join(s.lines, "\n"), "\n") + "\n"
	}
	prose := func(s sec) string {
		var out []string
		for _, ln := range s.lines {
			out = append(out, strings.TrimRight(ln, " \t"))
		}
		return strings.Trim(strings.Join(out, "\n"), "\n")
	}
	for _, s := range secs {
		switch s.kind {
		case "help.en":
			r.HelpEN = prose(s)
		case "help.pl":
			r.HelpPL = prose(s)
		case "code":
			r.Code = body(s)
		case "test":
			r.Test = body(s)
		case "routine":
			f := Func{Label: s.arg}
			for _, ln := range s.lines {
				k, v, ok := kv(ln)
				if !ok {
					continue
				}
				switch k {
				case "clobbers":
					f.Clobbers = v
				case "in.en":
					f.InEN = v
				case "in.pl":
					f.InPL = v
				case "out.en":
					f.OutEN = v
				case "out.pl":
					f.OutPL = v
				case "template":
					f.Template = v == "yes"
				case "cycles":
					p := strings.Split(v, "|")
					if len(p) != 4 {
						return r, fmt.Errorf("routine %s: cycles needs 4 fields", s.arg)
					}
					n, err := strconv.Atoi(strings.TrimSpace(p[0]))
					if err != nil {
						return r, fmt.Errorf("routine %s: bad cycles %q", s.arg, p[0])
					}
					f.Cycles = append(f.Cycles, CycleRow{N: n, Test: strings.TrimSpace(p[1]),
						LabelEN: strings.TrimSpace(p[2]), LabelPL: strings.TrimSpace(p[3])})
				default:
					return r, fmt.Errorf("routine %s: unknown key %q", s.arg, k)
				}
			}
			r.Funcs = append(r.Funcs, f)
		default:
			return r, fmt.Errorf("unknown section %q", s.kind)
		}
	}
	return r, r.check()
}

// check reports a missing part of a routine.
func (r Routine) check() error {
	switch {
	case r.ID == "" || strings.ContainsAny(r.ID, "/\\. "):
		return fmt.Errorf("bad id %q", r.ID)
	case r.TitleEN == "" || r.TitlePL == "" || r.SummaryEN == "" || r.SummaryPL == "":
		return fmt.Errorf("%s: title and summary are needed in both languages", r.ID)
	case r.HelpEN == "" || r.HelpPL == "":
		return fmt.Errorf("%s: help is needed in both languages", r.ID)
	case r.Code == "" || r.Test == "":
		return fmt.Errorf("%s: code and test are needed", r.ID)
	case len(r.Funcs) == 0:
		return fmt.Errorf("%s: no routine entry", r.ID)
	case r.ZPSize > 0 && r.ZPConst() == "":
		return fmt.Errorf("%s: uses zero page but has no \"name = %s\" line", r.ID, ZPPlaceholder)
	case r.ZPSize > 0 && ValidZP(r, r.ZPDefault) != nil:
		return fmt.Errorf("%s: bad default zero page address", r.ID)
	}
	return nil
}

// ParseNumber reads $hex, 0xhex, %binary or decimal, 0 to 65535.
func ParseNumber(s string) (int, bool) {
	s = strings.TrimSpace(s)
	base := 10
	switch {
	case strings.HasPrefix(s, "$"):
		s, base = s[1:], 16
	case strings.HasPrefix(s, "0x"), strings.HasPrefix(s, "0X"):
		s, base = s[2:], 16
	case strings.HasPrefix(s, "%"):
		s, base = s[1:], 2
	}
	if s == "" || len(s) > 17 {
		return 0, false
	}
	n, err := strconv.ParseUint(s, base, 32)
	if err != nil || n > 0xFFFF {
		return 0, false
	}
	return int(n), true
}

// Errors of ValidZP.
var (
	ErrZPNumber = errors.New("not a number")
	ErrZPRange  = errors.New("outside the zero page")
)

// ValidZP checks that a block of the routine's size at base lies in the zero
// page above the CPU port ($02 to $FF). A routine without zero page accepts
// any base.
func ValidZP(r Routine, base int) error {
	if r.ZPSize == 0 {
		return nil
	}
	if base < 2 || base+r.ZPSize-1 > 0xFF {
		return ErrZPRange
	}
	return nil
}

// ZPText is the address as the user reads it: $FB.
func ZPText(base int) string { return fmt.Sprintf("$%02X", base) }

// ZPRange is "$FB-$FD" (or just "$FB" for one byte).
func ZPRange(base, size int) string {
	if size <= 1 {
		return ZPText(base)
	}
	return ZPText(base) + "-" + ZPText(base+size-1)
}
