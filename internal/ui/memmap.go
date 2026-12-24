package ui

import (
	"errors"
	"image"
	"io"
	"path"
	"strings"

	"gioui.org/io/event"

	buildres "pagezero/internal/build"
	"pagezero/internal/editor/buffer"
	"pagezero/internal/fsutil"
	"pagezero/internal/gfx/source"
	"pagezero/internal/ide"
	"pagezero/internal/m6502"
	"pagezero/internal/machine"
	"pagezero/internal/memmap"
	"pagezero/internal/problems"
)

// The memory map is a panel under the editor, like the problems panel. While
// it is hidden nothing is computed and nothing is drawn: the map is built the
// first frame the panel is shown after a build, from that build's debug
// information, and not again until the next build.

// maxSIDFile bounds a tune that is read to place it in the map.
const maxSIDFile = 1 << 20

// memmapUI is the state of the memory map panel.
type memmapUI struct {
	visible bool
	tag     event.Tag
	mach    machine.Profile

	m     *memmap.Map
	built bool
	res   *buildres.Result // the build the map was made from
	// port and bank are what the map assumes about the banking: the
	// power-on values until the user steps through the others.
	port    byte
	hasPort bool
	bank    int
	// cartBank is the bank of a cartridge build that the map shows.
	cartBank int

	// The visible part of the address space: [lo, hi).
	lo, hi uint32

	hover    int // segment under the pointer, -1 for none
	hoverAt  image.Point
	hoverOn  bool // the pointer is over the panel
	hoverRom string

	press memmapPress
	note  string // last message of the panel

	// Geometry of the last frame, in panel coordinates.
	over, bar image.Rectangle
	chips     []zone
	closeBtn  btnState
	cw, rowH  int
}

// memmapPress is a button press on a segment, which becomes a click or a drag.
type memmapPress struct {
	active   bool
	seg      int
	startX   int
	grab     uint32 // the address the press was at
	dragging bool
	to       uint32 // where the segment would go
}

func (s *state) registerMemmapCommands() {
	s.mm.hover = -1
	s.disp.On(ide.CmdToggleMemMap, s.toggleMemmap)
}

func (s *state) toggleMemmap() {
	s.mm.visible = !s.mm.visible
	if s.mm.visible {
		s.mm.built = false // build the map at the next frame
	} else {
		s.mm.m = nil // free it: nothing is kept while the panel is hidden
		s.focus = true
	}
}

// machineProfile is the project's machine.
func (s *state) machineProfile() machine.Profile {
	if s.ws.Project != nil {
		if p, ok := s.ws.Project.MachineProfile(); ok {
			return p
		}
	}
	return machine.Default()
}

// cpuVariant is the processor of the project's machine: the 65C02 of the
// Commander X16, else the 6502.
func (s *state) cpuVariant() m6502.Variant {
	v, _ := m6502.ParseCPU(s.machineProfile().CPU)
	return v
}

// refreshMemmap builds the map when the last build is not the one it was
// made from. It runs only while the panel is visible.
func (s *state) refreshMemmap() {
	mm := &s.mm
	res := s.ctl.Status().Result
	if mm.built && res == mm.res {
		return
	}
	mm.built = true
	mm.res = res
	mm.mach = s.machineProfile()
	mm.cartBank = 0
	mm.m = nil
	mm.press = memmapPress{}
	mm.hover = -1
	if res == nil || !res.OK {
		return
	}
	if !mm.hasPort {
		mm.port = mm.mach.Memory.DefaultPort
	}
	mm.lo, mm.hi = 0, mm.mach.Memory.Size
	mm.m = memmap.Build(s.memmapInput(res))
}

// rebuildMemmapBanking redoes the map for another banking, from the same
// build.
func (s *state) rebuildMemmapBanking() {
	if s.mm.res != nil && s.mm.res.OK {
		s.mm.m = memmap.Build(s.memmapInput(s.mm.res))
	}
}

// memmapInput collects what memmap.Build needs: the sources the build read
// (the text of open documents, else the files), and the tunes they include.
func (s *state) memmapInput(res *buildres.Result) memmap.Input {
	mm := &s.mm
	in := memmap.Input{
		Machine: mm.mach, Info: res.Debug,
		LoadAddress: uint32(res.LoadAddress), Size: uint32(res.Size),
		Port: mm.port, HasPort: true, VICBank: mm.bank,
	}
	if res.Cart != nil {
		// A cartridge: its inputs at the addresses the CPU sees them, one
		// bank at a time. The image itself is not a program in RAM.
		in.LoadAddress, in.Size, in.Info = 0, 0, nil
		in.CartBank = mm.cartBank
		for _, pl := range res.Cart.Placements {
			kind := memmap.KindCode
			if ext := strings.ToLower(path.Ext(pl.Name)); ext != "" && ext != ".prg" {
				kind = memmap.KindData
			}
			in.Cart = append(in.Cart, memmap.CartSegment{Bank: pl.Bank, Segment: memmap.Segment{
				Name: pl.Name, Kind: kind, Start: uint32(pl.Start), End: uint32(pl.End),
			}})
		}
		return in
	}
	if res.Debug == nil || s.ws.Project == nil {
		return in
	}
	for i, rel := range res.Debug.Files() {
		if i >= memmap.MaxSourceFiles {
			break
		}
		text, ok := s.memmapSourceText(rel)
		if !ok {
			continue
		}
		in.Sources = append(in.Sources, memmap.SourceFile{Path: rel, Text: text})
		in.Media = append(in.Media, s.tunesOf(rel, text)...)
	}
	in.Media = s.withDeclaredTunes(in.Media)
	return in
}

// sourceText returns the text of a project file: the open document's, else
// the file's (up to the model's limit).
func (s *state) memmapSourceText(rel string) (string, bool) {
	for _, d := range s.docs {
		if d.doc.Path != "" && s.relPath(d) == rel {
			if d.doc.Buf.Len() > memmap.MaxSourceBytes {
				return "", false
			}
			return string(d.doc.Buf.Bytes()), true
		}
	}
	abs, err := s.ws.Project.Resolve(rel)
	if err != nil {
		return "", false
	}
	f, err := fsutil.OpenRegular(abs)
	if err != nil {
		return "", false
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, memmap.MaxSourceBytes+1))
	if err != nil || len(b) > memmap.MaxSourceBytes {
		return "", false
	}
	return string(b), true
}

// tunesOf finds the .sid files a source includes and places them at the
// address their header gives.
func (s *state) tunesOf(rel, text string) []memmap.Segment {
	var out []memmap.Segment
	for _, ref := range source.FindBinaryRefs(text) {
		if !strings.HasSuffix(strings.ToLower(ref.Path), ".sid") {
			continue
		}
		abs, err := source.ResolveBinary(s.ws.Project, rel, ref)
		if err != nil {
			continue
		}
		f, err := fsutil.OpenRegular(abs)
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(f, maxSIDFile+1))
		f.Close()
		if err != nil || len(b) > maxSIDFile {
			continue
		}
		if seg, err := memmap.SIDRange(ref.Path, b); err == nil {
			out = append(out, seg)
		}
	}
	return out
}

// ---- the actions of the panel ----

// memmapOpen shows the source of a segment.
func (s *state) memmapOpen(seg memmap.Segment) {
	if seg.File == "" || seg.Line < 1 {
		s.mm.note = s.tr.T("memmap_no_source")
		return
	}
	s.jump(problems.Problem{File: seg.File, Line: seg.Line})
}

// memmapStepPort goes to the next value of the processor port's bits.
func (s *state) memmapStepPort() {
	mm := &s.mm
	mask := mm.mach.Memory.PortMask
	if mask == 0 {
		return
	}
	mm.hasPort = true
	mm.port = (mm.port&^mask | (mm.port+1)&mask)
	s.rebuildMemmapBanking()
}

// memmapStepCartBank goes to the next bank of the cartridge that holds an
// input.
func (s *state) memmapStepCartBank() {
	mm := &s.mm
	if mm.res == nil || mm.res.Cart == nil {
		return
	}
	next, first := -1, -1
	for _, pl := range mm.res.Cart.Placements {
		if first < 0 || pl.Bank < first {
			first = pl.Bank
		}
		if pl.Bank > mm.cartBank && (next < 0 || pl.Bank < next) {
			next = pl.Bank
		}
	}
	if next < 0 {
		next = max(first, 0)
	}
	mm.cartBank = next
	s.rebuildMemmapBanking()
}

// memmapStepBank goes to the next VIC bank.
func (s *state) memmapStepBank() {
	mm := &s.mm
	if n := mm.mach.Memory.VICBanks; n > 1 {
		mm.bank = (mm.bank + 1) % n
		s.rebuildMemmapBanking()
	}
}

// memmapDrag writes the new start address of segment i into its source: the
// number of the one origin directive that places it, as one undo step of the
// editor. It refuses, with a message, when the address does not come from
// one clear origin.
func (s *state) memmapDrag(i int, to uint32) {
	mm := &s.mm
	if mm.m == nil || i < 0 || i >= len(mm.m.Segments) || s.ws.Project == nil {
		return
	}
	seg := mm.m.Segments[i]
	if to == seg.Start {
		return
	}
	if seg.File == "" {
		mm.note = s.tr.T("memmap_no_source")
		return
	}
	abs, err := s.ws.Project.Resolve(seg.File)
	if err != nil {
		mm.note = s.tr.TF("error_open", map[string]any{"Name": seg.File, "Err": s.osErrText(err)})
		return
	}
	od, err := s.openFile(abs)
	if err != nil {
		mm.note = s.tr.TF("error_open", map[string]any{"Name": seg.File, "Err": s.osErrText(err)})
		return
	}
	buf := od.doc.Buf
	e, err := memmap.DragEdit(string(buf.Bytes()), seg, to, mm.mach.Memory.Size)
	if err != nil {
		mm.note = s.tr.TF("memmap_refused", map[string]any{"Name": seg.Name, "Why": s.dragReason(err)})
		return
	}
	buf.Batch(func() {
		_, err = buf.Edit(e.Off, e.Off+e.Len, []byte(e.Text), buffer.Other)
	})
	if err != nil {
		mm.note = s.tr.TF("error_open", map[string]any{"Name": seg.File, "Err": s.osErrText(err)})
		return
	}
	if hl := od.ed.HL; hl != nil {
		hl.Reset()
	}
	s.show(od)
	s.ed.SetCaret(e.Off)
	mm.note = s.tr.TF("memmap_moved", map[string]any{"Name": seg.Name, "Addr": memmap.Hex4(to)[1:], "File": seg.File})
	s.status = mm.note
}

// dragReason is the translated reason a drag was refused.
func (s *state) dragReason(err error) string {
	switch {
	case errors.Is(err, memmap.ErrNoOrigin):
		return s.tr.T("memmap_why_no_origin")
	case errors.Is(err, memmap.ErrExpression):
		return s.tr.T("memmap_why_expression")
	case errors.Is(err, memmap.ErrSeveralOrigins):
		return s.tr.T("memmap_why_several")
	case errors.Is(err, memmap.ErrMismatch):
		return s.tr.T("memmap_why_mismatch")
	case errors.Is(err, memmap.ErrOutOfRange):
		return s.tr.T("memmap_why_range")
	case errors.Is(err, memmap.ErrNoSource):
		return s.tr.T("memmap_no_source")
	}
	return err.Error()
}
