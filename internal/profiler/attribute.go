package profiler

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode"

	"pagezero/internal/debuginfo"
)

// Routine is a named piece of code: a C function, or a label of assembly,
// Prog8 or any other language that the debug information knows.
type Routine struct {
	Name string
	Addr uint16 // its first byte
	// File and Line are where it is defined, when known.
	File    string
	Line    int
	HasLine bool
	// Project is false for code that is not part of the build (the KERNAL,
	// BASIC and other ROM code, or a music player loaded as binary data).
	Project bool
	// Player marks the routine that plays music (see [IsPlayerName]).
	Player bool
	// Tune names the tune whose memory holds the routine ("" when none): the
	// time of code in a tune's range is attributed to that tune.
	Tune string
}

// Source ties addresses to the project's source. [NewInfoSource] builds the
// implementation over debug information.
type Source interface {
	// LineAt gives the source line of the code at addr.
	LineAt(addr uint16) (file string, line int, ok bool)
	// RoutineAt gives the routine that holds addr; false for an address the
	// build does not know.
	RoutineAt(addr uint16) (Routine, bool)
}

// AddrRange is [Start, End).
type AddrRange struct{ Start, End uint32 }

// InfoSource is a [Source] over debug information. Addresses in Player (the
// music segments of the memory map) count as the music player whatever the
// names are.
type InfoSource struct {
	Info   *debuginfo.Info
	Player []AddrRange
	// Tunes are the music tunes of the project. Code in the range of a tune
	// is the player and is attributed to that tune, also where the build has
	// no code (a tune loaded as binary data).
	Tunes []Tune
	// ROM, when set, names the code outside the project after the ROM
	// routine that holds it (romnames.go).
	ROM *ROMNames
}

// Tune is the memory and the entry points of a music tune: the time in
// [Start, End) is the time of the tune's init and play code.
type Tune struct {
	Name       string
	Start, End uint32 // [Start, End)
	Init, Play uint16 // entry points; Play is 0 when the tune has its own interrupt
}

// entry is the address a tune's routine is known by: play, else init, else
// the first byte.
func (t Tune) entry() uint16 {
	switch {
	case t.Play != 0:
		return t.Play
	case t.Init != 0:
		return t.Init
	}
	return uint16(t.Start)
}

// WithTunes sets the tunes and returns the source.
func (s *InfoSource) WithTunes(t []Tune) *InfoSource {
	s.Tunes = t
	return s
}

// tuneAt returns the tune whose memory holds a.
func (s *InfoSource) tuneAt(a uint16) (Tune, bool) {
	for _, t := range s.Tunes {
		if uint32(a) >= t.Start && uint32(a) < t.End {
			return t, true
		}
	}
	return Tune{}, false
}

// NewInfoSource returns a source over info; either argument may be nil.
func NewInfoSource(info *debuginfo.Info, player []AddrRange) *InfoSource {
	return &InfoSource{Info: info, Player: player}
}

// LineAt implements [Source].
func (s *InfoSource) LineAt(addr uint16) (string, int, bool) {
	if s == nil || s.Info == nil {
		return "", 0, false
	}
	l, ok := s.Info.LineAt(addr)
	if !ok {
		return "", 0, false
	}
	return l.File, l.Line, true
}

const maxSymbolWalk = 256

// RoutineAt implements [Source]: the C function that holds addr, else the
// nearest global label at or before it, provided the build has code there.
func (s *InfoSource) RoutineAt(addr uint16) (Routine, bool) {
	if s == nil {
		return Routine{}, false
	}
	r, ok := s.buildRoutineAt(addr)
	t, in := s.tuneAt(addr)
	if !in {
		return r, ok
	}
	if !ok {
		// A tune that the build does not hold: its own routine, not part of
		// the project.
		return Routine{Name: t.Name, Addr: t.entry(), Player: true, Tune: t.Name}, true
	}
	r.Player, r.Tune = true, t.Name
	return r, true
}

func (s *InfoSource) buildRoutineAt(addr uint16) (Routine, bool) {
	if s.Info == nil {
		return Routine{}, false
	}
	var r Routine
	if f, ok := s.Info.FunctionAt(addr); ok {
		r = Routine{Name: f.Name, Addr: f.Start, Project: true}
	} else if _, ok := s.Info.LineAt(addr); ok {
		syms := s.Info.Symbols()
		i := sort.Search(len(syms), func(i int) bool { return syms[i].Addr > addr })
		found := false
		for k := 0; k < maxSymbolWalk && i > 0; k++ {
			i--
			if y := syms[i]; y.Scope == "" && y.Name != "" && y.Name[0] != '.' && y.Name[0] != '@' {
				r = Routine{Name: y.Name, Addr: y.Addr, Project: true}
				found = true
				break
			}
		}
		if !found {
			return Routine{}, false
		}
	} else {
		return Routine{}, false
	}
	if l, ok := s.Info.LineAt(r.Addr); ok {
		r.File, r.Line, r.HasLine = l.File, l.Line, true
	}
	r.Player = IsPlayerName(r.Name) || s.inPlayer(r.Addr)
	return r, true
}

func (s *InfoSource) inPlayer(a uint16) bool {
	for _, p := range s.Player {
		if uint32(a) >= p.Start && uint32(a) < p.End {
			return true
		}
	}
	return false
}

// IsPlayerName reports whether a routine's name says it plays music: a word
// "music", "mus", "sid" or "player" in it ("music_play", "sidPlay",
// "irq.player"), or the name "play" alone. Words are split at "_", ".", "-",
// ":", digits and case changes, so "display" and "playfield" do not match.
func IsPlayerName(name string) bool {
	words := nameWords(name)
	for _, w := range words {
		switch w {
		case "music", "mus", "sid", "player", "tracker":
			return true
		}
	}
	return len(words) == 1 && words[0] == "play"
}

func nameWords(name string) []string {
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			words = append(words, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	rs := []rune(name)
	for i, r := range rs {
		switch {
		case r == '_' || r == '.' || r == '-' || r == ':' || r == '@' || unicode.IsDigit(r):
			flush()
		case unicode.IsUpper(r) && i > 0 && (unicode.IsLower(rs[i-1]) ||
			unicode.IsUpper(rs[i-1]) && i+1 < len(rs) && unicode.IsLower(rs[i+1])): // "SIDPlay": the P starts a word
			flush()
			cur = append(cur, r)
		default:
			cur = append(cur, r)
		}
	}
	flush()
	return words
}

// Hot is one routine of the "hottest functions" list.
type Hot struct {
	Routine
	Cycles  uint64  // self cycles
	Percent float64 // of the profile's total
	Calls   uint64  // executions of the routine's first instruction
}

// Analysis is a profile tied to the source.
type Analysis struct {
	Total uint64
	// Hot is every routine that took cycles, hottest first.
	Hot []Hot
	// Heat is the cycles per source line: file, then 1-based line.
	Heat map[string]map[int]uint64
	// MaxLine is the largest value in Heat.
	MaxLine uint64
	// Outside are the cycles of code that is not in the project (the ROM).
	Outside uint64
	// Sampled and Windows are copied from the profile.
	Sampled bool
	Windows int
}

// Analyze ties a profile to the source. Instructions of the project go to the
// routine and the line that hold them; the rest is grouped by the VICE
// function it ran in (named "$FF48") and counts in Outside.
func Analyze(p *Profile, src Source) *Analysis {
	a := &Analysis{Total: p.Total, Heat: map[string]map[int]uint64{}, Sampled: p.Sampled, Windows: p.Windows}
	if a.Total == 0 {
		a.Total = p.Covered()
	}
	hot := map[uint16]*Hot{}
	entryCount := map[uint16]uint64{}
	for _, in := range p.Instrs {
		entryCount[in.Addr] = in.Count
	}
	for _, in := range p.Instrs {
		r, ok := src.RoutineAt(in.Addr)
		if !ok {
			// Outside the project: the VICE function stands for it, or the
			// ROM routine that holds it when the source can name it.
			entry := in.Func
			if p.Sampled || p.ByAddress {
				entry = in.Addr
			}
			r = Routine{Name: fmt.Sprintf("$%04X", entry), Addr: entry}
			named := false
			if n, isNamer := src.(ROMNamer); isNamer {
				if name, start, found := n.ROMRoutine(entry); found {
					r, named = Routine{Name: name, Addr: start}, true
				}
			}
			if !named && p.ByAddress {
				// No function to group by: the page stands for it.
				page := in.Addr &^ 0xFF
				r = Routine{Name: fmt.Sprintf("$%04X", page), Addr: page}
			}
			a.Outside += in.Cycles
		}
		h := hot[r.Addr]
		if h == nil || h.Project != r.Project {
			h = &Hot{Routine: r, Calls: entryCount[r.Addr]}
			hot[r.Addr] = h
		}
		h.Cycles += in.Cycles
		if file, line, ok := src.LineAt(in.Addr); ok {
			m := a.Heat[file]
			if m == nil {
				m = map[int]uint64{}
				a.Heat[file] = m
			}
			m[line] += in.Cycles
			if m[line] > a.MaxLine {
				a.MaxLine = m[line]
			}
		}
	}
	for _, h := range hot {
		if a.Total > 0 {
			h.Percent = 100 * float64(h.Cycles) / float64(a.Total)
		}
		a.Hot = append(a.Hot, *h)
	}
	sort.Slice(a.Hot, func(i, j int) bool {
		if a.Hot[i].Cycles != a.Hot[j].Cycles {
			return a.Hot[i].Cycles > a.Hot[j].Cycles
		}
		return a.Hot[i].Addr < a.Hot[j].Addr
	})
	return a
}

// HeatAt returns the heat of a line (1-based) from 0 to 1, scaled so that
// light use is still visible (square root of the share of the hottest line).
func (a *Analysis) HeatAt(file string, line int) float32 {
	if a == nil || a.MaxLine == 0 {
		return 0
	}
	c := a.Heat[file][line]
	if c == 0 {
		return 0
	}
	return float32(math.Sqrt(float64(c) / float64(a.MaxLine)))
}

// CyclesAt returns the cycles of a line.
func (a *Analysis) CyclesAt(file string, line int) uint64 {
	if a == nil {
		return 0
	}
	return a.Heat[file][line]
}

// MapFiles returns the analysis with the files of the routines and of the line
// heat renamed: f gives the new name of a file and whether it changed. The
// analysis itself is not changed (it may be shared with other goroutines); a
// is returned when no file moves.
func (a *Analysis) MapFiles(f func(string) (string, bool)) *Analysis {
	if a == nil {
		return nil
	}
	c := *a
	changed, copied := false, false
	for i := range a.Hot {
		if n, ok := f(a.Hot[i].File); ok {
			if !copied {
				c.Hot, copied = append([]Hot(nil), a.Hot...), true
			}
			c.Hot[i].File, changed = n, true
		}
	}
	for k := range a.Heat {
		if _, ok := f(k); ok {
			c.Heat = make(map[string]map[int]uint64, len(a.Heat))
			for k2, v := range a.Heat {
				n, ok := f(k2)
				if !ok {
					n = k2
				}
				c.Heat[n] = v
			}
			changed = true
			break
		}
	}
	if !changed {
		return a
	}
	return &c
}
