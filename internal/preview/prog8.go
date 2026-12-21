package preview

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/debuginfo"
	"pagezero/internal/fsutil"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// Prog8 previews a Prog8 file: prog8c compiles it in a private temporary
// folder to 64tass assembly (with "; source: file:line" comments), a second
// 64tass run writes the listing with line numbers, and the two together map
// the addresses to .p8 lines (debuginfo.Builder.ParseProg8). The rows are the
// disassembly of the code of the lines of the file.
//
// The other .p8 files of the entry's folder are copied next to it so that its
// %import lines resolve; imports of prog8c's own library need nothing.
// Options["root"] is the project folder, Options["prog8_args"] extra prog8c
// switches one per line (only toolchain.Prog8SafeFlag ones are used). The
// programs come from Tools.Prog8 only.
type Prog8 struct {
	Tools ToolSource
}

// ID implements Provider.
func (Prog8) ID() string { return "prog8" }

// External implements Provider.
func (Prog8) External() bool { return true }

// Handles implements Provider.
func (Prog8) Handles(path string) bool { return langIs("prog8", path) }

// Build implements Provider.
func (p Prog8) Build(ctx context.Context, req Request) (*Listing, error) {
	if p.Tools.Prog8 == nil {
		return nil, &MissingTool{Tool: "prog8c", Part: toolchain.PartTool, Hint: "not set up"}
	}
	tools, problem := p.Tools.Prog8()
	if problem != nil {
		return nil, &MissingTool{Tool: "prog8c", Hint: problem.Message, Key: problem.Key, Arg: problem.Arg}
	}
	if tools.Prog8c == "" || tools.Tass64 == "" || tools.Jar && tools.Java == "" {
		return nil, &MissingTool{Tool: "prog8c", Part: toolchain.PartTool, Hint: "prog8c, 64tass or java is missing"}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	w, err := newWorkDir()
	if err != nil {
		return nil, err
	}
	defer w.close()
	name := safeName(req.Entry, ".p8")
	src, err := writeEntry(req, w.src, name)
	if err != nil {
		return nil, err
	}
	copySiblings(req, w.src, name)

	var args []string
	for _, a := range strings.Split(req.Options["prog8_args"], "\n") {
		if a = strings.TrimSpace(a); toolchain.Prog8SafeFlag(a) {
			args = append(args, a)
		}
	}
	plan, files, err := toolchain.PlanProg8(toolchain.Prog8Request{Source: src, Output: filepath.Join(w.out, "prev.prg"), Args: args}, tools)
	if err != nil {
		return nil, err // not a missing tool: the tools were checked above
	}
	run, runErr := toolchain.Run(ctx, plan, p.Tools.runOptions())

	l := &Listing{}
	entryRel := "src/" + name
	m := toolchain.NewMapper(w.root, files.Dir, project.FoldCase())
	var ds []toolchain.Diagnostic
	for _, st := range run.Steps {
		if !st.Skipped {
			ds = append(ds, toolchain.Prog8Parse(st.Command.Tool, st.Output, m)...)
		}
	}
	addDiags(l, ds, entryRel, req.Entry)
	if runErr != nil {
		return nil, runErr
	}
	if !run.OK {
		if l.Errors == 0 {
			l.AddDiag("prog8c: "+firstLine(run.Output()), true)
		}
		return l, nil
	}

	b := newBuilder(w, filepath.Dir(src), nil)
	if asm, list := readCapped(b, files.Asm), readCapped(b, files.List); asm != nil && list != nil {
		b.ParseProg8(asm, list)
	}
	loadFile(b, debuginfo.VICELabels, files.Vice)
	load, mem, err := readPRG(files.Prg)
	if err != nil {
		return nil, err
	}
	if err := fillListing(ctx, l, b.Info(), load, mem, entryRel, req.Entry); err != nil {
		return nil, err
	}
	return l, nil
}

// readCapped reads a generated file of at most MaxDebugFile bytes; a problem
// becomes a warning of the builder and a nil result.
func readCapped(b *debuginfo.Builder, p string) []byte {
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() || st.Size() > MaxDebugFile {
		b.Warn(filepath.Base(p) + ": not written, or too big")
		return nil
	}
	data, err := fsutil.ReadRegular(p)
	if err != nil {
		b.Warn(filepath.Base(p) + ": " + err.Error())
		return nil
	}
	return data
}

// copySiblings copies the other .p8 files of the entry's folder into dir,
// the open buffers taking the place of the disk files. It stops at
// MaxSiblings files or MaxSiblingBytes bytes; a file that does not fit is
// left out and the compiler reports the missing import.
func copySiblings(req Request, dir, except string) {
	real, ok := realDir(req)
	if !ok || req.Files == nil {
		return
	}
	ents, err := os.ReadDir(real)
	if err != nil {
		return
	}
	rel := strings.TrimSuffix(req.Entry[:len(req.Entry)-len(filepath.Base(req.Entry))], "/")
	rel = strings.ReplaceAll(rel, `\`, "/")
	n, total := 0, 0
	for _, e := range ents {
		fn := e.Name()
		if n >= MaxSiblings || !e.Type().IsRegular() || !strings.EqualFold(filepath.Ext(fn), ".p8") ||
			fn == except || !plainFileName(fn) {
			continue
		}
		data, err := req.Files.ReadFile(joinRel(rel, fn))
		if err != nil || total+len(data) > MaxSiblingBytes {
			continue
		}
		if os.WriteFile(filepath.Join(dir, fn), data, 0o600) == nil {
			n++
			total += len(data)
		}
	}
}

func joinRel(dir, name string) string {
	if dir == "" || dir == "." {
		return name
	}
	return dir + "/" + name
}

// plainFileName accepts names of letters, digits, '_', '-' and '.', not
// starting with '-' or '.'.
func plainFileName(s string) bool {
	if s == "" || len(s) > 100 || s[0] == '-' || s[0] == '.' {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.') {
			return false
		}
	}
	return true
}
