package preview

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"pagezero/internal/debuginfo"
	"pagezero/internal/fsutil"
	"pagezero/internal/m6502"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// Limits of the providers that run another program.
const (
	// ExternalTimeout is how long one run of a tool may take.
	ExternalTimeout = 30 * time.Second
	// MaxToolOutput is the most output kept per step of a tool.
	MaxToolOutput = 256 << 10
	// MaxDebugFile is the largest debug, listing or label file read.
	MaxDebugFile = 8 << 20
	// MaxPRG is the largest program read: the load address and 64 KB.
	MaxPRG = 2 + 0x10000
	// MaxSiblings and MaxSiblingBytes bound the files copied next to a Prog8
	// entry so that its imports resolve.
	MaxSiblings     = 64
	MaxSiblingBytes = 4 << 20
	// maxWindow is the largest address window of one function or line range
	// that is disassembled; a debug file that claims more is clipped.
	maxWindow = 0x4000
)

// Errors of the external providers.
var (
	// ErrNoTool: the program the provider needs is not set up. The error
	// wraps a MissingTool that says which.
	ErrNoTool = errors.New("preview: tool not found")
	// ErrNoProgram: the build made no program.
	ErrNoProgram = errors.New("preview: the tool wrote no usable program")
)

// MissingTool is the error of a provider whose program is not available. It
// matches ErrNoTool.
type MissingTool struct {
	Tool string // "cc65", "oscar64", "llvm-mos", "prog8c"
	Hint string // English text from the toolchain
	// Part says which piece of the tool is missing, when the toolchain
	// knows ("" otherwise): its program, ca65 and ld65, or the cc65 folder.
	Part toolchain.Part
	// Key and Arg are the i18n key and argument of a problem that has its own
	// words (Prog8); Key is "" otherwise.
	Key, Arg string
}

func (e *MissingTool) Error() string { return e.Tool + ": " + e.Hint }

// Is lets errors.Is(err, ErrNoTool) match.
func (e *MissingTool) Is(t error) bool { return t == ErrNoTool }

// ToolSource gives the external providers their programs. Everything comes
// from the user's settings (never from a project file); the functions are
// called on every build, so a change of settings applies at once.
type ToolSource struct {
	// Programs returns the resolved C tools; nil means none.
	Programs func() toolchain.Programs
	// Prog8 returns the resolved Prog8 tools, or the problem (with its i18n Key
	// and Arg) that says why they are missing.
	Prog8 func() (toolchain.Prog8Tools, *toolchain.Diagnostic)
	// MoSpeed returns the resolved MOSpeed tools (jar and java), or the
	// problem that says why they are missing.
	MoSpeed func() (toolchain.MoSpeedTools, *toolchain.Diagnostic)
	// Timeout and MaxOutput bound one run; zero means the defaults above.
	Timeout   time.Duration
	MaxOutput int
}

func (t ToolSource) programs() toolchain.Programs {
	if t.Programs == nil {
		return toolchain.Programs{}
	}
	return t.Programs()
}

func (t ToolSource) runOptions() toolchain.RunOptions {
	o := toolchain.RunOptions{Timeout: t.Timeout, MaxOutput: t.MaxOutput}
	if o.Timeout <= 0 {
		o.Timeout = ExternalTimeout
	}
	if o.MaxOutput <= 0 {
		o.MaxOutput = MaxToolOutput
	}
	return o
}

// workDir is a private temporary folder with the layout of a build: src/ for
// the sources and out/ for what the tools write.
type workDir struct {
	root string // symbolic links resolved, so tool output can be mapped lexically
	src  string
	out  string
}

func newWorkDir() (*workDir, error) {
	d, err := os.MkdirTemp("", "pagezero-preview-")
	if err != nil {
		return nil, err
	}
	if r, err := filepath.EvalSymlinks(d); err == nil {
		d = r
	}
	w := &workDir{root: d, src: filepath.Join(d, "src"), out: filepath.Join(d, "out")}
	for _, p := range []string{w.src, w.out} {
		if err := os.Mkdir(p, 0o700); err != nil {
			os.RemoveAll(d)
			return nil, err
		}
	}
	return w, nil
}

func (w *workDir) close() { os.RemoveAll(w.root) }

// safeName turns the base name of the entry into a file name that is safe to
// hand to a compiler: letters, digits and '_', then ext.
func safeName(entry, ext string) string {
	base := path.Base(strings.ReplaceAll(entry, `\`, "/"))
	base = strings.TrimSuffix(base, path.Ext(base))
	var b strings.Builder
	for i := 0; i < len(base) && b.Len() < 40; i++ {
		c := base[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '_':
			b.WriteByte(c)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		b.WriteString("source")
	}
	return b.String() + ext
}

// realDir returns the folder of the entry inside the project root, when the
// request names the root and the folder is inside it after symbolic links.
func realDir(req Request) (string, bool) {
	root := req.Options["root"]
	if root == "" || !filepath.IsAbs(root) {
		return "", false
	}
	return confinedDir(root, path.Dir(strings.ReplaceAll(req.Entry, `\`, "/")))
}

// confinedDir joins a project-relative slash folder to root and checks that
// the result is an existing folder inside root once symbolic links are
// resolved. A name with "..", a drive letter or a leading slash is refused.
func confinedDir(root, rel string) (string, bool) {
	if rel != "." && project.CheckRelPath(rel) != nil {
		return "", false
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", false
	}
	abs, err := filepath.EvalSymlinks(filepath.Join(realRoot, filepath.FromSlash(rel)))
	if err != nil {
		return "", false
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		return "", false
	}
	r, err := filepath.Rel(realRoot, abs)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(r) {
		return "", false
	}
	return abs, true
}

// includeDirs are the header folders of a C build: the folder of the entry
// and the project's include folders (Options["include"], project-relative,
// one per line, at most 32).
func includeDirs(req Request) []string {
	var out []string
	if d, ok := realDir(req); ok {
		out = append(out, d)
	}
	root := req.Options["root"]
	if root == "" || !filepath.IsAbs(root) {
		return out
	}
	n := 0
	for _, line := range strings.Split(req.Options["include"], "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if n++; n > 32 {
			break
		}
		if d, ok := confinedDir(root, line); ok {
			out = append(out, d)
		}
	}
	return out
}

// newBuilder makes a debug-info builder for a build in w; names in the
// tools' files are relative to dir.
func newBuilder(w *workDir, dir string, skip []string) *debuginfo.Builder {
	return debuginfo.NewBuilder(debuginfo.Resolver{Root: w.root, Dir: dir, FoldCase: project.FoldCase(), Skip: skip})
}

// loadFile reads one debug file into the builder; a missing or oversized
// file becomes a warning.
func loadFile(b *debuginfo.Builder, f debuginfo.Format, p string) {
	if p == "" {
		return
	}
	st, err := os.Stat(p)
	switch {
	case err != nil:
		b.Warn(filepath.Base(p) + ": not written")
	case !st.Mode().IsRegular() || st.Size() > MaxDebugFile:
		b.Warn(filepath.Base(p) + ": not a regular file or too big")
	default:
		b.LoadFile(f, p) // a failure is a warning in the Info
	}
}

// readPRG reads a program: the load address and at most 64 KB.
func readPRG(p string) (load int, data []byte, err error) {
	st, err := os.Stat(p)
	if err != nil {
		return 0, nil, ErrNoProgram
	}
	if !st.Mode().IsRegular() || st.Size() < 3 || st.Size() > MaxPRG {
		return 0, nil, ErrNoProgram
	}
	b, err := fsutil.ReadRegular(p)
	if err != nil {
		return 0, nil, err
	}
	return int(b[0]) | int(b[1])<<8, b[2:], nil
}

// addDiags adds the toolchain's diagnostics to a listing, naming the temp
// copy of the entry as the entry.
func addDiags(l *Listing, ds []toolchain.Diagnostic, tmpEntry, entry string) {
	for _, d := range ds {
		file := d.File
		if file == tmpEntry {
			file = entry
		}
		l.AddDiag(diagText(file, d.Line, d.Message), d.Severity == toolchain.Error)
	}
}

// window is a stretch of addresses to show, with the name of the function it
// is (when known).
type window struct {
	start, end uint32 // [start, end)
	name       string
}

// FuncStat is the size and the static cycle count of one function of a
// compiled listing. The cycles add up every instruction once (a loop counts
// as written, not as run), so they compare compilers but are not a timing.
type FuncStat struct {
	Name      string
	Addr      int
	Bytes     int
	MinCycles int
	MaxCycles int
}

// codeWindows picks the addresses to show: the ranges of the lines of the
// entry file, widened to the whole function that holds them. Windows are
// sorted, clipped to the program and do not overlap.
func codeWindows(info *debuginfo.Info, entryRel string, lo, hi uint32) []window {
	var ws []window
	for _, lr := range info.LineRanges() {
		if lr.File != entryRel || lr.Data || lr.End <= lr.Start {
			continue
		}
		w := window{start: lr.Start, end: lr.End}
		if fn, ok := info.FunctionAt(uint16(lr.Start)); ok {
			e := uint32(fn.End)
			if e == 0 {
				e = 0x10000
			}
			if uint32(fn.Start) <= lr.Start && e > lr.Start && e-uint32(fn.Start) <= maxWindow {
				w = window{start: uint32(fn.Start), end: max(e, lr.End), name: fn.Name}
			}
		}
		ws = append(ws, w)
	}
	sort.SliceStable(ws, func(i, j int) bool { return ws[i].start < ws[j].start })
	var out []window
	for _, w := range ws {
		w.start, w.end = max(w.start, lo), min(w.end, hi)
		if w.end <= w.start {
			continue
		}
		if w.end-w.start > maxWindow {
			w.end = w.start + maxWindow
		}
		if n := len(out); n > 0 && (w.start < out[n-1].end || w.start == out[n-1].end && w.name == "" && out[n-1].name == "") {
			if w.end > out[n-1].end {
				out[n-1].end = w.end
			}
			if out[n-1].name != w.name {
				out[n-1].name = ""
			}
			continue
		}
		out = append(out, w)
	}
	return out
}

// fillListing disassembles the windows of the program and attaches
// the source line of every instruction.
//
// The compilers write assembly text, but only the linked program has final
// addresses and bytes, and only the debug information maps them to lines, so
// the rows are the disassembly of the program, with the program's own
// symbols (cc65 keeps its Lxxxx labels in the dbg file) and a made-up
// ".Lxxxx" label for every other branch target inside a window.
func fillListing(ctx context.Context, l *Listing, info *debuginfo.Info, load int, mem []byte, entryRel, entry string) error {
	l.Start, l.End, l.SummaryBytes = load, load+len(mem), len(mem)
	for _, w := range info.Warnings {
		l.AddDiag(w, false)
	}
	for _, w := range codeWindows(info, entryRel, uint32(load), uint32(load+len(mem))) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !addWindow(ctx, l, info, mem, load, w, entryRel, entry) {
			break
		}
	}
	l.Index()
	return ctx.Err()
}

// symName is the name of the program's symbol at an address. ld65 exports
// its own constants (__HEADER_FILEOFFS__ = 2 and the like) under the
// addresses of real zero page variables; those are skipped.
func symName(info *debuginfo.Info, a uint16) (string, bool) {
	for _, s := range info.SymbolsAt(a) {
		if s.Name != "" && !(strings.HasPrefix(s.Name, "__") && strings.HasSuffix(s.Name, "__")) {
			return s.Name, true
		}
	}
	return "", false
}

func addWindow(ctx context.Context, l *Listing, info *debuginfo.Info, mem []byte, load int, w window, entryRel, entry string) bool {
	code := mem[int(w.start)-load : int(w.end)-load]
	// Names: the program's symbols first, then one for every branch target in
	// the window.
	local := map[uint16]string{}
	for _, in := range m6502.Disassemble(code, uint16(w.start), len(code), nil) {
		if in.Data || !in.HasTarget {
			continue
		}
		t := uint32(in.Target)
		if t < w.start || t >= w.end {
			continue
		}
		if in.Op.Mode == m6502.Relative || in.Op.Mnemonic == "JMP" {
			if _, ok := symName(info, in.Target); !ok {
				local[in.Target] = ".L" + hex4(int(in.Target))[1:]
			}
		}
	}
	name := func(a uint16) (string, bool) {
		if n, ok := symName(info, a); ok {
			return n, true
		}
		n, ok := local[a]
		return n, ok
	}
	startRows := len(l.Rows)
	for i, in := range m6502.Disassemble(code, uint16(w.start), len(code), name) {
		if i&0xff == 0 && ctx.Err() != nil {
			return false
		}
		addr := int(in.Addr)
		file, line := "", 0
		if loc, ok := info.LineAt(in.Addr); ok && loc.File == entryRel && !loc.Data {
			file, line = entry, loc.Line
		}
		label, has := name(in.Addr)
		if !has && uint32(in.Addr) == w.start && w.name != "" {
			label, has = w.name, true
		}
		if has {
			if !l.Add(Row{Kind: KindHeader, Addr: addr, Text: label + ":", File: file, Line: line}) {
				return false
			}
		}
		r := Row{Addr: addr, Bytes: capBytes(append([]byte(nil), in.Bytes[:in.Size]...)), Size: in.Size, Text: in.Text, File: file, Line: line}
		if !in.Data && in.HasTarget && (in.Op.Mnemonic == "JSR" || in.Op.Mnemonic == "JMP") {
			if n, ok := symName(info, in.Target); ok && isRuntimeName(n) {
				r.Runtime = n
			}
		}
		if in.Data {
			r.Kind = KindData
		} else {
			r.Kind, r.Cycles, r.Extra = KindInstr, int(in.Op.Cycles), in.Op.Extra
		}
		if !l.Add(r) {
			return false
		}
	}
	if w.name != "" && len(l.Rows) > startRows {
		s := SumSpan(l, startRows, len(l.Rows)-1)
		l.Funcs = append(l.Funcs, FuncStat{Name: w.name, Addr: int(w.start), Bytes: int(w.end - w.start), MinCycles: s.MinCycles, MaxCycles: s.MaxCycles})
	}
	return true
}

// writeEntry writes the entry source (the open buffer, not the disk file)
// into dir under name.
func writeEntry(req Request, dir, name string) (string, error) {
	data, err := readEntry(req)
	if err != nil {
		return "", err
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		return "", fmt.Errorf("preview: %w", err)
	}
	return p, nil
}
