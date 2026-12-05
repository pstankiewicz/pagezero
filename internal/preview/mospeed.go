package preview

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"pagezero/internal/c64/memmap"
	"pagezero/internal/m6502"
	"pagezero/internal/toolchain"
)

// MoSpeed previews a BASIC file compiled by MOSpeed: the compiler runs in a
// private temporary folder with -generatesrc=true, and the rows are the
// assembly of the program part of its ".dbg" file (the address of every
// assembled line, with the assembly text), with the bytes and cycles taken
// from the program itself. MOSpeed puts "LINE_<n>:" before the code of BASIC
// line n; those labels give the block of each BASIC line, which is mapped to
// the source line by its number (a label-based source, which MOSpeed
// renumbers, has no line map). A JSR or JMP into the C64 ROM is named.
//
// The request names the target's options in Options["mospeed_options"], one
// per line (only toolchain.MoSpeedOption ones are used). The programs come
// from Tools.MoSpeed only. Like the C and Prog8 providers it is external: it
// builds on demand, and live only in a trusted folder.
type MoSpeed struct {
	Tools ToolSource
}

// ID implements Provider.
func (MoSpeed) ID() string { return "mospeed" }

// External implements Provider.
func (MoSpeed) External() bool { return true }

// Handles implements Provider.
func (MoSpeed) Handles(path string) bool { return langIs("basic", path) }

// Chooses implements Chooser: the BASIC provider handles a .bas file unless
// the target asks for MOSpeed.
func (MoSpeed) Chooses(path string, opts map[string]string) bool {
	return langIs("basic", path) && opts["compiler"] == "mospeed"
}

// Limits of the MOSpeed listing.
const (
	// maxMoSpeedEntries is the most ".dbg" lines read.
	maxMoSpeedEntries = 400000
	// maxTailEntries is the most lines kept after the last BASIC line label
	// when no end of the program is found.
	maxTailEntries = 4000
)

// Build implements Provider.
func (p MoSpeed) Build(ctx context.Context, req Request) (*Listing, error) {
	if p.Tools.MoSpeed == nil {
		return nil, &MissingTool{Tool: "mospeed", Part: toolchain.PartTool, Hint: "not set up"}
	}
	tools, problem := p.Tools.MoSpeed()
	if problem != nil {
		return nil, &MissingTool{Tool: "mospeed", Hint: problem.Message, Key: problem.Key, Arg: problem.Arg}
	}
	data, err := readEntry(req)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	w, err := newWorkDir()
	if err != nil {
		return nil, err
	}
	defer w.close()
	src := filepath.Join(w.src, safeName(req.Entry, ".bas"))
	if err := os.WriteFile(src, data, 0o600); err != nil {
		return nil, err
	}
	var args []string
	for _, a := range strings.Split(req.Options["mospeed_options"], "\n") {
		if a = strings.TrimSpace(a); a != "" {
			if _, ok := toolchain.MoSpeedOption(a); ok {
				args = append(args, a)
			}
		}
	}
	plan, files, err := toolchain.PlanMoSpeed(toolchain.MoSpeedRequest{
		Source: src, Output: filepath.Join(w.out, "prev.prg"), Args: args, GenerateSrc: true,
	}, tools)
	if err != nil {
		return nil, err
	}
	run, runErr := toolchain.Run(ctx, plan, p.Tools.runOptions())

	l := &Listing{Tool: "mospeed"}
	lines := toolchain.NewBasicLines(req.Entry, data)
	for _, d := range toolchain.MoSpeedParse(run.Output(), lines) {
		l.AddDiag(diagText(d.File, d.Line, d.Message), d.Severity == toolchain.Error)
	}
	if runErr != nil {
		return nil, runErr
	}
	if !run.OK {
		if l.Errors == 0 {
			l.AddDiag("mospeed: "+firstLine(run.Output()), true)
		}
		return l, nil
	}
	load, mem, err := readPRG(files.PRG)
	if err != nil {
		return nil, err
	}
	l.Start, l.End, l.SummaryBytes = load, load+len(mem), len(mem)
	dbg, ok := readLimited(files.DBG)
	if !ok {
		l.AddDiag("mospeed: no assembly listing was written, or it is too big", false)
		l.Index()
		return l, nil
	}
	mospeedRows(ctx, l, ParseMoSpeedDbg(dbg), load, mem, lines, req.Entry)
	l.Index()
	return l, ctx.Err()
}

// readLimited reads a generated file of at most MaxDebugFile bytes.
func readLimited(p string) ([]byte, bool) {
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() || st.Size() > MaxDebugFile {
		return nil, false
	}
	b, err := os.ReadFile(p)
	return b, err == nil
}

// MoSpeedEntry is one assembled line of MOSpeed's ".dbg" file.
type MoSpeedEntry struct {
	Addr int
	Text string
}

// ParseMoSpeedDbg reads the ".dbg" file MOSpeed writes with -generatesrc:
// one line per assembled line, "<line number>\t.$<hex address>\t<text>". A
// line that does not fit, or has an address over $FFFF, is skipped. LF and
// CRLF both end lines; at most maxMoSpeedEntries are kept.
func ParseMoSpeedDbg(data []byte) []MoSpeedEntry {
	var out []MoSpeedEntry
	s := string(data)
	for len(s) > 0 && len(out) < maxMoSpeedEntries {
		line := s
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			line, s = s[:i], s[i+1:]
		} else {
			s = ""
		}
		line = strings.TrimRight(line, "\r")
		if len(line) > 1024 {
			continue
		}
		_, rest, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		addr, text, ok := strings.Cut(rest, "\t")
		if !ok {
			continue
		}
		addr = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(addr), "."), "$")
		if addr == "" || len(addr) > 4 {
			continue
		}
		n, err := strconv.ParseUint(addr, 16, 16)
		if err != nil {
			continue
		}
		if text = strings.TrimSpace(text); text != "" {
			out = append(out, MoSpeedEntry{Addr: int(n), Text: text})
		}
	}
	return out
}

// lineLabel reads "LINE_<n>:" at the start of an assembled line and returns
// the number and the rest of the line (an instruction on the same line).
func lineLabel(text string) (n int, rest string, ok bool) {
	t, ok := strings.CutPrefix(text, "LINE_")
	if !ok {
		return 0, "", false
	}
	i := 0
	for i < len(t) && t[i] >= '0' && t[i] <= '9' && i < 9 {
		n = n*10 + int(t[i]-'0')
		i++
	}
	if i == 0 || i >= len(t) || t[i] != ':' {
		return 0, "", false
	}
	return n, strings.TrimSpace(t[i+1:]), true
}

// labelOnly reports whether the text is just a label ("FORLOOP0:").
func labelOnly(text string) bool {
	if !strings.HasSuffix(text, ":") || len(text) < 2 {
		return false
	}
	for i := 0; i < len(text)-1; i++ {
		c := text[i]
		if !(c == '_' || c == '.' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

// mospeedRows turns the entries of the program part into rows. The part runs
// from the first entry to the end of the last BASIC line: the entries after
// the last "LINE_<n>:" label stop at the first RTS, at a JSR END or JMP END
// with the RTS after it, at a label that is not the compiler's FORLOOP one
// (the runtime library starts there), or after maxTailEntries.
func mospeedRows(ctx context.Context, l *Listing, es []MoSpeedEntry, load int, mem []byte, lines *toolchain.BasicLines, entry string) {
	lastLine := -1
	for i, e := range es {
		if _, _, ok := lineLabel(e.Text); ok {
			lastLine = i
		}
	}
	file, line := "", 0
	tail := 0
	for i, e := range es {
		if i&0xff == 0 && ctx.Err() != nil {
			return
		}
		text := e.Text
		if n, rest, ok := lineLabel(text); ok {
			file, line = "", 0
			title := "line " + strconv.Itoa(n)
			if ln, ok := lines.Line(n); ok {
				file, line = entry, ln
				title = strconv.Itoa(n) + " " + lines.Text(n)
			}
			if !l.Add(Row{Kind: KindHeader, Addr: e.Addr, Text: title, File: file, Line: line}) {
				return
			}
			if rest == "" {
				continue
			}
			text = rest
		} else if lastLine >= 0 && i > lastLine {
			tail++
			if tail > maxTailEntries || labelOnly(text) && !strings.HasPrefix(text, "FORLOOP") {
				return
			}
		}
		if labelOnly(text) {
			if !l.Add(Row{Kind: KindHeader, Addr: e.Addr, Text: text, File: file, Line: line}) {
				return
			}
			continue
		}
		r := moSpeedRow(es, i, text, load, mem)
		r.File, r.Line = file, line
		if !l.Add(r) {
			return
		}
		if lastLine >= 0 && i > lastLine && endOfProgram(es, i, text) {
			return
		}
	}
}

// endOfProgram reports whether the entry at i ends the program after the
// last BASIC line: an RTS, or a JSR END / JMP END that no RTS follows (when
// one follows, that RTS is the end).
func endOfProgram(es []MoSpeedEntry, i int, text string) bool {
	up := strings.ToUpper(text)
	if up == "RTS" {
		return true
	}
	if up == "JSR END" || up == "JMP END" {
		return i+1 >= len(es) || strings.ToUpper(es[i+1].Text) != "RTS"
	}
	return false
}

// moSpeedRow makes the row of entry i with the instruction text: bytes from
// the program, the size from the next address, cycles when the bytes at the
// address are the mnemonic the text names.
func moSpeedRow(es []MoSpeedEntry, i int, text string, load int, mem []byte) Row {
	e := es[i]
	r := Row{Kind: KindInstr, Addr: e.Addr, Text: text}
	next := -1
	for j := i + 1; j < len(es); j++ {
		if es[j].Addr != e.Addr {
			if es[j].Addr > e.Addr {
				next = es[j].Addr
			}
			break
		}
	}
	off := e.Addr - load
	have := off >= 0 && off < len(mem)
	if strings.HasPrefix(text, ".") {
		r.Kind = KindData
		if have && next > e.Addr {
			end := min(next-load, len(mem))
			r.Size = end - off
			r.Bytes = capBytes(mem[off:end])
		}
		return r
	}
	if !have {
		return r
	}
	op := m6502.Lookup(mem[off])
	size := int(op.Size)
	if next > e.Addr && next-e.Addr != size {
		// What the assembler put here is not the opcode at the address (a
		// pseudo operation or an unknown directive): show its bytes only.
		size = min(next-e.Addr, len(mem)-off)
	} else if !mnemonicIs(text, op) || off+size > len(mem) {
		size = min(max(next-e.Addr, 1), len(mem)-off)
	} else {
		r.Cycles, r.Extra = int(op.Cycles), op.Extra
		if (op.Mnemonic == "JSR" || op.Mnemonic == "JMP") && op.Size == 3 {
			t := int(mem[off+1]) | int(mem[off+2])<<8
			if rom := romName(t); rom != "" {
				r.Note = rom
			}
		}
	}
	r.Size = size
	r.Bytes = capBytes(append([]byte(nil), mem[off:off+size]...))
	return r
}

// mnemonicIs reports whether the instruction text (after an optional label)
// starts with the mnemonic of op.
func mnemonicIs(text string, op m6502.Opcode) bool {
	if i := strings.IndexByte(text, ':'); i >= 0 && !strings.ContainsAny(text[:i], " \t") {
		text = strings.TrimSpace(text[i+1:])
	}
	w := text
	if i := strings.IndexAny(text, " \t"); i >= 0 {
		w = text[:i]
	}
	return strings.EqualFold(w, op.Mnemonic) || op.Alias != "" && strings.EqualFold(w, op.Alias)
}

// romName names a call target in the BASIC or KERNAL ROM ("" for any other
// address): the KERNAL jump table and the known routines by name.
func romName(a int) string {
	if a < 0xA000 || a >= 0xC000 && a < 0xE000 || a > 0xFFFF {
		return ""
	}
	name, _ := memmap.Describe(uint16(a))
	if name == "" || strings.HasSuffix(name, "ROM") {
		return "ROM " + hex4(a)
	}
	return "ROM " + name
}
