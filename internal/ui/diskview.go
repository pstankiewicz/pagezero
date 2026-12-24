package ui

import (
	"fmt"
	"image"
	"image/color"
	"pagezero/internal/theme"
	"runtime"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"pagezero/internal/disk"
	"pagezero/internal/ide"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// Drawing of a disk tab: a header with the disk name, a toolbar, the
// directory on the left and the BAM on the right.

const (
	diskRowDp   = 20
	diskBarDp   = 30
	diskHeadDp  = 40
	diskCellMin = 3
	diskCellMax = 14
)

// owner colours of the BAM view, picked by the index of the file.
func diskPalette() [7]color.NRGBA {
	h := &tok().Hue
	return [7]color.NRGBA{h.Blue, h.Green, h.Yellow, h.Purple, h.Red, h.Cyan, h.Orange}
}

func colBamFree() color.NRGBA   { return theme.Mix(tok().Base, tok().Border, 0.5) }
func colBamSystem() color.NRGBA { return tok().Hue.Grey }
func colBamOrphan() color.NRGBA { return tok().Hue.Red }

// diskBtn is a button of the toolbar.
type diskBtn struct {
	id, label string
	on        bool
	act       func()
	group     int    // the toolbar group; a gap and a line separate the groups
	keys      string // the key of the button in the disk tab, for its tooltip
	icon      icons.Icon
	tip       string // what the button does, for its tooltip
	w         int    // its width in pixels; 0: fit the label (tests)
	why       string // why the button is off, for its tooltip
}

// The toolbar groups: Run first (it is what most visits to a disk are for),
// then what is done with the entry shown (opened with the buttons of the
// selection first), the files, their order and the disk.
const (
	dgRun = iota
	dgSelection
	dgFile
	dgOrder
	dgDisk
)

// diskBtns are the toolbar buttons in their groups. A tape image has no
// directory to type, lock, separate or number and no new image to format, so
// the buttons that only a disk image can use are not shown for it.
func (s *state) diskBtns(t *diskTab) []diskBtn {
	w := t.writable()
	wi := t.imgWritable()
	tape := t.image() == nil
	has := t.sel >= 0 && t.sel < len(t.ents)
	file := has && !t.ents[t.sel].IsSeparator()
	prg := has && t.ents[t.sel].Type == disk.PRG && t.ents[t.sel].Closed
	var btns []diskBtn
	add := func(g int, id, label string, on bool, act func()) {
		btns = append(btns, diskBtn{id: id, label: label, on: on, act: act, group: g})
	}
	add(dgRun, "run", s.tr.T("disk_btn_run"), prg, func() { s.diskRunEntry(t) })
	add(dgRun, "rundisk", s.tr.T("disk_btn_run_disk"), true, func() { s.diskRunDisk(t) })
	if len(t.trail) > 0 {
		add(dgSelection, "back", s.tr.T("disk_btn_back"), true, func() { t.leave() })
	}
	if has && t.ents[t.sel].Type == disk.REL {
		add(dgSelection, "records", s.tr.T("disk_btn_records"), true, func() { s.diskRecords(t) })
	}
	if has && t.ents[t.sel].Type == disk.CBM {
		add(dgSelection, "open", s.tr.T("disk_btn_open"), true, func() { s.diskEnter(t, t.sel) })
	}
	add(dgFile, "import", s.tr.T("disk_btn_import"), w, func() { s.diskImportDialog(t) })
	add(dgFile, "export", s.tr.T("disk_btn_export"), file, func() { s.diskExportDialog(t) })
	add(dgFile, "rename", s.tr.T("disk_btn_rename"), w && has, func() { s.diskRename(t) })
	add(dgFile, "delete", s.tr.T("disk_btn_delete"), w && has, func() { s.diskDelete(t) })
	add(dgFile, "undo", s.tr.T("disk_btn_undo"), w && len(t.undo) > 0, func() { s.diskUndo(t) })
	add(dgFile, "redo", s.tr.T("disk_btn_redo"), w && len(t.redo) > 0, func() { s.diskRedo(t) })
	add(dgFile, "save", s.tr.T("disk_btn_save"), t.modified(), func() { s.saveDiskTab(t) })
	add(dgOrder, "up", s.tr.T("disk_btn_up"), w && has && t.sel > 0, func() { s.diskMove(t, -1) })
	add(dgOrder, "down", s.tr.T("disk_btn_down"), w && has && t.sel < len(t.ents)-1, func() { s.diskMove(t, 1) })
	if !tape {
		add(dgOrder, "sep", s.tr.T("disk_btn_sep"), wi, func() { s.diskSeparator(t) })
		add(dgDisk, "new", s.tr.T("disk_btn_new"), wi, func() { s.diskNew(t) })
	}
	add(dgDisk, "name", s.tr.T("disk_btn_name"), w, func() { s.diskRenameDisk(t) })
	if !tape {
		add(dgDisk, "id", s.tr.T("disk_btn_id"), wi, func() { s.diskSetID(t) })
		add(dgDisk, "type", s.tr.T("disk_btn_type"), wi && file && t.ents[t.sel].Type <= disk.USR, func() { s.diskCycleType(t) })
		add(dgDisk, "lock", s.tr.T("disk_btn_lock"), wi && has, func() { s.diskToggleLock(t) })
	}
	for i := range btns {
		btns[i].icon = diskBtnIcons[btns[i].id]
		btns[i].tip = s.diskBtnTip(btns[i].id)
	}
	mac := runtime.GOOS == "darwin"
	keys := map[string]string{"run": "Enter", "rundisk": "R", "import": "I", "export": "E",
		"redo": ide.FormatKey("Y", key.ModShortcut, mac), "undo": ide.FormatKey("Z", key.ModShortcut, mac),
		"rename": "F2", "delete": "Del", "up": ide.FormatKey(key.NameUpArrow, key.ModAlt, mac), "down": ide.FormatKey(key.NameDownArrow, key.ModAlt, mac)}
	for i := range btns {
		b := &btns[i]
		b.keys = keys[b.id]
		if !b.on {
			b.why = s.diskWhyOff(t, b.id, w, wi, has, file)
		}
	}
	return btns
}

// diskBtnTip is what a toolbar button does, for its tooltip.
func (s *state) diskBtnTip(id string) string {
	switch id {
	case "run":
		return s.tr.T("disk_tip_run")
	case "rundisk":
		return s.tr.T("disk_tip_rundisk")
	case "back":
		return s.tr.T("disk_tip_back")
	case "records":
		return s.tr.T("disk_tip_records")
	case "open":
		return s.tr.T("disk_tip_open")
	case "import":
		return s.tr.T("disk_tip_import")
	case "export":
		return s.tr.T("disk_tip_export")
	case "rename":
		return s.tr.T("disk_tip_rename")
	case "delete":
		return s.tr.T("disk_tip_delete")
	case "undo":
		return s.tr.T("disk_tip_undo")
	case "redo":
		return s.tr.T("disk_tip_redo")
	case "save":
		return s.tr.T("disk_tip_save")
	case "up":
		return s.tr.T("disk_tip_up")
	case "down":
		return s.tr.T("disk_tip_down")
	case "sep":
		return s.tr.T("disk_tip_sep")
	case "new":
		return s.tr.T("disk_tip_new")
	case "name":
		return s.tr.T("disk_tip_name")
	case "id":
		return s.tr.T("disk_tip_id")
	case "type":
		return s.tr.T("disk_tip_type")
	case "lock":
		return s.tr.T("disk_tip_lock")
	}
	return ""
}

// diskBtnIcons are the Lucide icons of the toolbar buttons by ID.
var diskBtnIcons = map[string]icons.Icon{
	"run": icons.Play, "rundisk": icons.HardDrive, "back": icons.ArrowLeft, "records": icons.List,
	"open": icons.FolderOpen, "import": icons.Download, "export": icons.Upload, "rename": icons.Pencil,
	"delete": icons.Trash2, "undo": icons.Undo2, "redo": icons.Redo2, "save": icons.Save,
	"up": icons.ArrowUp, "down": icons.ArrowDown, "sep": icons.Minus, "new": icons.FilePlus,
	"name": icons.Tag, "id": icons.Info, "type": icons.Repeat, "lock": icons.Slash,
}

// diskBtnSpec is the kit button of a toolbar button, with its label or as an
// icon only.
func diskBtnSpec(b diskBtn, label bool) btnSpec {
	sp := btnSpec{icon: b.icon, variant: kit.Secondary, size: kit.Small, off: !b.on, noTip: true}
	if b.id == "run" {
		sp.variant = kit.Primary
	}
	if label {
		sp.label = b.label
	} else {
		sp.tip = b.label // the name a screen reader says
	}
	return sp
}

// diskWhyOff is the reason the button is off, for its tooltip.
func (s *state) diskWhyOff(t *diskTab, id string, w, wi, has, file bool) string {
	switch id {
	case "run":
		if has {
			return s.tr.T("disk_why_not_prg")
		}
		return s.tr.T("disk_why_select_prg")
	case "export":
		return s.tr.T("disk_why_select")
	case "undo":
		if !w {
			return s.tr.T("disk_why_readonly")
		}
		return s.tr.T("disk_why_no_undo")
	case "redo":
		if !w {
			return s.tr.T("disk_why_readonly")
		}
		return s.tr.T("disk_why_no_redo")
	case "save":
		return s.tr.T("disk_why_no_changes")
	case "import", "name":
		return s.tr.T("disk_why_readonly")
	case "sep", "new", "id":
		return s.tr.T("disk_why_readonly")
	case "rename", "delete", "up", "down", "lock", "type":
		switch {
		case (id == "lock" || id == "type" || id == "sep") && !wi, !w && id != "lock" && id != "type":
			return s.tr.T("disk_why_readonly")
		case !has:
			return s.tr.T("disk_why_select")
		case id == "up":
			return s.tr.T("disk_why_first")
		case id == "down":
			return s.tr.T("disk_why_last")
		case id == "type":
			return s.tr.T("disk_why_type")
		}
	}
	return ""
}

// diskPlace is where a toolbar button goes: its row, left edge and width, and
// whether a separator line is drawn before it.
type diskPlace struct {
	row, x, w int
	sepBefore bool
}

// diskBarPlaces lays the buttons out left to right and wraps to a new row
// when the next one would pass width. gap is the space between buttons; textW
// measures a label.
func diskBarPlaces(btns []diskBtn, width, pad, gap int, textW func(string) int) []diskPlace {
	out := make([]diskPlace, len(btns))
	row, x := 0, pad
	for i, b := range btns {
		bw := b.w
		if bw == 0 {
			bw = textW(b.label) + 2*pad
		}
		sep := i > 0 && b.group != btns[i-1].group
		need := bw
		if sep {
			need += gap
		}
		if x > pad && x+need > width {
			row, x, sep = row+1, pad, false
		}
		if sep {
			x += gap
		}
		out[i] = diskPlace{row: row, x: x, w: bw, sepBefore: sep}
		x += bw + gap
	}
	return out
}

func (t *diskTab) hitFor(id string) *btnState {
	h := t.btns[id]
	if h == nil {
		h = new(btnState)
		t.btns[id] = h
	}
	return h
}

func (t *diskTab) rowHit(i int) *hit {
	for len(t.rows) <= i {
		t.rows = append(t.rows, new(hit))
	}
	return t.rows[i]
}

// layoutDiskTab draws the shown disk tab and handles its input.
func (s *state) layoutDiskTab(gtx layout.Context, t *diskTab, focused bool) layout.Dimensions {
	size := gtx.Constraints.Max
	fill(gtx, image.Rectangle{Max: size}, tok().Base)
	if focused && s.disk.focusReq {
		s.disk.focusReq = false
		gtx.Execute(key.FocusCmd{Tag: &t.keyTag})
	}
	s.diskKeys(gtx, t)

	headH, barH, rowH := gtx.Dp(diskHeadDp), gtx.Dp(diskBarDp), gtx.Dp(diskRowDp)
	pad := gtx.Dp(8)

	// Header.
	fill(gtx, image.Rect(0, 0, size.X, headH), tok().Chrome)
	im := t.image()
	title := string(disk.ASCII(t.view.Title()))
	sub := ""
	switch {
	case im != nil:
		sub = s.tr.TF("disk_summary", map[string]any{"Format": t.kindLabel(), "Free": im.FreeBlocks(), "Total": im.Capacity(), "ID": disk.ASCII(im.ID()), "DOS": disk.ASCII(im.DOSType())})
	case t.vol.Kind() == "tap":
		sub = s.tr.T("disk_summary_tap")
	default:
		sub = s.tr.T("disk_summary_t64")
	}
	s.drawText(gtx, image.Pt(pad, gtx.Dp(3)), "\""+title+"\"", shellTextSp, tok().Text, size.X-2*pad)
	s.drawText(gtx, image.Pt(pad, gtx.Dp(3)+s.textH(gtx, shellTextSp)), sub, shellTextSp, tok().TextSecondary, size.X-2*pad)
	if legend := s.tr.T("disk_legend"); len(t.ents) > 0 && s.textW(gtx, sub, shellTextSp)+s.textW(gtx, legend, shellTextSp)+4*pad < size.X {
		// What the type column's marks mean.
		s.drawRight(gtx, size.X-pad, gtx.Dp(3)+s.textH(gtx, shellTextSp), legend)
	}
	switch {
	case len(t.trail) > 0 && !t.writable():
		s.drawRight(gtx, size.X-pad, gtx.Dp(3), s.tr.T("disk_ro_partition"))
	case t.img == nil && t.tape == nil:
		s.drawRight(gtx, size.X-pad, gtx.Dp(3), s.tr.T("disk_ro_tape"))
	}

	// A target of the project writes this image: edits are lost on Build.
	if by := s.diskBuiltBy(t); by != "" {
		band := image.Rect(0, headH, size.X, headH+rowH)
		fill(gtx, band, tok().Hover)
		s.drawText(gtx, image.Pt(pad, band.Min.Y+s.vcenter(gtx, shellTextSp, rowH)), s.tr.TF("disk_built_by", map[string]any{"Target": by}), shellTextSp, tok().Changed, size.X-2*pad)
		headH += rowH
	}

	// One line of keys for people who never hover over a button.
	{
		band := image.Rect(0, headH, size.X, headH+rowH)
		fill(gtx, band, tok().Base)
		s.drawText(gtx, image.Pt(pad, band.Min.Y+s.vcenter(gtx, shellTextSp, rowH)), s.tr.TF("disk_keys_legend", map[string]any{"Rename": "F2", "Delete": "Del"}), shellTextSp, tok().TextSecondary, size.X-2*pad)
		headH += rowH
	}

	// Toolbar: buttons that do not fit in a row go to the next one, so none
	// is ever lost in a narrow pane.
	btns := s.diskBtns(t)
	// Icons with labels while one row holds them all; else icons only (the
	// tooltips name them), with Run and Run disk keeping their labels.
	labels := make([]bool, len(btns))
	place := func() []diskPlace {
		for i := range btns {
			btns[i].w = s.btnW(gtx, diskBtnSpec(btns[i], labels[i]))
		}
		return diskBarPlaces(btns, size.X, pad, gtx.Dp(4), nil)
	}
	for i := range labels {
		labels[i] = true
	}
	places := place()
	for _, keep := range []string{"run rundisk import export save", "run rundisk"} {
		if places[len(places)-1].row == 0 {
			break
		}
		for i, b := range btns {
			labels[i] = strings.Contains(" "+keep+" ", " "+b.id+" ")
		}
		places = place()
	}
	rows := places[len(places)-1].row + 1
	bar := image.Rect(0, headH, size.X, headH+rows*barH)
	fill(gtx, bar, tok().Raised)
	fill(gtx, image.Rect(0, bar.Max.Y-1, size.X, bar.Max.Y), tok().Border)
	var clicked func()
	type diskTip struct {
		st *btnState
		r  image.Rectangle
		b  diskBtn
	}
	var tips []diskTip
	for i, b := range btns {
		pl := places[i]
		top := bar.Min.Y + pl.row*barH
		if pl.sepBefore {
			// A line between the groups.
			sx := pl.x - gtx.Dp(4) - gtx.Dp(2)
			fill(gtx, image.Rect(sx, top+gtx.Dp(8), sx+gtx.Dp(1), top+barH-gtx.Dp(8)), tok().Border)
		}
		r := image.Rect(pl.x, top+gtx.Dp(4), pl.x+pl.w, top+barH-gtx.Dp(4))
		st := t.hitFor(b.id)
		if s.btn(gtx, st, r, diskBtnSpec(b, labels[i])) {
			clicked = b.act
		}
		tips = append(tips, diskTip{st, r, b})
	}
	// Tooltips last, so no button paints over them: a button that is off
	// says why, one that is on shows its key.
	for _, tp := range tips {
		switch {
		case !tp.b.on && tp.b.why != "":
			s.hoverTip(gtx, tp.st, tp.r, tp.b.label+": "+tp.b.why, "", false)
		case tp.b.on:
			s.hoverTip(gtx, tp.st, tp.r, tp.b.tip, tp.b.keys, false)
		}
	}

	body := image.Rect(0, bar.Max.Y, size.X, size.Y)
	listW := min(max(body.Dx()*55/100, gtx.Dp(380)), max(body.Dx()-gtx.Dp(160), body.Dx()/2))
	if t.img == nil && len(t.trail) == 0 {
		listW = body.Dx() // tapes have no BAM
	}
	list := image.Rect(0, body.Min.Y, listW, body.Max.Y)
	s.layoutDiskList(gtx, t, list, rowH, pad, focused)
	if listW < body.Dx() {
		s.layoutBAM(gtx, t, image.Rect(listW, body.Min.Y, body.Max.X, body.Max.Y), pad)
	}
	if clicked != nil {
		clicked()
		gtx.Execute(op.InvalidateCmd{})
	}
	return layout.Dimensions{Size: size}
}

// drawRight draws text ending at x.
func (s *state) drawRight(gtx layout.Context, x, y int, txt string) {
	w := s.textW(gtx, txt, shellTextSp)
	s.drawText(gtx, image.Pt(x-w, y), txt, shellTextSp, tok().TextSecondary, 0)
}

// diskTypeLabel is the type column: "prg", with "*" for a file that was not
// closed and "<" for a locked one.
func diskTypeLabel(e disk.Entry) string {
	s := e.Type.String()
	if !e.Closed {
		s = "*" + s
	}
	if e.Locked {
		s += "<"
	}
	return s
}

func (s *state) layoutDiskList(gtx layout.Context, t *diskTab, r image.Rectangle, rowH, pad int, focused bool) {
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	vis := max(r.Dy()/rowH, 1)
	t.scroll = min(max(t.scroll, 0), max(len(t.ents)-vis, 0))
	if t.sel >= 0 {
		if t.sel < t.scroll {
			t.scroll = t.sel
		}
		if t.sel >= t.scroll+vis {
			t.scroll = t.sel - vis + 1
		}
	}
	// The pointer: wheel and clicks anywhere in the list.
	for _, pe := range areaS(gtx, &t.listTag, r, pointer.Press|pointer.Scroll, pointer.CursorDefault, sem{label: s.tr.T("a11y_disk_dir"), desc: s.tr.T("a11y_tree")}) {
		switch pe.Kind {
		case pointer.Scroll:
			t.scroll = min(max(t.scroll+int(pe.Scroll.Y)/rowH, 0), max(len(t.ents)-vis, 0))
			if pe.Scroll.Y != 0 && int(pe.Scroll.Y)/rowH == 0 {
				t.scroll = min(max(t.scroll+int(sign(pe.Scroll.Y)), 0), max(len(t.ents)-vis, 0))
			}
		case pointer.Press:
			s.disk.focusReq = true
			i := t.scroll + int(pe.Position.Y)/rowH
			if i < 0 || i >= len(t.ents) {
				break
			}
			t.sel = i
			switch {
			case pe.Buttons == pointer.ButtonSecondary:
				s.diskMenu(t, i, r.Min.Add(image.Pt(int(pe.Position.X), int(pe.Position.Y))).Add(s.disk.origin))
			case t.lastRow == i && gtx.Now.Sub(t.lastClick) < 400*time.Millisecond && t.ents[i].Type == disk.CBM:
				s.diskEnter(t, i)
			}
			t.lastRow, t.lastClick = i, gtx.Now
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	if len(t.ents) == 0 {
		msg := s.tr.T("disk_empty")
		if t.entErr != nil {
			msg = s.tr.TF("disk_damaged", map[string]any{"Err": s.diskErr(t.entErr)})
		}
		s.drawText(gtx, image.Pt(r.Min.X+pad, r.Min.Y+pad), msg, shellTextSp, tok().TextSecondary, r.Dx()-2*pad)
		return
	}
	blocksW := s.textW(gtx, "00000", shellTextSp)
	nameX := r.Min.X + pad + blocksW + pad
	typeW := s.textW(gtx, "*prg<  ", shellTextSp)
	nameW := max(r.Dx()-(nameX-r.Min.X)-typeW-2*pad, 40)
	for i := t.scroll; i < len(t.ents) && i < t.scroll+vis+1; i++ {
		e := t.ents[i]
		y := r.Min.Y + (i-t.scroll)*rowH
		row := image.Rect(r.Min.X, y, r.Max.X, y+rowH)
		if i == t.sel {
			c := tok().Hover
			if focused {
				c = tok().Selection
			}
			fill(gtx, row, c)
		}
		ty := y + s.vcenter(gtx, shellTextSp, rowH)
		on := func(c color.NRGBA) color.NRGBA {
			if i == t.sel && focused {
				return tok().OnSelection(c) // text on the selected row keeps its contrast
			}
			return c
		}
		fg := on(tok().Text)
		switch {
		case e.Note != "":
			fg = on(tok().TextSecondary)
		case e.Damaged:
			fg = on(tok().Error)
		}
		blocks := fmt.Sprint(e.Blocks)
		s.drawText(gtx, image.Pt(r.Min.X+pad+blocksW-s.textW(gtx, blocks, shellTextSp), ty), blocks, shellTextSp, on(tok().TextSecondary), 0)
		name := "\"" + disk.Display(e.Name) + "\""
		if e.IsSeparator() {
			fg = on(tok().TextSecondary)
		}
		s.drawText(gtx, image.Pt(nameX, ty), name, shellTextSp, fg, nameW)
		label := diskTypeLabel(e)
		if e.Note != "" {
			label = s.diskNote(e.Note)
		} else if e.Damaged {
			label += " !"
		}
		s.drawText(gtx, image.Pt(nameX+nameW+pad, ty), label, shellTextSp, on(tok().TextSecondary), typeW)
	}
}

// layoutBAM draws every sector of every track, coloured by the file that owns
// it.
func (s *state) layoutBAM(gtx layout.Context, t *diskTab, r image.Rectangle, pad int) {
	im := t.image()
	if im == nil {
		return
	}
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	fill(gtx, image.Rect(r.Min.X, r.Min.Y, r.Min.X+1, r.Max.Y), tok().Border)
	if t.bam == nil {
		t.bam, t.usage = im.BAM(), im.Usage()
	}
	maxSpt := 0
	for _, tr := range t.bam {
		maxSpt = max(maxSpt, len(tr.Used))
	}
	if maxSpt == 0 {
		return
	}
	labelW := s.textW(gtx, "00", shellTextSp) + gtx.Dp(4)
	infoH := s.textH(gtx, shellTextSp) + pad
	legendH := s.textH(gtx, shellTextSp) + pad/2 // the key of the colours, above the grid
	availW := r.Dx() - 2*pad - labelW
	availH := r.Dy() - 2*pad - infoH - legendH
	cs := min(min(availW/maxSpt, availH/max(len(t.bam), 1)), gtx.Dp(diskCellMax))
	cs = max(cs, gtx.Dp(diskCellMin))
	ox, oy := r.Min.X+pad+labelW, r.Min.Y+pad+legendH
	grid := image.Rect(ox, oy, ox+maxSpt*cs, oy+len(t.bam)*cs)
	hoverT, hoverS := -1, -1
	for _, pe := range areaS(gtx, &t.bamTag, grid, pointer.Press|pointer.Move|pointer.Leave, pointer.CursorPointer, sem{label: s.tr.T("a11y_disk_bam"), desc: s.tr.T("a11y_panel")}) {
		tr, sc := int(pe.Position.Y)/cs, int(pe.Position.X)/cs
		if pe.Kind == pointer.Leave || tr < 0 || tr >= len(t.bam) || sc < 0 || sc >= len(t.bam[tr].Used) {
			t.bamSel = [2]int{-1, -1}
			continue
		}
		t.bamSel = [2]int{tr, sc}
		if pe.Kind == pointer.Press {
			if o := t.usage[tr][sc]; o > 0 && o-1 < len(t.ents) {
				t.sel = o - 1
			}
			s.disk.focusReq = true
		}
	}
	if t.bamSel[0] >= 0 {
		hoverT, hoverS = t.bamSel[0], t.bamSel[1]
	}
	selOwner := t.sel + 1
	for i, tr := range t.bam {
		y := oy + i*cs
		if cs >= gtx.Dp(9) || tr.Track%5 == 0 || tr.Track == 1 {
			lbl := fmt.Sprint(tr.Track)
			if y+s.textH(gtx, shellTextSp) <= r.Max.Y {
				s.drawText(gtx, image.Pt(r.Min.X+pad, y+max((cs-s.textH(gtx, shellTextSp))/2, 0)), lbl, shellTextSp, tok().TextSecondary, labelW)
			}
		}
		for sc := range tr.Used {
			o := t.usage[i][sc]
			c := colBamFree()
			switch {
			case o == disk.OwnerSystem:
				c = colBamSystem()
			case o == disk.OwnerOrphan:
				c = colBamOrphan()
			case o > 0:
				c = diskPalette()[(o-1)%len(diskPalette())]
				if o == selOwner {
					c = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
				}
			}
			cell := image.Rect(ox+sc*cs, y, ox+(sc+1)*cs-1, y+cs-1)
			fill(gtx, cell, c)
			if i == hoverT && sc == hoverS {
				outline(gtx, image.Rect(cell.Min.X-1, cell.Min.Y-1, cell.Max.X+1, cell.Max.Y+1), tok().Focus)
			}
		}
	}
	// What is under the pointer.
	if hoverT >= 0 {
		var what string
		o := t.usage[hoverT][hoverS]
		switch {
		case o == disk.OwnerNone:
			what = s.tr.T("disk_owner_free")
		case o == disk.OwnerSystem:
			what = s.tr.T("disk_owner_system")
		case o == disk.OwnerOrphan:
			what = s.tr.T("disk_owner_orphan")
		case o-1 < len(t.ents):
			what = "\"" + disk.ASCII(t.ents[o-1].Name) + "\""
		}
		txt := s.tr.TF("disk_bam_hover", map[string]any{"Track": t.bam[hoverT].Track, "Sector": hoverS, "Owner": what})
		s.drawText(gtx, image.Pt(r.Min.X+pad, r.Max.Y-infoH+pad/2), txt, shellTextSp, tok().TextSecondary, r.Dx()-2*pad)
	}
	s.bamLegend(gtx, r, pad, image.Pt(r.Min.X+pad, r.Min.Y+pad))
}

// bamLegend draws what the colours of the block map mean, from at, as many
// entries as fit in r. A file has its own colour; the selected file is white.
func (s *state) bamLegend(gtx layout.Context, r image.Rectangle, pad int, at image.Point) {
	sw := gtx.Dp(9)
	th := s.textH(gtx, shellTextSp)
	x := at.X
	for _, e := range []struct {
		label string
		c     color.NRGBA
	}{
		{s.tr.T("disk_bam_key_free"), colBamFree()},
		{s.tr.T("disk_bam_key_file"), diskPalette()[0]},
		{s.tr.T("disk_bam_key_sel"), color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}},
		{s.tr.T("disk_bam_key_system"), colBamSystem()},
	} {
		label := e.label
		w := sw + gtx.Dp(4) + s.textW(gtx, label, shellTextSp)
		if x+w > r.Max.X-pad {
			return
		}
		swr := image.Rect(x, at.Y+(th-sw)/2, x+sw, at.Y+(th-sw)/2+sw)
		fill(gtx, swr, e.c)
		outline(gtx, swr, tok().TextSecondary) // the white swatch would vanish on a light panel
		s.drawText(gtx, image.Pt(x+sw+gtx.Dp(4), at.Y), label, shellTextSp, tok().TextSecondary, w)
		x += w + gtx.Dp(10)
	}
}

// diskKeyFilters are the keys the list reads.
func diskKeyFilters(t *diskTab) []event.Filter {
	var fs []event.Filter
	for _, n := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NameHome, key.NameEnd, key.NamePageUp, key.NamePageDown,
		key.NameReturn, key.NameEnter, "R", "I", "E", key.NameDeleteForward, key.NameF2, key.NameDeleteBackward, key.NameLeftArrow, key.NameEscape} {
		fs = append(fs, key.Filter{Focus: &t.keyTag, Name: n})
	}
	fs = append(fs, key.Filter{Focus: &t.keyTag, Name: key.NameUpArrow, Required: key.ModAlt},
		key.Filter{Focus: &t.keyTag, Name: key.NameDownArrow, Required: key.ModAlt},
		key.Filter{Focus: &t.keyTag, Name: "Y", Required: key.ModShortcut},
		key.FocusFilter{Target: &t.keyTag})
	return fs
}

// diskKeys handles the keys of the focused list.
func (s *state) diskKeys(gtx layout.Context, t *diskTab) {
	fs := diskKeyFilters(t)
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		s.diskKey(t, ke.Name, ke.Modifiers)
	}
	cl := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, &t.keyTag)
	cl.Pop()
}

// diskKey is one key press in the list.
func (s *state) diskKey(t *diskTab, name key.Name, mods key.Modifiers) {
	n := len(t.ents)
	move := func(i int) {
		if n > 0 {
			t.sel = min(max(i, 0), n-1)
		}
	}
	switch name {
	case key.NameUpArrow:
		if mods&key.ModAlt != 0 {
			s.diskMove(t, -1)
		} else {
			move(t.sel - 1)
		}
	case key.NameDownArrow:
		if mods&key.ModAlt != 0 {
			s.diskMove(t, 1)
		} else {
			move(t.sel + 1)
		}
	case key.NameHome:
		move(0)
	case key.NameEnd:
		move(n - 1)
	case key.NamePageUp:
		move(t.sel - 10)
	case key.NamePageDown:
		move(t.sel + 10)
	case key.NameReturn, key.NameEnter:
		if t.sel >= 0 && t.sel < n && t.ents[t.sel].Type == disk.CBM {
			s.diskEnter(t, t.sel)
		} else if t.sel >= 0 && t.sel < n && t.ents[t.sel].Type == disk.PRG {
			s.diskRunEntry(t)
		}
	case "R":
		s.diskRunDisk(t)
	case "I":
		if t.writable() {
			s.diskImportDialog(t)
		}
	case "E":
		if t.sel >= 0 && t.sel < n && !t.ents[t.sel].IsSeparator() {
			s.diskExportDialog(t)
		}
	case "Y":
		if t.writable() {
			s.diskRedo(t)
		}
	case key.NameDeleteBackward, key.NameLeftArrow, key.NameEscape:
		if !t.leave() && name == key.NameEscape {
			s.refocus()
		}
	case key.NameDeleteForward:
		s.diskDelete(t)
	case key.NameF2:
		s.diskRename(t)
	}
}

// diskNote words the Note of an entry that is not a file.
func (s *state) diskNote(note string) string {
	switch note {
	case disk.NoteUnknown:
		return s.tr.T("disk_note_unknown")
	case disk.NoteSnapshot:
		return s.tr.T("disk_note_snapshot")
	}
	return s.tr.T("disk_note_outside")
}
