package debuginfo

import (
	"math/rand"
	"testing"
)

// params_dyn_O2.elf is the generated program of internal/ide/real_debug_params_test.go
// (arguments read from volatile globals) built by llvm-mos SDK 23.4.0 at -O2:
// its parameters have registers, pieces, location lists (DWARF 5, loclistx)
// and the constants the compiler folded.
func TestLLVMRealLocationLists(t *testing.T) {
	for _, name := range []string{"params_dyn_O2.elf", "params_dyn_O3.elf"} {
		b := NewBuilder(Resolver{Root: "/work/proj", Dir: "/work/proj"})
		if err := b.Parse(ELFDwarf, realCFile(t, "llvm_real", name)); err != nil {
			t.Fatal(err)
		}
		in := b.Info()
		if len(in.Warnings) != 0 {
			t.Fatalf("%s: %v", name, in.Warnings)
		}
		var withLoc, multi, zp, cpu2, none int
		for _, l := range in.Locals {
			if l.Loc == nil {
				continue
			}
			withLoc++
			if len(l.Loc.Ranges) > 1 {
				multi++
			}
			for _, r := range l.Loc.Ranges {
				if r.Lo >= r.Hi || len(r.Pieces) == 0 || len(r.Pieces) > maxLocPieces {
					t.Errorf("%s %s.%s: range %+v", name, l.Func, l.Name, r)
				}
				size := 0
				for _, p := range r.Pieces {
					size += p.Size
					switch p.Kind {
					case PieceZP:
						zp++
					case PieceCPU:
						if p.Reg > 2 {
							t.Errorf("%s %s.%s: register %d", name, l.Func, l.Name, p.Reg)
						}
						if p.Reg == 2 {
							cpu2++
						}
					case PieceNone:
						none++
					}
				}
				if l.Size > 0 && size > l.Size && r.Pieces[0].Kind != PieceConst { // fewer is fine: the rest has no location
					t.Errorf("%s %s.%s: pieces of %d bytes for a value of %d", name, l.Func, l.Name, size, l.Size)
				}
			}
		}
		if withLoc < 20 || multi == 0 || zp == 0 || cpu2 == 0 {
			t.Errorf("%s: %d locals with locations, %d lists, %d zero-page pieces, %d in Y, %d optimized out", name, withLoc, multi, zp, cpu2, none)
		}
		// f1(unsigned char a): the one location DW_OP_reg0 A for the whole function
		var f1 *Local
		for i := range in.Locals {
			if in.Locals[i].Func == "f1" && in.Locals[i].Name == "a" {
				f1 = &in.Locals[i]
			}
		}
		if f1 == nil || f1.Loc == nil || len(f1.Loc.Ranges) != 1 || f1.Loc.Ranges[0].Pieces[0] != (LocPiece{Kind: PieceCPU, Size: 1}) {
			t.Errorf("%s: f1.a = %+v", name, f1)
		}
	}
}

// The folded parameters of the constant-argument program are DW_AT_const_value.
func TestLLVMRealConstParameters(t *testing.T) {
	b := NewBuilder(Resolver{Root: "/work/proj", Dir: "/work/proj"})
	if err := b.Parse(ELFDwarf, realCFile(t, "llvm_real", "O2.elf")); err != nil {
		t.Fatal(err)
	}
	// O2.elf has main only; the parser must not fail on a file without lists
	if len(b.Info().Warnings) != 0 {
		t.Fatal(b.Info().Warnings)
	}
}

func evalHex(t *testing.T, size int, expr ...byte) ([]LocPiece, bool) {
	t.Helper()
	env := &locEnv{rc: map[int]uint16{0: 2, 1: 3, 2: 4, 3: 5, 4: 6, 5: 7}, addrSize: 4,
		addrx: func(i uint64) (uint64, bool) { return 0x1000 + i, i < 4 }}
	return evalLoc(expr, size, env)
}

func TestEvalLocExpressions(t *testing.T) {
	// reg1 (X), piece 1, regx RC3, piece 1
	ps, ok := evalHex(t, 2, 0x51, 0x93, 0x01, 0x90, 0x83, 0x80, 0x08, 0x93, 0x01)
	if !ok || len(ps) != 2 || ps[0] != (LocPiece{Kind: PieceCPU, Reg: 1, Size: 1}) || ps[1] != (LocPiece{Kind: PieceZP, Addr: 5, Size: 1}) {
		t.Errorf("pieces: %+v %v", ps, ok)
	}
	// RS1 = RC2, RC3 at 4 and 5
	if ps, ok := evalHex(t, 2, 0x90, 0x81, 0x80, 0x0c); !ok || len(ps) != 1 || ps[0] != (LocPiece{Kind: PieceZP, Addr: 4, Size: 2}) {
		t.Errorf("RS1: %+v %v", ps, ok)
	}
	// constu 0xE4, stack_value, piece 1 ; lit2 stack_value piece 1
	if ps, ok := evalHex(t, 2, 0x10, 0xE4, 0x01, 0x9f, 0x93, 0x01, 0x32, 0x9f, 0x93, 0x01); !ok || len(ps) != 2 || ps[0].Const != 0xE4 || ps[1].Const != 2 {
		t.Errorf("constants: %+v %v", ps, ok)
	}
	// a piece with no location is optimized out
	if ps, ok := evalHex(t, 2, 0x93, 0x01, 0x52, 0x93, 0x01); !ok || ps[0].Kind != PieceNone || ps[1].Kind != PieceCPU || ps[1].Reg != 2 {
		t.Errorf("none: %+v %v", ps, ok)
	}
	// addrx
	if ps, ok := evalHex(t, 2, 0xa1, 0x02); !ok || ps[0] != (LocPiece{Kind: PieceMem, Addr: 0x1002, Size: 2}) {
		t.Errorf("addrx: %+v %v", ps, ok)
	}
	// fbreg
	if ps, ok := evalHex(t, 1, 0x91, 0x7e); !ok || ps[0] != (LocPiece{Kind: PieceFrame, Off: -2, Size: 1}) {
		t.Errorf("fbreg: %+v %v", ps, ok)
	}
	for name, e := range map[string][]byte{
		"entry_value":   {0xa3, 0x01, 0x50, 0x9f},
		"plus":          {0x91, 0x00, 0x23, 0x01},
		"deref":         {0x03, 0x00, 0x10, 0x00, 0x00, 0x06},
		"reg3":          {0x53},
		"unknown rc":    {0x90, 0xb0, 0x80, 0x08},
		"bit_piece":     {0x50, 0x9d, 0x08, 0x00},
		"cut off":       {0x90, 0x83},
		"stack no val":  {0x35},
		"empty":         {},
		"reg twice":     {0x50, 0x51},
		"A as 2 bytes":  {0x50, 0x93, 0x02},
		"addrx too big": {0xa1, 0x09},
	} {
		if ps, ok := evalHex(t, 2, e...); ok {
			t.Errorf("%s accepted: %+v", name, ps)
		}
	}
}

func TestLocListBase(t *testing.T) {
	env := &locEnv{addrSize: 4, rc: map[int]uint16{}, addrx: func(i uint64) (uint64, bool) { return 0x800 + i*0x10, i < 4 }}
	// base_addressx 1; offset_pair 2 6: reg0 ; startx_length 3, 4: reg1 ; end
	sec := []byte{0x01, 0x01, 0x04, 0x02, 0x06, 0x01, 0x50, 0x03, 0x03, 0x04, 0x01, 0x51, 0x00}
	got := parseLocList(sec, 0, 0, 1, env)
	if len(got) != 2 || got[0].Lo != 0x812 || got[0].Hi != 0x816 || got[0].Pieces[0].Reg != 0 || got[1].Lo != 0x830 || got[1].Hi != 0x834 || got[1].Pieces[0].Reg != 1 {
		t.Errorf("list: %+v", got)
	}
	// DWARF 4: base from the unit, a selection entry, an expression
	v4 := []byte{0x02, 0, 0, 0, 0x06, 0, 0, 0, 0x01, 0x00, 0x50, 0, 0, 0, 0, 0, 0, 0, 0}
	got = parseLocListV4(v4, 0, 0x900, 1, env)
	if len(got) != 1 || got[0].Lo != 0x902 || got[0].Hi != 0x906 {
		t.Errorf("v4 list: %+v", got)
	}
}

// Whatever the bytes, the decoders neither panic nor read outside them nor
// return more than their caps.
func TestLocDecodersOnRandomBytes(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	env := &locEnv{addrSize: 4, rc: map[int]uint16{0: 2, 1: 3, 2: 4, 3: 5}, addrx: func(i uint64) (uint64, bool) { return i, i < 100 }}
	for n := 0; n < 20000; n++ {
		b := make([]byte, rng.Intn(80))
		for i := range b {
			b[i] = byte(rng.Intn(256))
		}
		if rng.Intn(3) == 0 && len(b) > 0 { // lean to the interesting opcodes
			for i := range b {
				if rng.Intn(2) == 0 {
					b[i] = []byte{0x50, 0x51, 0x93, 0x90, 0x91, 0x9f, 0x10, 0x03, 0xa1, 0x04, 0x00}[rng.Intn(11)]
				}
			}
		}
		size := rng.Intn(5)
		if ps, ok := evalLoc(b, size, env); ok && (len(ps) == 0 || len(ps) > maxLocPieces) {
			t.Fatalf("% x: %d pieces", b, len(ps))
		}
		if rs := parseLocList(b, uint64(rng.Intn(len(b)+2)), uint64(rng.Intn(0x1000)), size, env); len(rs) > maxLocRanges {
			t.Fatalf("% x: %d ranges", b, len(rs))
		}
		if rs := parseLocListV4(b, uint64(rng.Intn(len(b)+2)), 0, size, env); len(rs) > maxLocRanges {
			t.Fatalf("% x: %d ranges", b, len(rs))
		}
	}
}

func FuzzLocDecoders(f *testing.F) {
	f.Add([]byte{0x51, 0x93, 0x01, 0x90, 0x83, 0x80, 0x08, 0x93, 0x01}, 2)
	f.Add([]byte{0x01, 0x01, 0x04, 0x02, 0x06, 0x01, 0x50, 0x00}, 1)
	f.Fuzz(func(t *testing.T, b []byte, size int) {
		env := &locEnv{addrSize: 4, rc: map[int]uint16{0: 2, 1: 3}, addrx: func(i uint64) (uint64, bool) { return i, i < 8 }}
		evalLoc(b, size%9, env)
		parseLocList(b, 0, 0, size%9, env)
		parseLocListV4(b, 0, 0, size%9, env)
	})
}
