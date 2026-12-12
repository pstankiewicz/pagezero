// Package memdoc is the built-in documentation of every memory cell of a
// machine: for each of the 65536 addresses what lives there (RAM, zero page,
// stack, vectors, screen and colour RAM, BASIC and KERNAL ROM, I/O
// registers with every bit, cartridge areas), what the CPU sees there under
// each setting of the processor port ($01), and the common code names of the
// cell (EXTCOL, BGCOL0, CHROUT, and the names of "Mapping the Commodore 64").
//
// The documentation belongs to a machine profile (package machine): a Set is
// made for a profile ID by For, from data files that are embedded in the
// binary and parsed at the first use, never at start-up. Only the Commodore
// 64 has data today; another machine registers its own with Register.
//
// A data file is a text file with the documentation in every language, so
// that a missing translation is found by a test. Its lines are:
//
//	# a comment
//	@ <layer> <lo>[-<hi>] <name|-> <kind>[:<access>] [alias ...]
//	mirror <layer> <lo> <hi> <period> <chip>
//	b <bit>[-<bit>] <name|->        a bit field of the entry above
//	en <text>                       text of the entry or bit field above
//	pl <text>
//
// The layer says what the cell is when that part of the memory is the one
// the CPU sees: "ram", "basic" (BASIC ROM), "kernal" (KERNAL ROM), "char"
// (character ROM), "io" (the I/O area) or "cart" (a cartridge). An address
// may have an entry in several layers; which one the CPU sees depends on the
// processor port and is worked out from the machine profile, so the data
// never repeats it.
//
// The texts are written for PageZero (see THIRD_PARTY_NOTICES.md for the
// sources the facts were checked against).
package memdoc

import (
	"sort"
	"strconv"
	"strings"
	"sync"

	"pagezero/internal/machine"
)

// Layer names a part of the address space that can be seen at an address.
type Layer string

// The layers of the Commodore 64; they are the IDs of machine.ROMArea.
const (
	LayerRAM    Layer = "ram"
	LayerBASIC  Layer = "basic"
	LayerKERNAL Layer = "kernal"
	LayerChar   Layer = "char"
	LayerIO     Layer = "io"
	LayerCart   Layer = "cart"
	// The VIC-20 has the colour RAM and the expansion I/O blocks apart from
	// the C64's I/O area.
	LayerColor Layer = "color"
	LayerExpIO Layer = "expio"
	// The Commander X16's window into its ROM banks ($C000-$FFFF).
	LayerROMBank Layer = "rombank"
	// The DOS ROM of a disk drive (the 1541's $C000-$FFFF).
	LayerDOS Layer = "dos"
)

// layerOrder is the order layers are listed in.
var layerOrder = []Layer{LayerRAM, LayerBASIC, LayerKERNAL, LayerChar, LayerIO, LayerColor, LayerExpIO, LayerROMBank, LayerDOS, LayerCart}

// Languages are the languages of the documentation, in the order of the
// text array of an Entry. A language is added here and in every data file.
var Languages = []string{"en", "pl"}

// langIndex returns the index of a language, English for an unknown one.
func langIndex(lang string) int {
	if i := strings.IndexByte(lang, '-'); i > 0 {
		lang = lang[:i]
	}
	for i, l := range Languages {
		if strings.EqualFold(l, lang) {
			return i
		}
	}
	return 0
}

// Access says what a read and a write of a register do.
type Access uint8

// The access modes of a register.
const (
	AccessNone Access = iota // not a register
	ReadWrite
	ReadOnly
	WriteOnly
)

// String is "rw", "ro", "wo" or "".
func (a Access) String() string {
	switch a {
	case ReadWrite:
		return "rw"
	case ReadOnly:
		return "ro"
	case WriteOnly:
		return "wo"
	}
	return ""
}

// Field is a run of bits of a register, with its text in every language.
type Field struct {
	Hi, Lo uint8  // the bits, Hi >= Lo
	Name   string // "" for bits that are not used
	text   []string
}

// Bits names the bit range: "3" or "7-4".
func (f *Field) Bits() string {
	if f.Hi == f.Lo {
		return strconv.Itoa(int(f.Lo))
	}
	return strconv.Itoa(int(f.Hi)) + "-" + strconv.Itoa(int(f.Lo))
}

// Text is the field's description in a language.
func (f *Field) Text(lang string) string { return f.text[langIndex(lang)] }

// Entry documents the cells [Lo, Hi] of one layer.
type Entry struct {
	Layer   Layer
	Lo, Hi  uint16
	Name    string // the common code name; "" when the range has none
	Kind    string // what it is: "reg", "ptr", "var", "code" ... (see the data files)
	Access  Access
	Aliases []string
	Fields  []Field // the bits of a register, high bits first
	text    []string
}

// Text is the entry's description in a language.
func (e *Entry) Text(lang string) string { return e.text[langIndex(lang)] }

// Len is the number of cells.
func (e *Entry) Len() int { return int(e.Hi) - int(e.Lo) + 1 }

// Mirror says that the addresses [Lo, Hi] of a layer repeat the block of
// Period bytes that starts at Lo (the VIC-II's 47 registers repeat every 64
// bytes up to $D3FF). Chip names the device.
type Mirror struct {
	Layer  Layer
	Lo, Hi uint16
	Period uint16
	Chip   string
}

// Fold gives the address a mirrored address stands for.
func (m *Mirror) Fold(addr uint16) uint16 { return m.Lo + (addr-m.Lo)%m.Period }

// Set is the documentation of one machine.
type Set struct {
	Machine string
	Profile machine.Profile
	banking string // see Source.Banking

	layers  map[Layer][]*Entry // sorted by Lo, no overlaps inside a layer
	mirrors []Mirror
	names   map[string][]NameHit
	all     []*Entry
}

// NameHit is an entry found by one of its names.
type NameHit struct {
	Entry *Entry
	Name  string // the name as the entry spells it
}

// Addr is the address of the first cell of the hit.
func (h NameHit) Addr() uint16 { return h.Entry.Lo }

// Entries returns every entry in layer order and address order. Do not
// change the result.
func (s *Set) Entries() []*Entry { return s.all }

// Mirrors returns the mirror areas.
func (s *Set) Mirrors() []Mirror { return s.mirrors }

// ByName finds the entries that have the name, as one of their names. The
// match ignores case. More than one is returned when the references use a
// name for two cells (MEMSIZ is both a BASIC and a KERNAL cell).
//
// A name that a ROM routine shares with a documented cell of another kind
// (BASIC's STOP routine and the KERNAL's STOP, RESTOR, GETIN, the DATA
// variable) names the cell: the routines inside the ROM are reached by
// address, the cells are what programs refer to by name.
func (s *Set) ByName(name string) []NameHit {
	hits := s.names[strings.ToUpper(name)]
	if len(hits) < 2 {
		return hits
	}
	var cells []NameHit
	for _, h := range hits {
		if !internalKind(h.Entry.Kind) {
			cells = append(cells, h)
		}
	}
	if len(cells) == 0 {
		return hits
	}
	return cells
}

// ByNameExact is ByName for a language that compares names exactly: only the
// entries that spell the name the way it is written are found.
func (s *Set) ByNameExact(name string) []NameHit {
	var out []NameHit
	for _, h := range s.ByName(name) {
		if h.Name == name {
			out = append(out, h)
		}
	}
	return out
}

// internalKind says whether the kind is code or data inside a ROM.
func internalKind(k string) bool { return k == "code" || k == "data" || k == "table" }

// File is one data file.
type File struct {
	Name string // for error messages
	Data string
	Z    []byte // the deflated data (see zdata) when Data is empty
}

// Source is the data of one machine.
type Source struct {
	// Files are the data files, in the order they are read.
	Files []File
	// Banking is the message ID of the note on a machine whose banking is
	// no processor port (the Plus/4, the C128): its cells are documented
	// for the power-on configuration, and the note replaces the table of
	// the processor port settings. It takes {{.Layer}}, the layer the CPU
	// sees after power-on. Empty for the C64.
	Banking string
}

var (
	regMu    sync.Mutex
	sources  = map[string]Source{}
	loaded   = map[string]*loadResult{}
	profiles = map[string]func() machine.Profile{}
)

type loadResult struct {
	once sync.Once
	set  *Set
	err  error
}

// Register adds the documentation of a machine. profile gives the memory
// model the roles of the processor port are worked out from. It is meant for
// init functions; a second registration of the same ID replaces the first.
func Register(id string, src Source, profile func() machine.Profile) {
	regMu.Lock()
	defer regMu.Unlock()
	sources[id] = src
	profiles[id] = profile
	delete(loaded, id)
}

// IDs returns the machines that have documentation.
func IDs() []string {
	regMu.Lock()
	defer regMu.Unlock()
	ids := make([]string, 0, len(sources))
	for id := range sources {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// For returns the documentation of a machine, parsing its data the first
// time. ok is false for a machine that has none.
func For(id string) (*Set, bool) {
	regMu.Lock()
	src, ok := sources[id]
	if !ok {
		regMu.Unlock()
		return nil, false
	}
	r := loaded[id]
	if r == nil {
		r = &loadResult{}
		loaded[id] = r
	}
	prof := profiles[id]
	regMu.Unlock()
	r.once.Do(func() { r.set, r.err = build(id, src, prof()) })
	if r.err != nil {
		// The data is embedded and a test parses it, so this is a bug; the
		// window then simply has no documentation.
		return nil, false
	}
	return r.set, true
}

// Default is the documentation of the default machine (the C64).
func Default() *Set {
	s, _ := For(machine.Default().ID)
	return s
}
