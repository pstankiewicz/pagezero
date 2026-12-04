package zpasm

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// Bin returns the raw image without a load address (Image, as a copy).
func (r *Result) Bin() []byte {
	return append([]byte(nil), r.Image()...)
}

// ViceLabels returns the labels in the format of the VICE monitor
// ("al C:0810 .name"), as ACME and 64tass write them. Local labels,
// variables and values outside 0 to $ffff are left out.
func (r *Result) ViceLabels() []byte {
	var b bytes.Buffer
	for _, l := range r.Labels {
		if l.Local || l.Value < 0 || l.Value > 0xffff || !validViceName(l.Name) {
			continue
		}
		fmt.Fprintf(&b, "al C:%04x .%s\n", l.Value, l.Name)
	}
	return b.Bytes()
}

func validViceName(s string) bool {
	if s == "" || len(s) > 255 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c <= ' ' || c == 0x7f {
			return false
		}
	}
	return true
}

// DebugFileHeader is the first line of a zpasm debug file.
const DebugFileHeader = "zpasm-debug 1"

// DebugFile returns the debug map: which source line (and which macro or
// loop expansion) each range of addresses came from. The format is plain
// text, one record per line:
//
//	zpasm-debug 1
//	f ID PATH                                  a source file
//	x ID PARENT KIND ITER FILE LINE COL NAME   an expansion (PARENT 0: none)
//	l FILE LINE COL START END EXP [d]          addresses [START,END) in hex
//
// File and expansion ids start at 1. Addresses are the logical ones of the
// program (what the CPU sees), so a !pseudopc block is mapped to where it
// runs. A trailing "d" marks data.
func (r *Result) DebugFile() []byte {
	fileID := map[string]int{}
	var files []string
	fid := func(p string) int {
		if id, ok := fileID[p]; ok {
			return id
		}
		files = append(files, p)
		fileID[p] = len(files)
		return len(files)
	}
	expID := map[*Expansion]int{}
	var exps []*Expansion
	var xid func(e *Expansion) int
	xid = func(e *Expansion) int {
		if e == nil {
			return 0
		}
		if id, ok := expID[e]; ok {
			return id
		}
		xid(e.Parent) // parents get lower ids
		exps = append(exps, e)
		expID[e] = len(exps)
		return len(exps)
	}
	var lines bytes.Buffer
	for i := range r.Items {
		it := &r.Items[i]
		if len(it.Bytes) == 0 {
			continue
		}
		fmt.Fprintf(&lines, "l %d %d %d %x %x %d", fid(it.File), it.Line, it.Col, it.Addr, it.Addr+len(it.Bytes), xid(it.Exp))
		if it.Kind == ItemData {
			lines.WriteString(" d")
		}
		lines.WriteByte('\n')
	}
	var xs bytes.Buffer
	for i, e := range exps {
		parent := 0
		if e.Parent != nil {
			parent = expID[e.Parent]
		}
		fmt.Fprintf(&xs, "x %d %d %s %d %d %d %d %s\n", i+1, parent, e.Kind, e.Iter, fid(e.File), e.Line, e.Col, e.Name)
	}
	var out bytes.Buffer
	out.WriteString(DebugFileHeader + "\n")
	for i, f := range files {
		fmt.Fprintf(&out, "f %d %s\n", i+1, f)
	}
	out.Write(xs.Bytes())
	out.Write(lines.Bytes())
	return out.Bytes()
}

// Describe returns a short text for an expansion chain, for example
// "macro ldax (main.asm:31) > for i #2 (main.asm:40)". It is empty for an item
// that is not in an expansion.
func (it *Item) Describe() string {
	path := it.ExpansionPath()
	if len(path) == 0 {
		return ""
	}
	parts := make([]string, len(path))
	for i, e := range path {
		parts[i] = e.String()
	}
	return strings.Join(parts, " > ")
}

func (e *Expansion) String() string {
	var s string
	switch e.Kind {
	case "macro":
		s = "macro " + e.Name
	case "for":
		s = "for " + e.Name + " #" + strconv.Itoa(e.Iter+1)
	case "rept":
		s = "rept #" + strconv.Itoa(e.Iter+1)
	default:
		s = e.Kind + " #" + strconv.Itoa(e.Iter+1)
	}
	return s + " (" + e.File + ":" + strconv.Itoa(e.Line) + ")"
}
