package memdoc

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"pagezero/internal/machine"
	"pagezero/internal/zdata"
)

// Limits on what the parser accepts. The data is embedded and checked by a
// test, but the parser is still bounded and linear.
const (
	maxEntries  = 20000
	maxLineLen  = 2000
	maxAliases  = 16
	maxFieldsOf = 8
)

// build parses the data files of a machine into a Set.
func build(id string, src Source, prof machine.Profile) (*Set, error) {
	s := &Set{Machine: id, Profile: prof, banking: src.Banking, layers: map[Layer][]*Entry{}, names: map[string][]NameHit{}}
	for _, f := range src.Files {
		if err := s.parse(f); err != nil {
			return nil, err
		}
	}
	for _, l := range layerOrder {
		es := s.layers[l]
		sort.SliceStable(es, func(i, j int) bool { return es[i].Lo < es[j].Lo })
		for i := 1; i < len(es); i++ {
			if es[i].Lo <= es[i-1].Hi {
				return nil, fmt.Errorf("%s: %s: entries %s and %s overlap at %s", id, l,
					describe(es[i-1]), describe(es[i]), hex4(es[i].Lo))
			}
		}
		s.all = append(s.all, es...)
	}
	for l := range s.layers {
		if !knownLayer(l) {
			return nil, fmt.Errorf("%s: unknown layer %q", id, l)
		}
	}
	for _, e := range s.all {
		s.index(e)
	}
	return s, nil
}

func knownLayer(l Layer) bool {
	for _, k := range layerOrder {
		if k == l {
			return true
		}
	}
	return false
}

func describe(e *Entry) string {
	n := e.Name
	if n == "" {
		n = "-"
	}
	return n + " " + hex4(e.Lo) + "-" + hex4(e.Hi)
}

// index adds the names of an entry to the name index.
func (s *Set) index(e *Entry) {
	add := func(n string) {
		k := strings.ToUpper(n)
		for _, h := range s.names[k] {
			if h.Entry == e {
				return
			}
		}
		s.names[k] = append(s.names[k], NameHit{Entry: e, Name: n})
	}
	if e.Name != "" {
		add(e.Name)
	}
	for _, a := range e.Aliases {
		add(a)
	}
}

type parser struct {
	f      File
	line   int
	set    *Set
	entry  *Entry
	field  *Field
	nEntry int
}

func (p *parser) errf(format string, args ...any) error {
	return fmt.Errorf("%s:%d: %s", p.f.Name, p.line, fmt.Sprintf(format, args...))
}

func (s *Set) parse(f File) error {
	p := &parser{f: f, set: s}
	data := f.Data
	if f.Z != nil {
		data = zdata.String(f.Z)
	}
	for len(data) > 0 {
		var line string
		if i := strings.IndexByte(data, '\n'); i >= 0 {
			line, data = data[:i], data[i+1:]
		} else {
			line, data = data, ""
		}
		p.line++
		line = strings.TrimRight(line, "\r \t")
		if len(line) > maxLineLen {
			return p.errf("line over %d bytes", maxLineLen)
		}
		if line == "" || line[0] == '#' {
			continue
		}
		if err := p.doLine(line); err != nil {
			return err
		}
	}
	return p.finish()
}

func (p *parser) doLine(line string) error {
	word, rest := line, ""
	if i := strings.IndexAny(line, " \t"); i >= 0 {
		word, rest = line[:i], strings.TrimLeft(line[i+1:], " \t")
	}
	switch word {
	case "@":
		return p.doEntry(rest)
	case "mirror":
		return p.doMirror(rest)
	case "b":
		return p.doField(rest)
	}
	for i, l := range Languages {
		if word == l {
			return p.doText(i, rest)
		}
	}
	return p.errf("unknown line %q", word)
}

// parseAddr reads four hex digits (or fewer) with no prefix.
func parseAddr(s string) (uint16, bool) {
	if s == "" || len(s) > 4 {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 16, 16)
	return uint16(v), err == nil
}

func (p *parser) doEntry(rest string) error {
	if err := p.finishEntry(); err != nil {
		return err
	}
	if p.set.size() >= maxEntries {
		return p.errf("too many entries")
	}
	tok := strings.Fields(rest)
	if len(tok) < 4 {
		return p.errf("an entry needs layer, range, name and kind")
	}
	e := &Entry{Layer: Layer(tok[0]), text: make([]string, len(Languages))}
	if !knownLayer(e.Layer) {
		return p.errf("unknown layer %q", tok[0])
	}
	lo, hi, ok := splitRange(tok[1])
	if !ok || lo > hi {
		return p.errf("bad range %q", tok[1])
	}
	e.Lo, e.Hi = lo, hi
	if tok[2] != "-" {
		e.Name = tok[2]
	}
	kind := tok[3]
	if i := strings.IndexByte(kind, ':'); i >= 0 {
		switch kind[i+1:] {
		case "rw":
			e.Access = ReadWrite
		case "ro":
			e.Access = ReadOnly
		case "wo":
			e.Access = WriteOnly
		default:
			return p.errf("bad access %q", kind[i+1:])
		}
		kind = kind[:i]
	}
	e.Kind = kind
	if len(tok)-4 > maxAliases {
		return p.errf("too many aliases")
	}
	e.Aliases = append(e.Aliases, tok[4:]...)
	p.entry, p.field = e, nil
	p.nEntry++
	return nil
}

func splitRange(s string) (lo, hi uint16, ok bool) {
	a, b, two := strings.Cut(s, "-")
	lo, ok = parseAddr(a)
	if !ok {
		return 0, 0, false
	}
	if !two {
		return lo, lo, true
	}
	hi, ok = parseAddr(b)
	return lo, hi, ok
}

func (p *parser) doMirror(rest string) error {
	tok := strings.Fields(rest)
	if len(tok) < 5 {
		return p.errf("mirror needs layer, lo, hi, period and chip")
	}
	lo, ok1 := parseAddr(tok[1])
	hi, ok2 := parseAddr(tok[2])
	per, ok3 := parseAddr(tok[3])
	if !ok1 || !ok2 || !ok3 || lo > hi || per == 0 {
		return p.errf("bad mirror")
	}
	l := Layer(tok[0])
	if !knownLayer(l) {
		return p.errf("unknown layer %q", tok[0])
	}
	p.set.mirrors = append(p.set.mirrors, Mirror{Layer: l, Lo: lo, Hi: hi, Period: per, Chip: strings.Join(tok[4:], " ")})
	return nil
}

func (p *parser) doField(rest string) error {
	if p.entry == nil {
		return p.errf("a bit field outside an entry")
	}
	if err := p.finishField(); err != nil {
		return err
	}
	tok := strings.Fields(rest)
	if len(tok) != 2 {
		return p.errf("a bit field needs bits and a name")
	}
	hiS, loS, two := strings.Cut(tok[0], "-")
	hi, err := strconv.Atoi(hiS)
	lo := hi
	if err == nil && two {
		lo, err = strconv.Atoi(loS)
	}
	if err != nil || hi < lo || lo < 0 || hi > 7 {
		return p.errf("bad bits %q", tok[0])
	}
	if len(p.entry.Fields) >= maxFieldsOf {
		return p.errf("too many bit fields")
	}
	for _, f := range p.entry.Fields {
		if int(f.Lo) <= hi && lo <= int(f.Hi) {
			return p.errf("bit fields overlap at %s", tok[0])
		}
	}
	f := Field{Hi: uint8(hi), Lo: uint8(lo), text: make([]string, len(Languages))}
	if tok[1] != "-" {
		f.Name = tok[1]
	}
	p.entry.Fields = append(p.entry.Fields, f)
	p.field = &p.entry.Fields[len(p.entry.Fields)-1]
	return nil
}

func (p *parser) doText(lang int, text string) error {
	if text == "" {
		return p.errf("empty text")
	}
	var dst *string
	switch {
	case p.field != nil:
		dst = &p.field.text[lang]
	case p.entry != nil:
		dst = &p.entry.text[lang]
	default:
		return p.errf("text outside an entry")
	}
	if *dst != "" {
		return p.errf("text given twice")
	}
	*dst = text
	return nil
}

func (p *parser) finishField() error {
	f := p.field
	if f == nil {
		return nil
	}
	for i, t := range f.text {
		if t == "" {
			return p.errf("bit field %s of %s has no %s text", f.Bits(), describe(p.entry), Languages[i])
		}
	}
	p.field = nil
	return nil
}

func (p *parser) finishEntry() error {
	if err := p.finishField(); err != nil {
		return err
	}
	e := p.entry
	if e == nil {
		return nil
	}
	for i, t := range e.text {
		if t == "" {
			return p.errf("%s has no %s text", describe(e), Languages[i])
		}
	}
	// Fields are kept high bits first.
	sort.Slice(e.Fields, func(i, j int) bool { return e.Fields[i].Hi > e.Fields[j].Hi })
	p.set.layers[e.Layer] = append(p.set.layers[e.Layer], e)
	p.entry = nil
	return nil
}

func (p *parser) finish() error { return p.finishEntry() }

func (s *Set) size() int {
	n := 0
	for _, es := range s.layers {
		n += len(es)
	}
	return n
}

// hex4 formats an address as $XXXX.
func hex4(v uint16) string {
	const d = "0123456789ABCDEF"
	return string([]byte{'$', d[v>>12&15], d[v>>8&15], d[v>>4&15], d[v&15]})
}
