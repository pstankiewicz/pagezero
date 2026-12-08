package asmtest

import (
	"errors"

	"pagezero/internal/debuginfo"
	"pagezero/internal/zpasm"
)

// FromZPAsm makes the Program of a built-in assembly: its memory image and
// all its symbols (labels and constants). r must have assembled without
// errors.
func FromZPAsm(r *zpasm.Result) Program {
	vals := make(map[string][]int64, len(r.Labels))
	for _, l := range r.Labels {
		vals[l.Name] = addDistinct(vals[l.Name], l.Value)
	}
	return Program{
		Load:   uint16(r.Start),
		Data:   r.Image(),
		Lookup: func(name string) []int64 { return vals[name] },
	}
}

// ErrPRG is returned by FromPRG for a file that is not a program file.
var ErrPRG = errors.New("not a C64 program file")

// FromPRG makes the Program of a program file that another assembler wrote,
// with the labels its build left (read from its label, listing or debug
// file). info may be nil: then only addresses work in the tests.
func FromPRG(prg []byte, info *debuginfo.Info) (Program, error) {
	if len(prg) < 3 || len(prg) > 0x10002 {
		return Program{}, ErrPRG
	}
	load := uint16(prg[0]) | uint16(prg[1])<<8
	if int(load)+len(prg)-2 > 0x10000 {
		return Program{}, ErrPRG
	}
	p := Program{Load: load, Data: prg[2:]}
	if info != nil {
		p.Lookup = func(name string) []int64 {
			var out []int64
			for _, s := range info.LookupAll(name) {
				out = addDistinct(out, int64(s.Addr))
			}
			return out
		}
	}
	return p, nil
}

// addDistinct adds v when it is new. Two values are enough to know that a
// name is ambiguous, so a list never grows past two: linear in the labels.
func addDistinct(vs []int64, v int64) []int64 {
	if len(vs) >= 2 {
		return vs
	}
	for _, x := range vs {
		if x == v {
			return vs
		}
	}
	return append(vs, v)
}
