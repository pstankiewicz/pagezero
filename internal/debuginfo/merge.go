package debuginfo

import "sort"

// Part is the debug information of one program placed in a cartridge: the
// bank it was placed in and the number of bytes the program was moved up from
// the load address it was built for (0 when it sits where it was built).
type Part struct {
	Info  *Info
	Bank  int
	Shift int
}

// maxMergeBankRank is the number of banks that keep their own priority in
// Merge; further banks tie with the last one.
const maxMergeBankRank = 31

// Merge makes one Info of the programs of a cartridge. Addresses are those the
// CPU sees them at. Banks share addresses, and an address has one line: where
// two programs cover the same address the lower bank wins (then the one listed
// first), whatever their ranges. A debugger cannot know which bank is
// switched in, so an address of a switched-out bank shows the line of the
// lowest bank that has code there.
//
// Parts without an Info are skipped; nil is returned when none is left.
func Merge(parts []Part) *Info {
	var ps []Part
	for _, p := range parts {
		if p.Info != nil {
			ps = append(ps, p)
		}
	}
	if len(ps) == 0 {
		return nil
	}
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].Bank < ps[j].Bank })

	out := &Info{fileIdx: map[string]int{}, fold: ps[0].Info.fold, vias: []string{""}}
	viaIdx := map[string]int32{}
	shift := func(a uint32, by int) (uint32, bool) {
		v := int64(a) + int64(by)
		if v < 0 || v > 0x10000 {
			return 0, false
		}
		return uint32(v), true
	}
	for _, p := range ps {
		in := p.Info
		rank := min(p.Bank, maxMergeBankRank)
		files := make([]int32, len(in.files))
		for i, f := range in.files {
			k := out.key(f)
			id, ok := out.fileIdx[k]
			if !ok {
				if len(out.files) >= MaxFiles {
					files[i] = -1
					continue
				}
				id = len(out.files)
				out.files = append(out.files, f)
				out.fileIdx[k] = id
			}
			files[i] = int32(id)
		}
		vias := make([]int32, len(in.vias))
		for i, v := range in.vias {
			if i == 0 || v == "" {
				continue
			}
			id, ok := viaIdx[v]
			if !ok && len(out.vias) < MaxRecords {
				id = int32(len(out.vias))
				out.vias = append(out.vias, v)
				viaIdx[v] = id
				ok = true
			}
			if ok {
				vias[i] = id
			}
		}
		for _, e := range in.ents {
			if len(out.ents) >= MaxEntries {
				out.Warnings = appendWarn(out.Warnings, "too many source line ranges: the rest is ignored")
				break
			}
			if int(e.file) >= len(files) || files[e.file] < 0 {
				continue
			}
			s, ok1 := shift(e.start, p.Shift)
			en, ok2 := shift(e.end, p.Shift)
			if !ok1 || !ok2 || s >= en || s >= 0x10000 {
				continue
			}
			n := e
			n.start, n.end, n.file = s, en, files[e.file]
			n.via = vias[e.via]
			n.seq = int32(len(out.ents))
			// A lower bank beats a higher one; inside a bank the programs
			// keep their own priorities (0 to 2 in practice).
			n.prio = int8(max(0, min(int(e.prio), 2)) + 3*(maxMergeBankRank-rank))
			out.ents = append(out.ents, n)
		}
		for _, s := range in.syms {
			if a, ok := shift(uint32(s.Addr), p.Shift); ok && a < 0x10000 && len(out.syms) < MaxSymbols {
				s.Addr = uint16(a)
				out.syms = append(out.syms, s)
			}
		}
		for _, s := range in.segs {
			if a, ok := shift(s.Start, p.Shift); ok && a < 0x10000 && len(out.segs) < MaxRecords {
				s.Start = a
				out.segs = append(out.segs, s)
			}
		}
		for _, f := range in.Functions {
			s, ok1 := shift(uint32(f.Start), p.Shift)
			e, ok2 := shift(endOf(f.End), p.Shift)
			if ok1 && ok2 && s < 0x10000 {
				out.Functions = append(out.Functions, Function{Name: f.Name, Start: uint16(s), End: uint16(e)})
			}
		}
		for _, v := range in.Variables {
			if a, ok := shift(uint32(v.Addr), p.Shift); ok && a < 0x10000 {
				v.Addr = uint16(a)
				out.Variables = append(out.Variables, v)
			}
		}
		for _, l := range in.Locals {
			if l.HasAddr {
				a, ok := shift(uint32(l.Addr), p.Shift)
				if !ok || a >= 0x10000 {
					continue
				}
				l.Addr = uint16(a)
			}
			out.Locals = append(out.Locals, l)
		}
		for _, w := range in.Warnings {
			out.Warnings = appendWarn(out.Warnings, w)
		}
	}
	sort.SliceStable(out.Functions, func(i, j int) bool { return out.Functions[i].Start < out.Functions[j].Start })
	sort.SliceStable(out.Variables, func(i, j int) bool { return out.Variables[i].Addr < out.Variables[j].Addr })
	sort.SliceStable(out.syms, func(i, j int) bool { return out.syms[i].Addr < out.syms[j].Addr })
	sort.SliceStable(out.segs, func(i, j int) bool { return out.segs[i].Start < out.segs[j].Start })
	out.byName = make(map[string][]int32, len(out.syms))
	for i, s := range out.syms {
		out.byName[s.Name] = append(out.byName[s.Name], int32(i))
	}
	out.indexLines()
	return out
}

func endOf(end uint16) uint32 {
	if end == 0 {
		return 0x10000
	}
	return uint32(end)
}

func appendWarn(w []string, msg string) []string {
	if len(w) >= maxWarnings {
		return w
	}
	return append(w, msg)
}
