package preview

import (
	"context"
	"strconv"
	"strings"

	"pagezero/internal/lang/basic"
	"pagezero/internal/lang/sbasic"
)

// Basic previews a BASIC V2 program: for every line its token bytes, the
// link pointer and the size, and for the program the load address, the end
// marker and the total size.
type Basic struct{}

// ID implements Provider.
func (Basic) ID() string { return "basic" }

// External implements Provider.
func (Basic) External() bool { return false }

// Handles implements Provider.
func (Basic) Handles(path string) bool { return langIs("basic", path) }

// Build implements Provider.
func (Basic) Build(ctx context.Context, req Request) (*Listing, error) {
	data, err := readEntry(req)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	load := int(req.machine().BasicStart)
	prg, infos, diags := basic.Tokenize(data, basic.Options{LoadAddress: uint16(load), Dialect: basic.DialectForPath(req.Entry)})
	l := &Listing{}
	for _, d := range diags {
		l.AddDiagKey(diagText(req.Entry, d.Line+1, d.Message), DiagKey{Loc: diagText(req.Entry, d.Line+1, ""), Key: d.Key, Args: d.Args}, d.Severity == basic.Error)
	}
	if prg != nil {
		src := splitLines(data)
		basicRows(l, prg, infos, load, func(i int, info basic.LineInfo) (string, string, int, []SrcLine) {
			text := ""
			if info.SourceLine >= 0 && info.SourceLine < len(src) {
				text = strings.TrimSpace(src[info.SourceLine])
			}
			return text, req.Entry, info.SourceLine + 1, nil
		})
	}
	l.Index()
	return l, nil
}

// SBasic previews structured BASIC: the numbered BASIC V2 the compiler
// generates, with its bytes, and the map from the structured source lines
// to the generated lines (one generated line can hold several).
type SBasic struct{}

// ID implements Provider.
func (SBasic) ID() string { return "sbasic" }

// External implements Provider.
func (SBasic) External() bool { return false }

// Handles implements Provider.
func (SBasic) Handles(path string) bool { return langIs("sbasic", path) }

// Build implements Provider.
func (SBasic) Build(ctx context.Context, req Request) (*Listing, error) {
	data, err := readEntry(req)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	load := int(req.machine().BasicStart)
	res, sdiags := sbasic.Compile(data, sbasic.Options{Path: req.Entry, FS: req.Files, Defines: req.Defines, LoadAddress: load})
	l := &Listing{}
	for _, d := range sdiags {
		l.AddDiagKey(diagText(d.File, d.Line, d.Message), DiagKey{Loc: diagText(d.File, d.Line, ""), Key: d.Key, Args: d.Args}, d.Severity == sbasic.Error)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// A program with errors is not safe to run; show nothing of it.
	if !sbasic.HasErrors(sdiags) {
		prg, infos, tdiags := basic.Tokenize([]byte(res.Text), basic.Options{LoadAddress: uint16(load), Dialect: res.Dialect})
		for _, d := range tdiags {
			l.AddDiagKey(d.Message, DiagKey{Key: d.Key, Args: d.Args}, d.Severity == basic.Error)
		}
		byNum := make(map[int]*sbasic.Line, len(res.Lines))
		for i := range res.Lines {
			byNum[res.Lines[i].Number] = &res.Lines[i]
		}
		if prg != nil {
			basicRows(l, prg, infos, load, func(i int, info basic.LineInfo) (string, string, int, []SrcLine) {
				bl := byNum[info.Number]
				if bl == nil {
					return "", "", 0, nil
				}
				text := strconv.Itoa(bl.Number) + " " + bl.Text
				var file string
				var line int
				var also []SrcLine
				for _, p := range bl.Parts {
					switch {
					case line == 0:
						file, line = p.File, p.Line
					case p.File != file || p.Line != line:
						also = append(also, SrcLine{p.File, p.Line})
					}
				}
				return text, file, line, also
			})
		}
	}
	l.Index()
	return l, nil
}

// basicRows turns a tokenized program into rows: a header row with the load
// address, a row per line, an end marker. lineOf gives the text and the
// source of the i-th line.
func basicRows(l *Listing, prg []byte, infos []basic.LineInfo, load int,
	lineOf func(i int, info basic.LineInfo) (text, file string, line int, also []SrcLine)) {

	if len(prg) < 2 {
		return
	}
	l.Add(Row{Kind: KindHeader, Addr: NoAddr, Bytes: prg[:2], Size: 2, Text: "load " + hex4(load)})
	end := load
	for i, info := range infos {
		off := int(info.Address) - load + 2
		if off < 2 || info.Size < 0 || off+info.Size > len(prg) {
			continue
		}
		text, file, line, also := lineOf(i, info)
		next := int(info.Address) + info.Size
		end = next
		if !l.Add(Row{
			Kind: KindBasic, Addr: int(info.Address), Bytes: capBytes(prg[off : off+info.Size]), Size: info.Size,
			Text: text, Note: "→ " + hex4(next), File: file, Line: line, Also: also,
		}) {
			break
		}
	}
	if n := len(prg); n >= 2 && !l.Truncated {
		l.Add(Row{Kind: KindHeader, Addr: end, Bytes: []byte{0, 0}, Size: 2, Text: "end"})
	}
	l.Start, l.End = load, load+len(prg)-2
	l.SummaryBytes = len(prg)
}

// splitLines splits text at LF, CRLF or CR.
func splitLines(data []byte) []string {
	var out []string
	start := 0
	for i := 0; i < len(data); i++ {
		c := data[i]
		if c != '\n' && c != '\r' {
			continue
		}
		out = append(out, string(data[start:i]))
		if c == '\r' && i+1 < len(data) && data[i+1] == '\n' {
			i++
		}
		start = i + 1
	}
	return append(out, string(data[start:]))
}
