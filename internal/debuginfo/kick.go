package debuginfo

import (
	"bytes"
	"encoding/xml"
	"io"
)

// maxXMLDepth bounds the nesting of a KickAssembler dump; the real files are
// 3 levels deep.
const maxXMLDepth = 16

// ParseKickDebugDump reads the file KickAssembler writes with -debugdump (the
// C64Debugger source-level format):
//
//	<C64debugger version="1.0">
//	  <Sources>
//	    0,/path/main.asm
//	  </Sources>
//	  <Segment name="Default" values="start,end,file_index,line1,col1,line2,col2">
//	    $0810,$0812,0,3,5,3,12
//	  </Segment>
//	</C64debugger>
//
// Segments hold <Block> elements with the same rows; each block is reported
// as a segment under its own name. Verified against KickAssembler 5.25
// (testdata/real/kick.dbg): the real file has "values" attributes on
// <Sources>, a <Segment> of <Block>s (Basic, Code, Data, Default), the first
// source is the virtual "KickAss.jar:/include/autoinclude.asm", and there are
// <Labels>, <Breakpoints> and <Watchpoints> sections (not read: the labels
// come from -vicesymbols). Lines and columns are 1-based. The end address is read as inclusive, as in the
// C64Debugger files; a row whose fields are not numbers, or whose file index
// is unknown, is dropped. Lines and columns are taken as 1-based.
func (b *Builder) ParseKickDebugDump(data []byte) {
	type row struct {
		start, end, file, line, col int64
	}
	var rows []row
	sources := map[int64]string{}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	var stack []string
	var segName string
	var segMin, segMax int64 = 1 << 30, -1
	flushSeg := func() {
		if segName != "" && segMax >= 0 {
			b.AddSegment(Segment{Name: segName, Start: uint32(segMin), Size: uint32(segMax-segMin) + 1})
		}
		segName, segMin, segMax = "", 1<<30, -1
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			if err != io.EOF {
				b.Warn("KickAssembler debug dump: " + err.Error())
			}
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if len(stack) >= maxXMLDepth {
				b.Warn("KickAssembler debug dump: nested too deeply")
				goto done
			}
			stack = append(stack, t.Name.Local)
			if t.Name.Local == "Segment" || t.Name.Local == "Block" {
				// A block is a named part of the memory map (Basic, Code, ...), so
				// it becomes the segment; the enclosing "Default" is only its holder.
				flushSeg()
				for _, a := range t.Attr {
					if a.Name.Local == "name" && len(a.Value) <= maxName {
						segName = a.Value
					}
				}
			}
		case xml.EndElement:
			if t.Name.Local == "Segment" || t.Name.Local == "Block" {
				flushSeg()
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) == 0 {
				continue
			}
			switch stack[len(stack)-1] {
			case "Sources":
				eachLine(t, func(_ int, line []byte) bool {
					idx, name, ok := bytes.Cut(line, []byte(","))
					if n, good := parseNumber(idx); ok && good && n >= 0 && len(sources) < MaxFiles {
						sources[n] = string(trimSpace(name))
					}
					return true
				})
			case "Segment", "Block":
				eachLine(t, func(_ int, line []byte) bool {
					f, ok := kickRow(line)
					if !ok || len(rows) >= MaxEntries {
						return true
					}
					if f[0] < 0 || f[1] < f[0] || f[0] > 0xFFFF {
						return true
					}
					rows = append(rows, row{f[0], f[1], f[2], f[3], f[4]})
					segMin, segMax = min(segMin, f[0]), min(max(segMax, f[1]), 0xFFFF)
					return true
				})
			}
		}
	}
done:
	for _, r := range rows {
		name, ok := sources[r.file]
		if !ok || bytes.Contains([]byte(name), []byte(".jar:/")) || r.start < 0 || r.end < r.start || r.start > 0xFFFF {
			continue
		}
		b.AddLine(Line{File: name, Line: int(r.line), Col: int(r.col), Start: uint32(r.start), End: uint32(min(r.end+1, 0x10000))})
	}
}

// kickRow parses "start,end,file,line1,col1[,line2,col2]" into start, end,
// file, line1, col1.
func kickRow(line []byte) (f [5]int64, ok bool) {
	line = trimSpace(line)
	for i := 0; i < len(f); i++ {
		field, rest, _ := bytes.Cut(line, []byte(","))
		n, good := parseNumber(field)
		if !good {
			return f, false
		}
		f[i], line = n, rest
	}
	return f, true
}
