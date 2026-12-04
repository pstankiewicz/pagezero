package ide

import (
	"path"
	"strings"

	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
)

// highLevelExt are the source files whose lines the step commands go by: the
// languages that compile to code, not the assemblers (their lines are single
// instructions, which is what stepping already does) and not BASIC (which has
// its own stepping).
var highLevelExt = map[string]bool{
	".c": true, ".h": true, ".cc": true, ".cpp": true, ".cxx": true, ".hpp": true, ".p8": true,
}

// NewLineTable builds the line table for stepping by source lines from the
// debug information of a build: the address ranges of the lines of C and
// Prog8 files, the first address of each (adjacent ranges of one line count as
// one), and the functions. A build without such lines gives nil.
func NewLineTable(in *debuginfo.Info) *debugger.LineTable {
	if in == nil {
		return nil
	}
	type key struct {
		file string
		line int
	}
	ids := map[key]int{}
	var spans []debugger.LineSpan
	var starts []uint16
	for _, r := range in.LineRanges() {
		if r.Start >= 0x10000 || !highLevelExt[strings.ToLower(path.Ext(r.File))] {
			continue
		}
		k := key{r.File, r.Line}
		id, ok := ids[k]
		if !ok {
			id = len(ids)
			ids[k] = id
		}
		if n := len(spans); n > 0 && spans[n-1].Line == id && spans[n-1].End == r.Start {
			spans[n-1].End = r.End
			continue
		}
		spans = append(spans, debugger.LineSpan{Start: r.Start, End: r.End, Line: id})
		starts = append(starts, uint16(r.Start))
	}
	if len(spans) == 0 {
		return nil
	}
	funcs := make([]debugger.FuncSpan, 0, len(in.Functions))
	for _, f := range in.Functions {
		end := uint32(f.End)
		if end == 0 {
			end = 0x10000
		}
		funcs = append(funcs, debugger.FuncSpan{Start: uint32(f.Start), End: end})
	}
	return debugger.NewLineTable(spans, starts, funcs)
}
