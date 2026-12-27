package ui

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/document"
	"pagezero/internal/fsutil"
	"pagezero/internal/lang"
	"pagezero/internal/prginfo"
)

// The .prg inspector: opening a .prg file shows a read-only report tab with
// the load address, size and end, the BASIC stub and its SYS target, the
// BASIC listing (in every dialect that reads it differently), the
// disassembly from the entry point and a hex dump. The listing and the
// disassembly can be exported as source files next to the .prg.

// prgView is what an inspector tab keeps.
type prgView struct {
	path string
	info *prginfo.Info
}

// isPRGFile reports whether a path is a .prg file.
func isPRGFile(path string) bool { return strings.EqualFold(filepath.Ext(path), ".prg") }

// openPRG shows the inspector of a .prg file. It reports whether a tab was
// shown.
func (s *state) openPRG(path string) bool {
	for _, d := range s.docs {
		if d.prg != nil && d.prg.path == path {
			s.show(d)
			return true
		}
	}
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		s.status = s.tr.TF("error_open", map[string]any{"Name": filepath.Base(path), "Err": s.osErrText(err)})
		return false
	}
	data, err := io.ReadAll(io.LimitReader(f, prginfo.MaxSize+1))
	f.Close()
	if err != nil {
		s.status = s.tr.TF("error_open", map[string]any{"Name": filepath.Base(path), "Err": s.osErrText(err)})
		return false
	}
	if len(data) > prginfo.MaxSize {
		s.status = s.tr.TF("prg_too_big", map[string]any{"Name": filepath.Base(path)})
		return false
	}
	info, err := prginfo.Analyze(data)
	if err != nil {
		s.status = s.tr.TF("prg_too_short", map[string]any{"Name": filepath.Base(path)})
		return false
	}
	doc := &document.Document{Buf: buffer.New([]byte(s.prgReport(info))), Lang: lang.ForPath("report.txt")}
	doc.Buf.SetReadOnly(true)
	od := s.add(doc)
	od.prg = &prgView{path: path, info: info}
	od.title = s.tr.TF("prg_title", map[string]any{"Name": filepath.Base(path)})
	s.replacePristine(od)
	s.show(od)
	s.recordRecent(path, false)
	return true
}

// prgReport is the text of the inspector tab.
func (s *state) prgReport(in *prginfo.Info) string {
	var b strings.Builder
	line := func(text string) {
		b.WriteString(text)
		b.WriteByte('\n')
	}
	line(s.tr.TF("prg_head_load", map[string]any{"Value": fmt.Sprintf("%04X", in.Load)}))
	line(s.tr.TF("prg_head_end", map[string]any{"Value": fmt.Sprintf("%04X", in.End)}))
	line(s.tr.TF("prg_head_size", map[string]any{"Size": in.Size, "Data": in.Len}))
	switch {
	case in.Basic && in.HasSys:
		line(s.tr.TF("prg_head_kind_sys", map[string]any{"Sys": in.Sys, "Hex": fmt.Sprintf("%04X", in.Sys)}))
	case in.Basic:
		line(s.tr.T("prg_head_kind_basic"))
	default:
		line(s.tr.T("prg_head_kind_code"))
	}
	switch {
	case in.HasEntry:
		line(s.tr.TF("prg_head_entry", map[string]any{"Value": fmt.Sprintf("%04X", in.Entry)}))
	case in.EntryOutside:
		line(s.tr.TF("prg_head_entry_outside", map[string]any{"Value": fmt.Sprintf("%04X", in.Sys)}))
	}
	if in.Wrapped {
		line(s.tr.T("prg_head_wrapped"))
	}
	for _, l := range in.Listings {
		b.WriteByte('\n')
		line(s.tr.TF("prg_sec_basic", map[string]any{"Name": l.Name}))
		b.WriteString(l.Text)
		if l.Text != "" && !strings.HasSuffix(l.Text, "\n") {
			b.WriteByte('\n')
		}
		if l.Truncated {
			line(s.tr.T("prg_basic_truncated"))
		}
	}
	const maxLines = 4096
	if ins := in.DisassembleCPU(s.cpuVariant(), maxLines); len(ins) > 0 {
		b.WriteByte('\n')
		line(s.tr.TF("prg_sec_disasm", map[string]any{"Value": fmt.Sprintf("%04X", in.Entry)}))
		b.WriteString(prginfo.DisasmText(ins, true))
		if len(ins) >= maxLines {
			line(s.tr.TF("prg_disasm_cut", map[string]any{"Value": maxLines}))
		}
	}
	if in.Len > 0 {
		b.WriteByte('\n')
		line(s.tr.T("prg_sec_hex"))
		b.WriteString(in.Hex())
	}
	return b.String()
}

// currentPRG is the inspector shown in the focused tab, or nil.
func (s *state) currentPRG() *prgView {
	if t := s.fgroup().cur(); t != nil && t.od != nil {
		return t.od.prg
	}
	return nil
}

// createNew writes data to a new file named base+ext in dir, or base-1+ext
// and so on when that exists; it never overwrites a file.
func createNew(dir, base, ext string, data []byte) (string, error) {
	for n := 0; n < 100; n++ {
		name := base + ext
		if n > 0 {
			name = fmt.Sprintf("%s-%d%s", base, n, ext)
		}
		path := filepath.Join(dir, name)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, werr := f.Write(data)
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			os.Remove(path)
			return "", werr
		}
		return path, nil
	}
	return "", os.ErrExist
}

// prgExportListing writes the BASIC listing(s) of the inspected program as
// .bas files next to it (petcat text that the tokenizer reads back), and
// opens the first one.
func (s *state) prgExportListing() {
	v := s.currentPRG()
	if v == nil || len(v.info.Listings) == 0 {
		s.status = s.tr.T("prg_export_no_basic")
		return
	}
	dir := filepath.Dir(v.path)
	base := strings.TrimSuffix(filepath.Base(v.path), filepath.Ext(v.path))
	var first string
	for i, l := range v.info.Listings {
		p, err := createNew(dir, prginfo.ExportName(base, i, l), ".bas", []byte(prginfo.ExportText(l, prginfo.ExportOptions{})))
		if err != nil {
			s.status = s.tr.TF("prg_export_error", map[string]any{"Err": s.osErrText(err)})
			return
		}
		if first == "" {
			first = p
		}
	}
	s.afterExport(first, len(v.info.Listings))
}

// prgExportSource writes the disassembly from the entry point as an
// assembler source file next to the program ("* = $addr" and one instruction
// a line, without the address comments).
func (s *state) prgExportSource() {
	v := s.currentPRG()
	if v == nil {
		return
	}
	ins := v.info.DisassembleCPU(s.cpuVariant(), 0)
	if len(ins) == 0 {
		s.status = s.tr.T("prg_export_no_code")
		return
	}
	base := strings.TrimSuffix(filepath.Base(v.path), filepath.Ext(v.path))
	p, err := createNew(filepath.Dir(v.path), base, ".asm", []byte(prginfo.DisasmText(ins, false)))
	if err != nil {
		s.status = s.tr.TF("prg_export_error", map[string]any{"Err": s.osErrText(err)})
		return
	}
	s.afterExport(p, 1)
}

func (s *state) afterExport(first string, n int) {
	s.expRefresh()
	s.status = s.tr.TF("prg_export_done", map[string]any{"Name": filepath.Base(first), "N": n})
	s.notifyWritten(first, false)
	if od, err := s.openFile(first); err == nil {
		s.show(od)
	}
}
