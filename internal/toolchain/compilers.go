package toolchain

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// The supported C compilers. The values are the identifiers used in project
// files and settings.
const (
	CC65    Kind = "cc65"
	LLVMMOS Kind = "llvm-mos"
	Oscar64 Kind = "oscar64"
)

// compilers are the C compiler adapters, in the order Auto picks from.
var compilers = []Adapter{cc65Adapter{}, llvmAdapter{}, oscar64Adapter{}}

// Compilers returns every C compiler adapter in a stable order (cc65,
// llvm-mos, oscar64).
func Compilers() []Adapter { return append([]Adapter(nil), compilers...) }

// CompilerByKind returns the C compiler adapter for k.
func CompilerByKind(k Kind) (Adapter, bool) {
	for _, a := range compilers {
		if a.Kind() == k {
			return a, true
		}
	}
	return nil, false
}

// ParseCompiler converts a project/settings identifier to a C compiler Kind.
func ParseCompiler(s string) (Kind, bool) {
	k := Kind(s)
	_, ok := CompilerByKind(k)
	return k, ok
}

// AvailableCompilers reports which C compilers can be planned with p, in
// adapter order.
func AvailableCompilers(p Programs) []Kind {
	var out []Kind
	for _, a := range compilers {
		if checkCompiler(a.Kind(), p) == nil {
			out = append(out, a.Kind())
		}
	}
	return out
}

// CheckCompiler reports why the C compiler k cannot run with p, or nil.
func CheckCompiler(k Kind, p Programs) error { return checkCompiler(k, p) }

// Part says which piece a CompilerProblem is about.
type Part string

// The pieces a C compiler needs.
const (
	PartTool     Part = "tool"     // the compiler program itself
	PartBinutils Part = "binutils" // ca65 and ld65, which cc65 needs
	PartHome     Part = "home"     // the cc65 data folder (CC65_HOME)
	PartJar      Part = "jar"      // the KickAssembler jar
	PartJava     Part = "java"     // the java program KickAssembler needs
)

// CompilerProblem is why a C compiler or an assembler cannot run. Its text is English; Part
// lets a UI show its own words for the case.
type CompilerProblem struct {
	Kind Kind
	Part Part
	Msg  string
}

func (e *CompilerProblem) Error() string { return e.Msg }

func checkCompiler(k Kind, p Programs) error {
	switch k {
	case CC65:
		if p.CC65 == "" {
			return &CompilerProblem{CC65, PartTool, "cc65 not found: locate it in the Tools window (Tools > Tools and Emulators) or put cc65 in PATH"}
		}
		if p.Ca65 == "" || p.Ld65 == "" {
			return &CompilerProblem{CC65, PartBinutils, "ca65 and ld65 not found: cc65 needs them; locate it in the Tools window (Tools > Tools and Emulators) or put them in PATH"}
		}
		if p.CC65Home == "" {
			return &CompilerProblem{CC65, PartHome, "cc65 data directory not found: locate it in the Tools window (Tools > Tools and Emulators) or CC65_HOME"}
		}
	case LLVMMOS:
		if p.LLVMMOS == "" {
			return &CompilerProblem{LLVMMOS, PartTool, "llvm-mos not found: locate mos-c64-clang in the Tools window (Tools > Tools and Emulators) or put mos-c64-clang in PATH"}
		}
	case Oscar64:
		if p.Oscar64 == "" {
			return &CompilerProblem{Oscar64, PartTool, "oscar64 not found: locate it in the Tools window (Tools > Tools and Emulators) or put oscar64 in PATH"}
		}
	default:
		return fmt.Errorf("unknown C compiler %q", k)
	}
	return nil
}

// SourceType is what a source file of a C target is, judged by its extension.
type SourceType int

// The source types.
const (
	SrcOther SourceType = iota
	SrcC
	SrcCXX
	SrcAsm
)

// ClassifySource tells C, C++ and assembly sources apart. Headers and
// anything else are SrcOther: a header is found through #include and is not
// listed as a source.
func ClassifySource(path string) SourceType {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".c":
		return SrcC
	case ".cc", ".cpp", ".cxx":
		return SrcCXX
	case ".s", ".asm", ".a65":
		return SrcAsm
	}
	return SrcOther
}

// validateC checks what every C compiler needs of a Request. machines are
// the machines the compiler builds for besides the C64.
func (r Request) validateC(machines ...string) error {
	if err := r.validate(); err != nil {
		return err
	}
	if r.Machine != "" && r.Machine != "c64" && !slices.Contains(machines, r.Machine) {
		return fmt.Errorf("machine %q is not supported by this C compiler (c64 only)", r.Machine)
	}
	for _, d := range r.IncludeDirs {
		if !filepath.IsAbs(d) {
			return errors.New("include folders must be absolute")
		}
	}
	for _, s := range r.Sources {
		if ClassifySource(s) == SrcOther {
			return fmt.Errorf("%q is not a C or assembly source (.c, .cc, .cpp, .cxx, .s, .asm, .a65); headers are found through #include", filepath.Base(s))
		}
	}
	return nil
}

// stemNames gives every source a file stem unique among the sources (case
// folded), for the object and generated assembly files named after them.
func stemNames(sources []string) []string {
	used := map[string]int{}
	out := make([]string, len(sources))
	for i, src := range sources {
		stem := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
		key := strings.ToLower(stem)
		name := stem
		if n := used[key]; n > 0 {
			name = fmt.Sprintf("%s-%d", stem, n)
		}
		used[key]++
		out[i] = name
	}
	return out
}

// ---- cc65 ----

type cc65Adapter struct{}

func (cc65Adapter) Kind() Kind   { return CC65 }
func (cc65Adapter) Name() string { return "cc65" }

// Plan compiles each C source to assembly with cc65 (kept in <output>.gen/),
// assembles that and the assembly sources with ca65 (objects in
// <output>.obj/) and links everything with ld65 for the c64 target (cx16 for
// the Commander X16) together with its library. The result is the same
// program cl65 builds, in steps whose output can be told apart.
func (cc65Adapter) Plan(r Request, p Programs) (Plan, error) {
	if err := checkCompiler(CC65, p); err != nil {
		return Plan{}, err
	}
	if err := r.validateC("x16"); err != nil {
		return Plan{}, err
	}
	for _, s := range r.Sources {
		if ClassifySource(s) == SrcCXX {
			return Plan{}, fmt.Errorf("cc65 compiles C only; %q is C++", filepath.Base(s))
		}
	}
	defs, err := sortedDefines(r.Defines)
	if err != nil {
		return Plan{}, err
	}
	b := base(r.Output)
	a := Artifacts{PRG: r.Output, Labels: b + ".lbl", Map: b + ".map"}
	if r.DebugInfo {
		a.DebugInfo = b + ".dbg"
	}
	objDir, genDir := b+".obj", b+".gen"
	names := stemNames(r.Sources)

	target := "c64"
	if r.Machine == "x16" {
		target = "cx16" // cc65's Commander X16 target: 65C02, cx16.h, cx16.lib
	}
	var cflags, asflags []string
	cflags = append(cflags, "-t", target)
	asflags = append(asflags, "-t", target)
	if r.DebugInfo {
		cflags = append(cflags, "-g")
		asflags = append(asflags, "-g")
	}
	switch r.Optimize {
	case OptNone:
	case OptSpeed:
		cflags = append(cflags, "-O", "-Oi", "-Or", "-Os")
	default:
		cflags = append(cflags, "-O")
	}
	for _, d := range r.IncludeDirs {
		cflags = append(cflags, "-I", d)
		asflags = append(asflags, "--include-dir", d)
	}
	cflags = append(cflags, "-I", filepath.Join(p.CC65Home, "include"))
	asflags = append(asflags, "--include-dir", filepath.Join(p.CC65Home, "asminc"))
	for _, d := range defs {
		v := d.name + "=" + strconv.FormatInt(d.value, 10)
		cflags = append(cflags, "-D", v)
		asflags = append(asflags, "-D", v)
	}

	var compile, assemble []Command
	var objects []string
	for i, src := range r.Sources {
		obj := filepath.Join(objDir, names[i]+".o")
		objects = append(objects, obj)
		if ClassifySource(src) == SrcC {
			gen := filepath.Join(genDir, names[i]+".s")
			a.Asm = append(a.Asm, gen)
			compile = append(compile, Command{Path: p.CC65, Args: append(append([]string(nil), cflags...), "-o", gen, src), Dir: r.dir(), Tool: "cc65"})
			assemble = append(assemble, Command{Path: p.Ca65, Args: append(append([]string(nil), asflags...), "-o", obj, gen), Dir: r.dir(), Tool: "ca65", NeedsPrevious: true})
		} else {
			assemble = append(assemble, Command{Path: p.Ca65, Args: append(append([]string(nil), asflags...), "-o", obj, src), Dir: r.dir(), Tool: "ca65"})
		}
	}
	link := []string{
		"-t", target, "--lib-path", filepath.Join(p.CC65Home, "lib"), "--cfg-path", filepath.Join(p.CC65Home, "cfg"),
		"-o", a.PRG, "-Ln", a.Labels, "-m", a.Map,
	}
	if a.DebugInfo != "" {
		link = append(link, "--dbgfile", a.DebugInfo)
	}
	link = append(link, objects...)
	link = append(link, target+".lib")
	steps := append(compile, assemble...)
	steps = append(steps, Command{Path: p.Ld65, Args: link, Dir: r.dir(), Tool: "ld65", NeedsPrevious: true})
	pl := newPlan(CC65, r, a, steps...)
	pl.Dirs = append(pl.Dirs, objDir, genDir)
	return pl, nil
}

// Parse reads cc65, ca65 and ld65 messages ("file(5): Error: text").
func (cc65Adapter) Parse(tool, output string, m Mapper) []Diagnostic {
	return parseCA65Style(tool, output, m)
}

// ---- llvm-mos ----

type llvmAdapter struct{}

func (llvmAdapter) Kind() Kind   { return LLVMMOS }
func (llvmAdapter) Name() string { return "llvm-mos" }

// cxxDriver finds the C++ driver (mos-c64-clang++) next to the C one.
func cxxDriver(c string) (string, error) {
	dir, file := filepath.Split(c)
	ext := filepath.Ext(file)
	stem := strings.TrimSuffix(file, ext)
	if !strings.HasSuffix(stem, "clang") {
		return "", fmt.Errorf("cannot find the C++ driver for %q: its name must end in \"clang\"", file)
	}
	cand := dir + stem + "++" + ext
	if st, err := os.Stat(cand); err != nil || st.IsDir() {
		return "", fmt.Errorf("C++ driver %q not found", cand)
	}
	return cand, nil
}

// Plan compiles and links all sources in one mos-c64-clang run (C and
// assembly files alike: clang assembles .s itself) and then, only when that
// worked, runs the driver once more per C source with -S to keep the
// generated assembly in <output>.gen/. The linker keeps the ELF file with
// the DWARF information next to the PRG as <output>.elf (assumed from the
// llvm-mos SDK; the loader also tries <base>.elf).
func (llvmAdapter) Plan(r Request, p Programs) (Plan, error) {
	if err := checkCompiler(LLVMMOS, p); err != nil {
		return Plan{}, err
	}
	if err := r.validateC(); err != nil {
		return Plan{}, err
	}
	defs, err := sortedDefines(r.Defines)
	if err != nil {
		return Plan{}, err
	}
	driver := p.LLVMMOS
	for _, s := range r.Sources {
		if ClassifySource(s) == SrcCXX {
			if driver, err = cxxDriver(p.LLVMMOS); err != nil {
				return Plan{}, err
			}
			break
		}
	}
	b := base(r.Output)
	genDir := b + ".gen"
	a := Artifacts{PRG: r.Output, ELF: r.Output + ".elf"}

	var flags []string
	switch r.Optimize {
	case OptNone:
		flags = append(flags, "-O0")
	case OptSize:
		flags = append(flags, "-Os")
	case OptSpeed:
		flags = append(flags, "-O3")
	default:
		flags = append(flags, "-O2")
	}
	if r.DebugInfo {
		flags = append(flags, "-g")
	}
	for _, d := range r.IncludeDirs {
		flags = append(flags, "-I", d)
	}
	for _, d := range defs {
		flags = append(flags, "-D"+d.name+"="+strconv.FormatInt(d.value, 10))
	}

	args := append(append([]string(nil), flags...), "-o", r.Output)
	args = append(args, r.Sources...)
	steps := []Command{{Path: driver, Args: args, Dir: r.dir(), Tool: "llvm-mos"}}
	names := stemNames(r.Sources)
	for i, src := range r.Sources {
		if t := ClassifySource(src); t != SrcC && t != SrcCXX {
			continue
		}
		gen := filepath.Join(genDir, names[i]+".s")
		a.Asm = append(a.Asm, gen)
		sargs := append(append([]string(nil), flags...), "-S", "-o", gen, src)
		steps = append(steps, Command{Path: driver, Args: sargs, Dir: r.dir(), Tool: "llvm-mos", NeedsPrevious: true})
	}
	pl := newPlan(LLVMMOS, r, a, steps...)
	pl.Dirs = append(pl.Dirs, genDir)
	return pl, nil
}

// ---- oscar64 ----

type oscar64Adapter struct{}

func (oscar64Adapter) Kind() Kind   { return Oscar64 }
func (oscar64Adapter) Name() string { return "oscar64" }

// oscar64MaxPath is the size of the path buffers in oscar64 (200 bytes,
// including the end mark, in oscar64.cpp and Compiler.cpp).
const oscar64MaxPath = 190

// relTo returns p relative to dir when that is shorter, else p.
func relTo(dir, p string) string {
	if rel, err := filepath.Rel(dir, p); err == nil && len(rel) < len(p) {
		return rel
	}
	return p
}

// Plan runs oscar64 once on all sources. oscar64 writes the PRG, the map, the
// assembly listing (.asm), the VICE labels (.lbl) and, with -g, the JSON
// debug file (.dbj) next to the output, all named after it. Its path buffers
// are small, so paths under the working directory are given relative to it.
func (oscar64Adapter) Plan(r Request, p Programs) (Plan, error) {
	if err := checkCompiler(Oscar64, p); err != nil {
		return Plan{}, err
	}
	if err := r.validateC(); err != nil {
		return Plan{}, err
	}
	for _, s := range r.Sources {
		if ClassifySource(s) == SrcAsm {
			return Plan{}, fmt.Errorf("oscar64 compiles C and C++ only; %q is an assembly file (use inline assembly, or build with cc65 or llvm-mos)", filepath.Base(s))
		}
	}
	defs, err := sortedDefines(r.Defines)
	if err != nil {
		return Plan{}, err
	}
	b := base(r.Output)
	a := Artifacts{PRG: r.Output, Labels: b + ".lbl", Map: b + ".map", Asm: []string{b + ".asm"}}
	if r.DebugInfo {
		a.DebugInfo = b + ".dbj"
	}
	dir := r.dir()
	out := relTo(dir, r.Output)
	args := []string{"-tm=c64", "-tf=prg", "-o=" + out}
	switch r.Optimize {
	case OptNone:
		args = append(args, "-O0")
	case OptSize:
		args = append(args, "-Os")
	case OptSpeed:
		args = append(args, "-O3")
	default:
		args = append(args, "-O1")
	}
	if r.DebugInfo {
		args = append(args, "-g")
	}
	for _, d := range r.IncludeDirs {
		args = append(args, "-i="+relTo(dir, d))
	}
	for _, d := range defs {
		args = append(args, "-d"+d.name+"="+strconv.FormatInt(d.value, 10))
	}
	if len(out) > oscar64MaxPath {
		return Plan{}, fmt.Errorf("the output path is too long for oscar64 (%d bytes, limit %d)", len(out), oscar64MaxPath)
	}
	for _, s := range r.Sources {
		rel := relTo(dir, s)
		if len(rel) > oscar64MaxPath {
			return Plan{}, fmt.Errorf("the path of %q is too long for oscar64", filepath.Base(s))
		}
		args = append(args, rel)
	}
	return newPlan(Oscar64, r, a, Command{Path: p.Oscar64, Args: args, Dir: dir, Tool: "oscar64"}), nil
}
