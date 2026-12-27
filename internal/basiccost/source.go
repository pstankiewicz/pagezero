package basiccost

import (
	"pagezero/internal/lang/basic"
	"pagezero/internal/lang/sbasic"
	"pagezero/internal/machine"
)

// Source is a BASIC program as the build sees it: the same dialect and load
// address rules as the built-in compilers (internal/build/builtin), so the
// cost matches the PRG a build writes.
type Source struct {
	// Structured says the source is structured BASIC (.sbas).
	Structured bool
	// Path is the main source as the compiler names it (an absolute path in
	// a project), Rel the name its cells are kept under (project-relative,
	// slashes) for a numbered BASIC file.
	Path, Rel string
	Data      []byte
	Machine   machine.Profile
	// Dialect is the target's dialect ID ("" for the machine's own BASIC or
	// the file's extension); a #dialect line in the source wins.
	Dialect string
	// BasicStart is the target's basic_start (numbered BASIC), 0 for none.
	BasicStart int
	// Structured BASIC: the project folder, the files for include and the
	// project-relative name of a compiler file (ok false leaves it out).
	Root  string
	FS    sbasic.FS
	RelOf func(file string) (string, bool)
	// Defines are the numeric defines of the build profile; structured BASIC
	// replaces the value of a const of the same name, as the build does.
	Defines map[string]int64
}

// Compute is the static cost of a source. For structured BASIC it also
// returns the compiler's result (Files says which sources it read).
func Compute(src Source) (*Static, *sbasic.Result) {
	if src.Structured {
		var d *basic.Dialect
		if src.Dialect != "" {
			d, _ = basic.DialectByID(src.Dialect)
		}
		res, _ := sbasic.Compile(src.Data, sbasic.Options{Dialect: d, Path: src.Path, Root: src.Root, FS: src.FS, Defines: src.Defines, LoadAddress: int(src.Machine.BasicStart)})
		rel := src.RelOf
		if rel == nil {
			rel = func(f string) (string, bool) { return f, true }
		}
		return FromSBAS(&res, src.Machine.BasicStart, rel), &res
	}
	d := basic.DialectForMachine(src.Path, src.Machine)
	if src.Dialect != "" {
		if dd, ok := basic.DialectByID(src.Dialect); ok {
			d = dd
		}
	}
	d = basic.ResolveDialect(src.Data, d)
	load := src.Machine.BasicStart
	if d.IsMachine() {
		load = 0
	}
	if src.BasicStart != 0 {
		load = uint16(src.BasicStart)
	}
	return FromBAS(src.Data, src.Rel, d, load), nil
}
