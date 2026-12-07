package memmap

import (
	"errors"
	"path"
	"sort"
	"strings"

	"pagezero/internal/debuginfo"
	"pagezero/internal/gfx/source"
	"pagezero/internal/machine"
)

// Limits on what Build reads.
const (
	MaxSourceFiles = 512
	MaxSourceBytes = 4 << 20
	maxBlockBytes  = 1 << 16
)

// SourceFile is the text of a project file, as the editor or the disk has it.
type SourceFile struct {
	Path string // project-relative, slash separated
	Text string
}

// Input is everything Build uses; all of it is optional.
type Input struct {
	Machine machine.Profile
	// Info is the debug information of the build.
	Info *debuginfo.Info
	// Sources are scanned for data blocks and binary includes, so that
	// graphics, music, screens and character sets are told from code.
	Sources []SourceFile
	// Media are files of the project that have a fixed place in memory
	// (a SID tune at its load address). They replace the part of a program
	// segment they lie in, or are added when they lie elsewhere.
	Media []Segment
	// Cart are the inputs of a cartridge build, placed at the addresses the
	// CPU sees them at. Only those of CartBank are shown: banks share
	// addresses, so segments of two banks never collide with each other.
	// Two inputs of one bank that overlap show as a collision.
	Cart     []CartSegment
	CartBank int
	// Program is the output of the build, used when there is no debug
	// information: its load address and size.
	LoadAddress, Size uint32
	// Port is the value of the processor port ($01); the machine's power-on
	// value when HasPort is not set.
	Port    byte
	HasPort bool
	// VICBank is the VIC bank (0 when unknown). D018 is the memory pointer
	// register; when HasD018 is set its screen and character set are shown.
	VICBank int
	D018    byte
	HasD018 bool
}

// Build collects the segments of a build and makes the map. It does all its
// work now and keeps nothing: call it when the map is shown.
func Build(in Input) *Map {
	p := in.Machine
	if p.Memory.Size == 0 {
		p = machine.Default()
	}
	size := p.Memory.Size
	var base []Segment
	if in.Info != nil {
		base = baseFromInfo(in.Info, size)
	}
	if len(base) == 0 && in.Size > 0 && in.LoadAddress < size {
		base = []Segment{{Name: "program", Kind: KindCode, Start: in.LoadAddress, End: min(in.LoadAddress+in.Size, size)}}
	}
	sortSegs(base)

	var blocks []Segment
	if in.Info != nil {
		blocks = scanSources(in.Info, in.Sources, size)
	}
	for _, m := range in.Media {
		if m.End > size {
			m.End = size
		}
		if m.Start < m.End {
			blocks = append(blocks, m)
		}
	}
	sortSegs(blocks)
	var relocate func(*Segment)
	if in.Info != nil {
		relocate = func(s *Segment) { locate(in.Info, s) }
	}
	segs := carve(base, blocks, relocate)
	for _, c := range in.Cart {
		if c.Bank != in.CartBank || c.Start >= size || c.End <= c.Start {
			continue
		}
		s := c.Segment
		s.End = min(s.End, size)
		s.Cart = true
		segs = append(segs, s)
	}

	port := p.Memory.DefaultPort
	if in.HasPort {
		port = in.Port
	}
	if in.HasD018 {
		segs = addVICPointers(p, segs, in.VICBank, in.D018)
	}
	return finish(p, segs, port, in.VICBank)
}

func sortSegs(s []Segment) {
	sort.SliceStable(s, func(i, j int) bool { return s[i].Start < s[j].Start })
}

// addVICPointers adds the screen and character set the VIC-II registers
// point to, unless a segment of that kind already starts there or the VIC
// sees the character ROM at that place.
func addVICPointers(p machine.Profile, segs []Segment, bank int, d018 byte) []Segment {
	m := p.Memory
	vic := VICView(p, bank)
	add := func(kind Kind, name string, start, n uint32) {
		if n == 0 || start+n > m.Size {
			return
		}
		for _, s := range segs {
			if s.Kind == kind && s.Start == start {
				return
			}
		}
		segs = append(segs, Segment{Name: name, Kind: kind, Start: start, End: start + n})
	}
	add(KindScreen, "screen", ScreenAt(p, bank, d018), m.ScreenSize)
	cs := CharsetAt(p, bank, d018)
	if !(vic.CharROM && cs >= vic.CharStart && cs < vic.CharEnd) {
		add(KindCharset, "charset", cs, m.CharsetSize)
	}
	return segs
}

// baseFromInfo makes the program's segments: the named segments of the debug
// information when it has them, else the runs of consecutive addresses of
// its line table.
func baseFromInfo(in *debuginfo.Info, size uint32) []Segment {
	var out []Segment
	if segs := in.Segments(); len(segs) > 0 {
		for _, s := range segs {
			if s.Size == 0 || s.Start >= size {
				continue
			}
			end := min(s.Start+s.Size, size)
			g := Segment{Name: s.Name, Kind: classifyName(s.Name, KindData), Start: s.Start, End: end}
			if strings.EqualFold(s.Name, "code") || strings.EqualFold(s.Name, "startup") || strings.EqualFold(s.Name, "basic") {
				g.Kind = KindCode
			}
			locate(in, &g)
			out = append(out, g)
			if len(out) >= MaxSegments {
				break
			}
		}
		return out
	}
	var cur *Segment
	var curData bool
	flush := func() {
		if cur != nil {
			locate(in, cur)
			out = append(out, *cur)
			cur = nil
		}
	}
	for _, r := range in.LineRanges() {
		if r.Start >= size || r.End <= r.Start {
			continue
		}
		end := min(r.End, size)
		if cur != nil && cur.End == r.Start && curData == r.Data {
			cur.End = end
			continue
		}
		flush()
		if len(out) >= MaxSegments {
			return out
		}
		g := Segment{Kind: KindCode, Start: r.Start, End: end}
		curData = r.Data
		if r.Data {
			g.Kind = KindData
		}
		if r.Basic > 0 {
			g.Name = "BASIC"
		} else if l, ok := in.LabelAt(uint16(r.Start)); ok {
			g.Name = l
		} else {
			g.Name = Hex4(r.Start)
		}
		cur = &g
	}
	flush()
	return out
}

// locate fills the source position of a segment from the line table.
func locate(in *debuginfo.Info, s *Segment) {
	if s.Start >= 0x10000 {
		return
	}
	l, ok := in.LineAt(uint16(s.Start))
	if !ok {
		return
	}
	s.File, s.Line = l.File, l.Line
	if s.End > s.Start {
		if e, ok := in.LineAt(uint16(s.End - 1)); ok && e.File == l.File && e.Line >= l.Line {
			s.EndLine = e.Line
		}
	}
}

// classifyName guesses the kind from a name of a segment, label or file,
// def when it says nothing.
func classifyName(name string, def Kind) Kind {
	n := strings.ToLower(name)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(n, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("sid", "music", "song", "tune", "sound"):
		return KindMusic
	case has("screen", "scrn") || strings.HasPrefix(n, "scr"):
		return KindScreen
	case has("charset", "chars", "font", "tiles"):
		return KindCharset
	case has("spr", "bitmap", "gfx", "graphic", "image", "pic", "koala", "kla"):
		return KindGraphics
	}
	return def
}

// classifyBlock decides the kind of a data block from its label and size.
func classifyBlock(label string, n int) Kind {
	if k := classifyName(label, KindData); k != KindData {
		return k
	}
	switch n {
	case 2048:
		return KindCharset
	case 1000:
		return KindScreen
	case 8000:
		return KindGraphics
	}
	return KindData
}

// carve puts the blocks into the base segments: a block that lies inside a
// base segment replaces that part of it (the rest stays, in pieces); a block
// that does not is added as it is, so that the overlap shows as a collision.
// Both lists are sorted by Start.
func carve(base, blocks []Segment, relocate func(*Segment)) []Segment {
	out := append([]Segment(nil), base...)
	for _, b := range blocks {
		i := sort.Search(len(out), func(i int) bool { return out[i].Start > b.Start })
		found := -1
		for k := i - 1; k >= 0 && k >= i-8; k-- {
			if out[k].End >= b.End && out[k].Start <= b.Start && out[k].Start < out[k].End {
				found = k
				break
			}
		}
		if found < 0 || len(out) >= MaxSegments {
			if len(out) < MaxSegments {
				out = append(out, b)
				sortSegs(out)
			}
			continue
		}
		s := out[found]
		parts := make([]Segment, 0, 3)
		if b.Start > s.Start {
			left := s
			left.End = b.Start
			left.File, left.Line, left.EndLine = "", 0, 0
			if relocate != nil {
				relocate(&left)
			}
			parts = append(parts, left)
		}
		parts = append(parts, b)
		if b.End < s.End {
			right := s
			right.Start = b.End
			right.File, right.Line, right.EndLine = "", 0, 0
			if relocate != nil {
				relocate(&right)
			}
			parts = append(parts, right)
		}
		out = append(out[:found], append(parts, out[found+1:]...)...)
	}
	return out
}

// scanSources finds the data blocks and the binary includes of the sources
// and gives each the address its source line produced.
func scanSources(in *debuginfo.Info, files []SourceFile, size uint32) []Segment {
	var out []Segment
	for i, f := range files {
		if i >= MaxSourceFiles || len(out) >= MaxSegments {
			break
		}
		if len(f.Text) > MaxSourceBytes {
			continue
		}
		d := source.DialectFor(f.Path, f.Text)
		if !d.IsAsm() {
			continue
		}
		out = scanFile(in, f, d, size, out)
	}
	return out
}

// lineCounter turns increasing offsets into line numbers in linear time.
type lineCounter struct {
	text      string
	pos, line int
}

func (c *lineCounter) at(off int) int {
	if off < c.pos {
		c.pos, c.line = 0, 1
	}
	off = min(off, len(c.text))
	c.line += strings.Count(c.text[c.pos:off], "\n")
	c.pos = off
	return c.line
}

// maxMisses bounds the lookups of one file that find no data, so that a file
// made of lines that only look like data cannot make the scan slow.
const maxMisses = 64

// looksLikeData is a cheap test that keeps source.Find away from lines that
// cannot start a data block: after an optional label the line must begin
// with a byte directive and have something after it.
func looksLikeData(line string) bool {
	line = stripComment(line)
	f := strings.Fields(line)
	if len(f) > 0 && line[0] != ' ' && line[0] != '\t' && !isByteDirective(f[0]) {
		f = f[1:] // a label at the start of the line
	}
	return len(f) >= 2 && isByteDirective(f[0])
}

func isByteDirective(w string) bool {
	switch strings.ToLower(w) {
	case "!byte", "!by", "!8", "!08", ".byte", ".by", ".db", "dc.b", ".dc.b", "byte", ".byt", "!byt":
		return true
	}
	return false
}

func scanFile(in *debuginfo.Info, f SourceFile, d source.Dialect, size uint32, out []Segment) []Segment {
	text := f.Text
	lc := &lineCounter{text: text, line: 1}
	misses := 0
	for off := 0; off < len(text) && len(out) < MaxSegments && misses < maxMisses; {
		next := nextLine(text, off)
		if !looksLikeData(text[off:next]) {
			off = next
			continue
		}
		blk, err := source.Find(text, off, d)
		if err != nil {
			misses++
			off = next
			continue
		}
		last := off
		for _, sg := range blk.Segments {
			last = max(last, sg.End)
			n := len(sg.Values)
			if n == 0 || n > maxBlockBytes {
				continue
			}
			line := lc.at(sg.Start)
			var start uint32
			var ok bool
			if rs := in.AddrsOf(f.Path, line); len(rs) > 0 {
				start, ok = rs[0].Start, true
			} else if sg.Label != "" {
				if sym, found := in.Lookup(sg.Label); found {
					start, ok = uint32(sym.Addr), true
				}
			}
			if !ok || start >= size {
				continue
			}
			name := sg.Label
			if name == "" {
				name = Hex4(start)
			}
			seg := Segment{Name: name, Kind: classifyBlock(sg.Label, n), Start: start, End: min(start+uint32(n), size), File: f.Path, Line: line}
			seg.EndLine = lc.at(max(sg.End-1, sg.Start))
			out = append(out, seg)
		}
		// Go on after the last data line of the block.
		off = nextLine(text, max(last, off))
	}
	return out
}

// nextLine returns the offset of the line after the one that contains off.
func nextLine(text string, off int) int {
	if off >= len(text) {
		return len(text)
	}
	if nl := strings.IndexByte(text[off:], '\n'); nl >= 0 {
		return off + nl + 1
	}
	return len(text)
}

// SIDRange reads the header of a PSID or RSID file and returns the segment
// of memory the tune occupies. data is the whole file; only its start and
// its length are used.
func SIDRange(name string, data []byte) (Segment, error) {
	if len(data) < 0x7C-6 || len(data) > 1<<20 {
		return Segment{}, errors.New("memmap: not a SID file")
	}
	if m := string(data[:4]); m != "PSID" && m != "RSID" {
		return Segment{}, errors.New("memmap: not a SID file")
	}
	off := int(data[6])<<8 | int(data[7])
	load := uint32(data[8])<<8 | uint32(data[9])
	if off < 0x76 || off > len(data) {
		return Segment{}, errors.New("memmap: bad SID data offset")
	}
	n := len(data) - off
	if load == 0 {
		if n < 2 {
			return Segment{}, errors.New("memmap: SID file has no data")
		}
		load = uint32(data[off]) | uint32(data[off+1])<<8
		n -= 2
	}
	if n <= 0 || load+uint32(n) > 0x10000 {
		return Segment{}, errors.New("memmap: SID data does not fit in memory")
	}
	base := path.Base(strings.ReplaceAll(name, `\`, "/"))
	init, play := uint16(data[10])<<8|uint16(data[11]), uint16(data[12])<<8|uint16(data[13])
	if init == 0 {
		init = uint16(load)
	}
	return Segment{Name: base, Kind: KindMusic, Start: load, End: load + uint32(n), Tune: true, Init: init, Play: play}, nil
}
