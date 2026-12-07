package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"
	"unicode/utf16"
)

// This file writes the Windows resources of pagezero.exe (the application
// icon and the version information) as a COFF object file (.syso) that the Go
// linker merges into the executable. It needs no external resource compiler.

// Resource types (RT_*) and the language used for all resources.
const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtVersion   = 16
	langUS      = 0x0409
)

// COFF machine types and the matching "address without image base"
// relocation types.
const (
	machineAMD64 = 0x8664
	machineARM64 = 0xAA64

	relAMD64Addr32NB = 3
	relARM64Addr32NB = 2
)

type resource struct {
	typ, id, lang uint16
	data          []byte
}

// icoEntry is one image of an .ico file.
type icoEntry struct {
	width, height, colors uint8
	planes, bitCount      uint16
	data                  []byte
}

// parseICO reads the directory of an .ico file and the image data of each
// entry.
func parseICO(ico []byte) ([]icoEntry, error) {
	le := binary.LittleEndian
	if len(ico) < 6 || le.Uint16(ico[0:]) != 0 || le.Uint16(ico[2:]) != 1 {
		return nil, fmt.Errorf("not an .ico file")
	}
	n := int(le.Uint16(ico[4:]))
	if n == 0 || len(ico) < 6+16*n {
		return nil, fmt.Errorf("truncated .ico directory")
	}
	var out []icoEntry
	for i := 0; i < n; i++ {
		e := ico[6+16*i:]
		size, off := int(le.Uint32(e[8:])), int(le.Uint32(e[12:]))
		if off < 0 || size < 0 || off+size > len(ico) {
			return nil, fmt.Errorf("icon %d points outside the file", i)
		}
		out = append(out, icoEntry{
			width: e[0], height: e[1], colors: e[2],
			planes: le.Uint16(e[4:]), bitCount: le.Uint16(e[6:]),
			data: ico[off : off+size],
		})
	}
	return out, nil
}

// iconResources turns an .ico file into the RT_ICON resources (one per
// image, ids from 1) and the RT_GROUP_ICON resource (id 1) that refers to
// them.
func iconResources(ico []byte) ([]resource, error) {
	entries, err := parseICO(ico)
	if err != nil {
		return nil, err
	}
	var res []resource
	var group bytes.Buffer
	le := binary.LittleEndian
	put := func(v any) { _ = binary.Write(&group, le, v) }
	put(uint16(0))
	put(uint16(1))
	put(uint16(len(entries)))
	for i, e := range entries {
		id := uint16(i + 1)
		res = append(res, resource{typ: rtIcon, id: id, lang: langUS, data: e.data})
		// GRPICONDIRENTRY: like ICONDIRENTRY but with a 16-bit id instead
		// of the file offset.
		put(e.width)
		put(e.height)
		put(e.colors)
		put(uint8(0))
		put(e.planes)
		put(e.bitCount)
		put(uint32(len(e.data)))
		put(id)
	}
	res = append(res, resource{typ: rtGroupIcon, id: 1, lang: langUS, data: group.Bytes()})
	return res, nil
}

// versionInfo describes the contents of the RT_VERSION resource.
type versionInfo struct {
	file, product [4]uint16 // numeric versions
	strings       [][2]string
}

// parseVersion4 turns "0.3.0-dev+x" into 0,3,0,0.
func parseVersion4(v string) [4]uint16 {
	var out [4]uint16
	n, cur, have := 0, 0, false
	for _, ch := range numericVersion(v) + "." {
		if ch >= '0' && ch <= '9' {
			cur = cur*10 + int(ch-'0')
			if cur > 0xFFFF {
				cur = 0xFFFF
			}
			have = true
			continue
		}
		if have && n < 4 {
			out[n] = uint16(cur)
			n++
		}
		cur, have = 0, false
	}
	return out
}

func utf16z(s string) []byte {
	u := append(utf16.Encode([]rune(s)), 0)
	b := make([]byte, 2*len(u))
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[2*i:], c)
	}
	return b
}

func align4(b *bytes.Buffer) {
	for b.Len()%4 != 0 {
		b.WriteByte(0)
	}
}

// verNode encodes one node of the version resource tree: wLength,
// wValueLength, wType, the key, padding, the value, then children, each
// aligned to 4 bytes. wLength excludes the padding after the node.
func verNode(key string, valueLen uint16, text bool, value []byte, children ...[]byte) []byte {
	var b bytes.Buffer
	le := binary.LittleEndian
	b.Write([]byte{0, 0}) // wLength, patched below
	_ = binary.Write(&b, le, valueLen)
	typ := uint16(0)
	if text {
		typ = 1
	}
	_ = binary.Write(&b, le, typ)
	b.Write(utf16z(key))
	align4(&b)
	b.Write(value)
	for _, ch := range children {
		align4(&b)
		b.Write(ch)
	}
	out := b.Bytes()
	le.PutUint16(out[0:], uint16(len(out)))
	return out
}

// encode builds the VS_VERSIONINFO structure.
func (v versionInfo) encode() []byte {
	le := binary.LittleEndian
	var fixed bytes.Buffer
	put := func(x uint32) { _ = binary.Write(&fixed, le, x) }
	put(0xFEEF04BD) // signature
	put(0x00010000) // structure version
	put(uint32(v.file[0])<<16 | uint32(v.file[1]))
	put(uint32(v.file[2])<<16 | uint32(v.file[3]))
	put(uint32(v.product[0])<<16 | uint32(v.product[1]))
	put(uint32(v.product[2])<<16 | uint32(v.product[3]))
	put(0x3F)       // file flags mask
	put(0)          // file flags
	put(0x00040004) // VOS_NT_WINDOWS32
	put(1)          // VFT_APP
	put(0)          // subtype
	put(0)          // date
	put(0)

	var strs [][]byte
	for _, kv := range v.strings {
		val := utf16z(kv[1])
		strs = append(strs, verNode(kv[0], uint16(len(val)/2), true, val))
	}
	table := verNode("040904B0", 0, true, nil, strs...)
	stringInfo := verNode("StringFileInfo", 0, true, nil, table)

	var tr [4]byte
	le.PutUint16(tr[0:], langUS)
	le.PutUint16(tr[2:], 0x04B0) // Unicode code page
	translation := verNode("Translation", 4, false, tr[:])
	varInfo := verNode("VarFileInfo", 0, true, nil, translation)

	return verNode("VS_VERSION_INFO", uint16(fixed.Len()), false, fixed.Bytes(), stringInfo, varInfo)
}

// buildSyso returns a COFF object for the machine type that holds the given
// resources in a .rsrc section.
func buildSyso(machine uint16, resources []resource) ([]byte, error) {
	var addr32nb uint16
	switch machine {
	case machineAMD64:
		addr32nb = relAMD64Addr32NB
	case machineARM64:
		addr32nb = relARM64Addr32NB
	default:
		return nil, fmt.Errorf("unsupported machine type %#x", machine)
	}
	sec, relocs := buildResourceSection(resources)

	le := binary.LittleEndian
	const (
		fileHeader    = 20
		sectionHeader = 40
		relocSize     = 10
	)
	rawOff := fileHeader + sectionHeader
	relOff := rawOff + len(sec)
	symOff := relOff + relocSize*len(relocs)

	var b bytes.Buffer
	w16 := func(v uint16) { _ = binary.Write(&b, le, v) }
	w32 := func(v uint32) { _ = binary.Write(&b, le, v) }
	// File header.
	w16(machine)
	w16(1) // sections
	w32(0) // timestamp
	w32(uint32(symOff))
	w32(2) // symbols: the section symbol and its auxiliary record
	w16(0) // optional header size
	w16(0) // characteristics
	// Section header.
	b.Write([]byte(".rsrc\x00\x00\x00"))
	w32(0) // virtual size
	w32(0) // virtual address
	w32(uint32(len(sec)))
	w32(uint32(rawOff))
	w32(uint32(relOff))
	w32(0) // line numbers
	w16(uint16(len(relocs)))
	w16(0)
	w32(0x40000040) // initialized data, readable
	b.Write(sec)
	for _, off := range relocs {
		w32(off)
		w32(0) // symbol 0: the .rsrc section
		w16(addr32nb)
	}
	// Symbol table: the section symbol.
	b.Write([]byte(".rsrc\x00\x00\x00"))
	w32(0)         // value
	w16(1)         // section number
	w16(0)         // type
	b.WriteByte(3) // storage class: static
	b.WriteByte(1) // one auxiliary record
	// Auxiliary section record.
	w32(uint32(len(sec)))
	w16(uint16(len(relocs)))
	w16(0)
	w32(0) // checksum
	w16(0) // section number
	b.WriteByte(0)
	b.Write([]byte{0, 0, 0}) // pad the 18-byte record
	// String table: just its size.
	w32(4)
	return b.Bytes(), nil
}

// buildResourceSection lays out the resource directory tree (type, id,
// language) and the data. It returns the section bytes and the section
// offsets of every field that holds an RVA and so needs a relocation.
func buildResourceSection(resources []resource) ([]byte, []uint32) {
	res := append([]resource(nil), resources...)
	sort.Slice(res, func(i, j int) bool {
		a, b := res[i], res[j]
		if a.typ != b.typ {
			return a.typ < b.typ
		}
		if a.id != b.id {
			return a.id < b.id
		}
		return a.lang < b.lang
	})

	// Group: types, then ids per type, then languages per (type, id).
	type idGroup struct {
		id   uint16
		list []int // indexes into res
	}
	type typeGroup struct {
		typ uint16
		ids []idGroup
	}
	var types []typeGroup
	for i, r := range res {
		if len(types) == 0 || types[len(types)-1].typ != r.typ {
			types = append(types, typeGroup{typ: r.typ})
		}
		t := &types[len(types)-1]
		if len(t.ids) == 0 || t.ids[len(t.ids)-1].id != r.id {
			t.ids = append(t.ids, idGroup{id: r.id})
		}
		g := &t.ids[len(t.ids)-1]
		g.list = append(g.list, i)
	}

	const dirHeader, dirEntry, dataEntry = 16, 8, 16
	// Offsets: root, type directories, id directories, data entries, data.
	off := dirHeader + dirEntry*len(types)
	typeDirOff := make([]int, len(types))
	for i, t := range types {
		typeDirOff[i] = off
		off += dirHeader + dirEntry*len(t.ids)
	}
	idDirOff := make([][]int, len(types))
	for i, t := range types {
		for _, g := range t.ids {
			idDirOff[i] = append(idDirOff[i], off)
			off += dirHeader + dirEntry*len(g.list)
		}
	}
	dataEntryOff := make([]int, len(res))
	for i := range res {
		dataEntryOff[i] = off
		off += dataEntry
	}
	dataOff := make([]int, len(res))
	for i, r := range res {
		off = (off + 3) &^ 3
		dataOff[i] = off
		off += len(r.data)
	}
	total := off

	sec := make([]byte, total)
	le := binary.LittleEndian
	var relocs []uint32
	dir := func(at, n int) {
		// Characteristics, timestamp and version stay zero; all entries are
		// ID entries (not named).
		le.PutUint16(sec[at+14:], uint16(n))
	}
	const subdir = 0x80000000

	dir(0, len(types))
	for i, t := range types {
		e := dirHeader + dirEntry*i
		le.PutUint32(sec[e:], uint32(t.typ))
		le.PutUint32(sec[e+4:], subdir|uint32(typeDirOff[i]))
		dir(typeDirOff[i], len(t.ids))
		for j, g := range t.ids {
			e := typeDirOff[i] + dirHeader + dirEntry*j
			le.PutUint32(sec[e:], uint32(g.id))
			le.PutUint32(sec[e+4:], subdir|uint32(idDirOff[i][j]))
			dir(idDirOff[i][j], len(g.list))
			for k, ri := range g.list {
				e := idDirOff[i][j] + dirHeader + dirEntry*k
				le.PutUint32(sec[e:], uint32(res[ri].lang))
				le.PutUint32(sec[e+4:], uint32(dataEntryOff[ri]))
			}
		}
	}
	for i, r := range res {
		at := dataEntryOff[i]
		le.PutUint32(sec[at:], uint32(dataOff[i])) // RVA: relocated
		relocs = append(relocs, uint32(at))
		le.PutUint32(sec[at+4:], uint32(len(r.data)))
		le.PutUint32(sec[at+8:], 0) // code page
		copy(sec[dataOff[i]:], r.data)
	}
	return sec, relocs
}

// windowsSyso builds the .syso for one Windows architecture from the icon
// file and the version information.
func windowsSyso(goarch string, ico []byte, v versionInfo) ([]byte, error) {
	machine := uint16(0)
	switch goarch {
	case "amd64":
		machine = machineAMD64
	case "arm64":
		machine = machineARM64
	default:
		return nil, fmt.Errorf("unsupported GOARCH %q", goarch)
	}
	res, err := iconResources(ico)
	if err != nil {
		return nil, err
	}
	res = append(res, resource{typ: rtVersion, id: 1, lang: langUS, data: v.encode()})
	return buildSyso(machine, res)
}
