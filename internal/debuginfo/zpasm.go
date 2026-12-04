package debuginfo

import (
	"bytes"
	"strconv"
)

// maxVia bounds the text of one expansion chain.
const maxVia = 1024

// ParseZPAsmDebug reads the debug file of zpasm, the built-in assembler:
//
//	zpasm-debug 1
//	f 1 main.asm                                  source file 1
//	x 1 0 macro 0 1 31 9 ldax                     expansion 1: macro ldax,
//	                                              called at file 1 line 31 col 9
//	l 1 5 9 80d 80f 1                             lines of file 1, line 5, col 9,
//	                                              addresses [$080d,$080f), in expansion 1
//	l 1 9 5 1000 1004 0 d                         a data line
//
// File names are project-relative (the Resolver's Dir should be the project
// folder). Lines inside macros and loops get the chain of expansions as
// Loc.Via. The loader is linear in the input and bounded like the others.
func (b *Builder) ParseZPAsmDebug(data []byte) {
	files := map[int]string{}
	vias := map[int]string{}
	first := true
	bad := false
	skipped := eachLine(data, func(_ int, line []byte) bool {
		if first {
			first = false
			if string(trimSpace(line)) != "zpasm-debug 1" {
				b.Warn("zpasm debug file: unknown header")
				bad = true
				return false
			}
			return true
		}
		kind, rest := nextField(line)
		switch string(kind) {
		case "f":
			idTxt, name := nextField(rest)
			id, ok := parseDec(idTxt)
			if !ok || len(name) == 0 || len(files) >= MaxFiles {
				return true
			}
			files[id] = string(trimSpace(name))
		case "x":
			var f [8][]byte
			r := rest
			for i := 0; i < 7; i++ {
				f[i], r = nextField(r)
			}
			f[7] = trimSpace(r)
			id, ok1 := parseDec(f[0])
			parent, ok2 := parseDec(f[1])
			iter, ok3 := parseDec(f[3])
			fid, ok4 := parseDec(f[4])
			ln, ok5 := parseDec(f[5])
			if !(ok1 && ok2 && ok3 && ok4 && ok5) || len(vias) >= MaxRecords {
				return true
			}
			text := expansionText(string(f[2]), string(f[7]), iter, files[fid], ln)
			if p := vias[parent]; p != "" {
				text = p + " > " + text
			}
			if len(text) > maxVia {
				text = text[:maxVia]
			}
			vias[id] = text
		case "l":
			var f [6][]byte
			r := rest
			for i := 0; i < 6; i++ {
				f[i], r = nextField(r)
			}
			fid, ok1 := parseDec(f[0])
			ln, ok2 := parseDec(f[1])
			col, ok3 := parseDec(f[2])
			start, ok4 := parseHex(f[3])
			end, ok5 := parseHex(f[4])
			xid, ok6 := parseDec(f[5])
			if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6) {
				return true
			}
			name, ok := files[fid]
			if !ok {
				return true
			}
			b.AddLine(Line{File: name, Line: ln, Col: col, Start: start, End: end,
				Data: bytes.Equal(trimSpace(r), []byte("d")), Via: vias[xid]})
		}
		return true
	})
	if skipped > 0 && !bad {
		b.Warn("zpasm debug file: skipped overlong lines")
	}
}

func expansionText(kind, name string, iter int, file string, line int) string {
	var s string
	switch kind {
	case "macro":
		s = "macro " + name
	case "for":
		s = "for " + name + " #" + strconv.Itoa(iter+1)
	default:
		s = kind + " #" + strconv.Itoa(iter+1)
	}
	return s + " (" + file + ":" + strconv.Itoa(line) + ")"
}
