package preview

import (
	"context"
	"strconv"
	"strings"

	"pagezero/internal/asmshare"
	"pagezero/internal/m6502"
	"pagezero/internal/zpasm"
)

// Asm previews assembly with the built-in assembler: the code after macros,
// loops and conditions are expanded, at its final addresses. Shared, when
// set, shares an assembly with the gutter when both ask for the same one.
type Asm struct {
	Shared *asmshare.Shared
}

// ID implements Provider.
func (Asm) ID() string { return "asm" }

// External implements Provider.
func (Asm) External() bool { return false }

// Handles implements Provider.
func (Asm) Handles(path string) bool { return langIs("asm", path) }

// Build implements Provider.
func (a Asm) Build(ctx context.Context, req Request) (*Listing, error) {
	if _, err := readEntry(req); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cpu, _ := m6502.ParseCPU(req.machine().CPU) // the 65C02 of an X16 project
	opt := zpasm.Options{Dialect: req.Dialect, Entry: req.Entry, Files: req.Files, Defines: req.Defines, MaxFileSize: MaxAsmSource, CPU: cpu}
	r, over, err := a.Shared.Assemble(ctx, opt, MaxAsmSource)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if over {
		return nil, ErrTooLarge
	}
	l := &Listing{Start: r.Start, End: r.End, SummaryBytes: max(r.End-r.Start, 0)}
	for _, d := range r.Diagnostics {
		l.AddDiag(diagText(d.File, d.Line, d.Message), d.Severity == zpasm.SevError)
	}
	names := labelNames(r)
	for i := range r.Items {
		if i&0x3ff == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		it := &r.Items[i]
		if !l.Add(asmRow(it, names)) {
			break
		}
	}
	l.Index()
	return l, nil
}

// labelNames maps an address to the first global label there; the first by
// address and name order (zpasm sorts them), so the choice is stable.
func labelNames(r *zpasm.Result) func(uint16) (string, bool) {
	m := make(map[uint16]string, len(r.Labels))
	for _, lb := range r.Labels {
		if !lb.Addr || lb.Local || lb.Value < 0 || lb.Value > 0xffff {
			continue
		}
		if _, ok := m[uint16(lb.Value)]; !ok {
			m[uint16(lb.Value)] = lb.Name
		}
	}
	return func(a uint16) (string, bool) { n, ok := m[a]; return n, ok }
}

func asmRow(it *zpasm.Item, names func(uint16) (string, bool)) Row {
	row := Row{
		Addr: it.Addr, Bytes: capBytes(it.Bytes), Size: len(it.Bytes),
		File: it.File, Line: it.Line, Note: expansionNote(it.Exp),
	}
	if it.Kind == zpasm.ItemInstr && len(it.Bytes) > 0 {
		row.Kind = KindInstr
		row.Cycles, row.Extra = it.Cycles, it.Extra
		row.Text = instrText(it, names)
	} else {
		row.Kind = KindData
		row.Text = dataText(it.Bytes)
	}
	return row
}

// instrText disassembles the emitted bytes; a branch or jump to a label
// shows the name, which is what the source says.
func instrText(it *zpasm.Item, names func(uint16) (string, bool)) string {
	if d := m6502.Disassemble(it.Bytes, uint16(it.Addr), 1, names); len(d) == 1 && !d[0].Data {
		return d[0].Text
	}
	return it.Mnemonic
}

// dataText is ".byte $01,$02,..." with the first 8 bytes and the total.
func dataText(b []byte) string {
	const digits = "0123456789ABCDEF"
	var sb strings.Builder
	sb.WriteString(".byte ")
	for i, c := range b {
		if i == 8 {
			sb.WriteString(",… (")
			sb.WriteString(strconv.Itoa(len(b)))
			sb.WriteString(" B)")
			break
		}
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteByte('$')
		sb.WriteByte(digits[c>>4])
		sb.WriteByte(digits[c&15])
	}
	return sb.String()
}

func expansionNote(e *zpasm.Expansion) string {
	if e == nil {
		return ""
	}
	switch e.Kind {
	case "macro":
		return "macro " + e.Name
	case "for", "while", "rept":
		s := e.Kind
		if e.Name != "" {
			s += " " + e.Name
		}
		return s + " #" + strconv.Itoa(e.Iter)
	}
	return e.Kind
}
