package ui

import (
	"errors"
	"fmt"
	"image"
	"os"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
	"path/filepath"
	"strings"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"pagezero/internal/machine"
	"pagezero/internal/templates"
)

// The "New project" dialog (File menu and palette): pick a template, type a
// name, pick the folder the project folder goes into. Making the folder is
// the business of package templates; this file only asks and shows.

type newProject struct {
	open   bool
	list   []templates.Template
	sel    int
	ed     widget.Editor // the name
	parent string        // the folder to create the project in
	err    string        // translated, shown under the fields
	focus  bool
	scrim  hit
	box    hit
	browse hit
	create hit
	cancel hit
	rows   []*hit
	// top is how far the template list is scrolled, in pixels; reveal asks
	// for the chosen row to be scrolled into view; listAr takes the wheel.
	top    int
	reveal bool
	listAr hit
	// listH and rowH are the list's height and a row's, from the last frame.
	listH, rowH int
	// listR is the list's rectangle from the last frame.
	listR image.Rectangle
	// boxR, createR and cancelR are where the dialog and its buttons were
	// drawn (for tests).
	boxR, createR, cancelR image.Rectangle
	// exp is the chosen RAM expansion (an index into the template's
	// Expansions) of a template for a machine that has them; expBtn
	// cycles it.
	exp    int
	expBtn hit
	// stage is the control the keyboard is on: npName, npExp, npBrowse, npCreate or npCancel.
	// Tab moves it; nav takes the keys while it is not the name. expOpen
	// shows the list of expansions; expRows are its rows.
	stage    int
	nav      hit
	focusNav bool // take the keyboard for nav; repeated until it holds
	expOpen  bool
	expRows  []*hit
	// flt is the filter above the list: it keeps the templates whose name,
	// machine or language holds its text. fltFocus asks for the keyboard
	// (repeated until it holds); fltClear is the button of the empty result.
	flt      widget.Editor
	fltFocus bool
	fltClear hit
	// last remembers the parent folder between uses of the dialog.
	last string
}

// The controls Tab moves through.
const (
	npName = iota
	npFilter
	npExp
	npBrowse
	npCreate
	npCancel
	npStages // how many controls there are
)

// npNext is the control after (dir 1) or before (dir -1) the current one;
// the expansion is skipped for a template that has none.
func (np *newProject) npNext(dir int, hasExp bool) int {
	n := np.stage
	for {
		n = (n + dir + npStages) % npStages
		if n != npExp || hasExp {
			return n
		}
	}
}

// userHome is the home folder (tests replace it).
var userHome = os.UserHomeDir

// defaultProjectsDir is the folder new projects go into unless the user
// picks another: "PageZero Projects" in the home folder (the user profile on
// Windows). It is made when the first project is created there, not before.
// It is empty when the home folder is unknown.
func defaultProjectsDir() string {
	home, err := userHome()
	if err != nil || home == "" || !filepath.IsAbs(home) {
		return ""
	}
	return filepath.Join(home, "PageZero Projects")
}

// recommendedTemplate is the template a first project starts on.
const recommendedTemplate = "asm-irq"

// openNewProject opens the dialog. The template and the parent folder start
// as the last ones used (they are kept in the session), else the recommended
// template and the default projects folder.
func (s *state) openNewProject() {
	np := &s.np
	s.closeMenus()
	s.pal.open = false
	if np.list == nil {
		np.list = templates.All()
		// The recommended template is the first row of the list.
		for i, t := range np.list {
			if t.ID == recommendedTemplate && i > 0 {
				copy(np.list[1:i+1], np.list[:i])
				np.list[0] = t
				break
			}
		}
		np.rows = make([]*hit, len(np.list))
		for i := range np.rows {
			np.rows[i] = new(hit)
		}
		np.ed.SingleLine, np.ed.Submit = true, true
		np.flt.SingleLine, np.flt.Submit = true, true
		// The first project starts on the assembly demo, which the manual
		// recommends; the last template used replaces it.
		for i, t := range np.list {
			if t.ID == recommendedTemplate {
				np.sel = i
			}
		}
		if s.sess != nil && s.sess.NewProjectTemplate != "" {
			for i, t := range np.list {
				if t.ID == s.sess.NewProjectTemplate {
					np.sel = i
				}
			}
		}
	}
	np.open, np.focus, np.err = true, true, ""
	np.stage, np.expOpen, np.focusNav = npName, false, false
	np.reveal, np.top = true, 0
	np.ed.SetText("")
	np.flt.SetText("")
	np.fltFocus = false
	np.parent = np.last
	if np.parent == "" && s.sess != nil {
		np.parent = s.sess.NewProjectParent
	}
	if np.parent == "" {
		np.parent = defaultProjectsDir()
	}
}

func (s *state) closeNewProject() {
	s.np.open = false
	s.refocus()
}

// newProjectError turns an error of package templates into a message.
func (s *state) newProjectError(err error) string {
	switch {
	case errors.Is(err, templates.ErrNameEmpty):
		return s.tr.T("newproj_err_empty")
	case errors.Is(err, templates.ErrNameLong):
		return s.tr.T("newproj_err_long")
	case errors.Is(err, templates.ErrNameChars):
		return s.tr.T("newproj_err_chars")
	case errors.Is(err, templates.ErrNameEdge):
		return s.tr.T("newproj_err_edge")
	case errors.Is(err, templates.ErrNameReserved):
		return s.tr.T("newproj_err_reserved")
	case errors.Is(err, templates.ErrNoParent):
		return s.tr.TF("newproj_err_no_parent", map[string]any{"Folder": s.np.parent})
	case errors.Is(err, templates.ErrExists):
		return s.tr.T("newproj_err_exists")
	}
	return s.tr.TF("newproj_err_other", map[string]any{"Err": s.osErrText(err)})
}

// createProject makes the project and opens it. On a mistake the dialog
// stays open and says what is wrong.
func (s *state) createProject() {
	np := &s.np
	if np.sel < 0 || np.sel >= len(np.list) {
		return
	}
	if !s.npShown(np.sel) {
		np.err = s.tr.T("newproj_filter_none")
		return
	}
	name := np.ed.Text()
	var opt templates.Options
	if exps := np.list[np.sel].Expansions(); len(exps) > 0 {
		opt.Expansion = exps[min(max(np.exp, 0), len(exps)-1)]
	}
	if def := defaultProjectsDir(); def != "" && np.parent == def {
		_ = os.MkdirAll(def, 0o755) // made on demand; a failure shows as "no parent"
	}
	dir, err := templates.CreateWith(np.list[np.sel].ID, name, np.parent, opt)
	if err != nil {
		np.err = s.newProjectError(err)
		return
	}
	np.last = np.parent
	if s.sess != nil {
		s.sess.NewProjectTemplate, s.sess.NewProjectParent = np.list[np.sel].ID, np.parent
		s.touch()
	}
	np.open = false
	s.openFolderPath(dir)
}

// npNavKeys handles the keys while the keyboard is on the expansion or the
// Browse button: Tab and Shift+Tab move on, Enter and Space act, Escape
// closes the list or the dialog.
func (s *state) npNavKeys(gtx layout.Context, hasExps bool) {
	np := &s.np
	if np.focusNav {
		// The router knows the tag only after the frame that registered
		// its filters, so the request is repeated until it holds.
		if gtx.Focused(&np.nav) {
			np.focusNav = false
		} else {
			gtx.Execute(key.FocusCmd{Tag: &np.nav})
		}
	}
	fs := []event.Filter{key.FocusFilter{Target: &np.nav}}
	for _, n := range []key.Name{key.NameEscape, key.NameTab, key.NameReturn, key.NameEnter, key.NameSpace, key.NameUpArrow, key.NameDownArrow} {
		fs = append(fs, key.Filter{Focus: &np.nav, Name: n}, key.Filter{Focus: &np.nav, Name: n, Required: key.ModShift})
	}
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			return
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		s.npNavKey(gtx, ke, hasExps)
		if !np.open {
			return
		}
	}
}

// npNavKey is one key of npNavKeys; tests call it too.
func (s *state) npNavKey(gtx layout.Context, ke key.Event, hasExps bool) {
	np := &s.np
	exps := 0
	if np.sel >= 0 && np.sel < len(np.list) {
		exps = len(np.list[np.sel].Expansions())
	}
	back := func() {
		np.stage, np.expOpen, np.focusNav = npName, false, false
		np.focus = true
	}
	switch ke.Name {
	case key.NameEscape:
		if np.expOpen {
			np.expOpen = false
			return
		}
		s.closeNewProject()
	case key.NameTab:
		dir := 1
		if ke.Modifiers.Contain(key.ModShift) {
			dir = -1
		}
		np.expOpen = false
		np.stage = np.npNext(dir, hasExps)
		switch np.stage {
		case npName:
			back()
		case npFilter:
			np.focusNav, np.fltFocus = false, true
		}
	case key.NameUpArrow:
		if np.expOpen && exps > 0 {
			np.exp = (np.exp + exps - 1) % exps
		}
	case key.NameDownArrow:
		if np.expOpen && exps > 0 {
			np.exp = (np.exp + 1) % exps
		} else if np.stage == npExp && exps > 0 {
			np.expOpen = true
		}
	case key.NameReturn, key.NameEnter, key.NameSpace:
		switch {
		case np.stage == npBrowse:
			if !s.probeFire(&np.browse) {
				s.browseNewProject()
			}
		case np.stage == npCreate:
			if !s.probeFire(&np.create) {
				s.createProject()
			}
		case np.stage == npCancel:
			if !s.probeFire(&np.cancel) {
				s.closeNewProject()
			}
		case np.stage == npExp:
			if !s.probeFire(&np.expBtn) {
				np.expOpen = !np.expOpen
			}
		}
	}
}

func (s *state) browseNewProject() {
	s.ask1(s.dlg.chooseFolder, func(p string) {
		s.np.parent, s.np.err = p, ""
	})
}

// expansionText names a RAM expansion of the VIC-20 in the dialog, with the
// address BASIC (and the program) starts at.
func (s *state) expansionText(exp string) string {
	m, ok := machine.VIC20For(exp)
	if !ok {
		return exp
	}
	load := fmt.Sprintf("$%04X", m.BasicStart)
	if exp == "none" {
		return s.tr.TF("newproj_exp_none", map[string]any{"Load": load})
	}
	return s.tr.TF("newproj_exp_size", map[string]any{"Size": strings.TrimSuffix(exp, "k"), "Load": load})
}

// templateTitle and templateDesc are the translated texts of a template.
// Every message is named by a literal so the translation checks see it.
func (s *state) templateTitle(id string) string {
	switch id {
	case "basic-game":
		return s.tr.T("template_basic_game_title")
	case "sbasic-asm":
		return s.tr.T("template_sbasic_asm_title")
	case "simons-basic":
		return s.tr.T("template_simons_basic_title")
	case "tsb":
		return s.tr.T("template_tsb_title")
	case "asm-irq":
		return s.tr.T("template_asm_irq_title")
	case "c-cc65":
		return s.tr.T("template_c_cc65_title")
	case "c-oscar64":
		return s.tr.T("template_c_oscar64_title")
	case "c-llvm-mos":
		return s.tr.T("template_c_llvm_mos_title")
	case "prog8":
		return s.tr.T("template_prog8_title")
	case "durexforth":
		return s.tr.T("template_durexforth_title")
	case "comal-hello":
		return s.tr.T("template_comal_hello_title")
	case "pascal-hello":
		return s.tr.T("template_pascal_hello_title")
	case "logo":
		return s.tr.T("template_logo_title")
	case "rascal":
		return s.tr.T("template_rascal_title")
	case "intro":
		return s.tr.T("template_intro_title")
	case "trackmo":
		return s.tr.T("template_trackmo_title")
	case "cart-8k":
		return s.tr.T("template_cart_8k_title")
	case "cart-easyflash":
		return s.tr.T("template_cart_easyflash_title")
	case "vic20-asm":
		return s.tr.T("template_vic20_asm_title")
	case "plus4-basic":
		return s.tr.T("template_plus4_basic_title")
	case "plus4-asm":
		return s.tr.T("template_plus4_asm_title")
	case "c128-basic":
		return s.tr.T("template_c128_basic_title")
	case "c128-asm":
		return s.tr.T("template_c128_asm_title")
	case "x16-basic":
		return s.tr.T("template_x16_basic_title")
	case "x16-asm":
		return s.tr.T("template_x16_asm_title")
	case "mega65-basic":
		return s.tr.T("template_mega65_basic_title")
	case "mega65-asm":
		return s.tr.T("template_mega65_asm_title")
	}
	return id
}

func (s *state) templateDesc(id string) string {
	switch id {
	case "basic-game":
		return s.tr.T("template_basic_game_desc")
	case "sbasic-asm":
		return s.tr.T("template_sbasic_asm_desc")
	case "simons-basic":
		return s.tr.T("template_simons_basic_desc")
	case "tsb":
		return s.tr.T("template_tsb_desc")
	case "asm-irq":
		return s.tr.T("template_asm_irq_desc")
	case "c-cc65":
		return s.tr.T("template_c_cc65_desc")
	case "c-oscar64":
		return s.tr.T("template_c_oscar64_desc")
	case "c-llvm-mos":
		return s.tr.T("template_c_llvm_mos_desc")
	case "prog8":
		return s.tr.T("template_prog8_desc")
	case "durexforth":
		return s.tr.T("template_durexforth_desc")
	case "comal-hello":
		return s.tr.T("template_comal_hello_desc")
	case "pascal-hello":
		return s.tr.T("template_pascal_hello_desc")
	case "logo":
		return s.tr.T("template_logo_desc")
	case "rascal":
		return s.tr.T("template_rascal_desc")
	case "intro":
		return s.tr.T("template_intro_desc")
	case "trackmo":
		return s.tr.T("template_trackmo_desc")
	case "cart-8k":
		return s.tr.T("template_cart_8k_desc")
	case "cart-easyflash":
		return s.tr.T("template_cart_easyflash_desc")
	case "vic20-asm":
		return s.tr.T("template_vic20_asm_desc")
	case "plus4-basic":
		return s.tr.T("template_plus4_basic_desc")
	case "plus4-asm":
		return s.tr.T("template_plus4_asm_desc")
	case "c128-basic":
		return s.tr.T("template_c128_basic_desc")
	case "c128-asm":
		return s.tr.T("template_c128_asm_desc")
	case "x16-basic":
		return s.tr.T("template_x16_basic_desc")
	case "x16-asm":
		return s.tr.T("template_x16_asm_desc")
	case "mega65-basic":
		return s.tr.T("template_mega65_basic_desc")
	case "mega65-asm":
		return s.tr.T("template_mega65_asm_desc")
	}
	return ""
}

func (s *state) layoutNewProject(gtx layout.Context) {
	np := &s.np
	if !np.open {
		return
	}
	win := gtx.Constraints.Max
	fill(gtx, image.Rectangle{Max: win}, tok().Scrim)
	_ = area(gtx, &np.scrim, image.Rectangle{Max: win}, pointer.Press, pointer.CursorDefault)
	win.Y -= s.toastReserve(gtx) // the box leaves the toasts their room

	if np.focus {
		np.focus = false
		gtx.Execute(key.FocusCmd{Tag: &np.ed})
	}
	// My keys first: the editor would take Up and Down for itself.
	hasExps := false
	if np.sel >= 0 && np.sel < len(np.list) {
		hasExps = len(np.list[np.sel].Expansions()) > 0
	}
	var fs []event.Filter
	fs = append(fs, key.Filter{Focus: &np.ed, Name: key.NameTab, Required: key.ModShift})
	for _, n := range []key.Name{key.NameEscape, key.NameUpArrow, key.NameDownArrow, key.NameTab, key.NamePageUp, key.NamePageDown} {
		fs = append(fs, key.Filter{Focus: &np.ed, Name: n})
	}
	// Home and End stay with the name; with the shortcut key they move in the list.
	fs = append(fs, key.Filter{Focus: &np.ed, Name: key.NameHome, Required: key.ModShortcut},
		key.Filter{Focus: &np.ed, Name: key.NameEnd, Required: key.ModShortcut})
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		switch ke.Name {
		case key.NameEscape:
			s.closeNewProject()
			return
		case key.NameUpArrow:
			s.npMove(-1)
		case key.NameDownArrow:
			s.npMove(1)
		case key.NamePageUp:
			s.npMove(-np.page())
		case key.NamePageDown:
			s.npMove(np.page())
		case key.NameHome:
			s.npMoveTo(false)
		case key.NameEnd:
			s.npMoveTo(true)
		case key.NameTab:
			np.stage = npName
			// Tab leaves the name for the next control; it does not open
			// the folder chooser (Enter on Browse does).
			dir := 1
			if ke.Modifiers.Contain(key.ModShift) {
				dir = -1
			}
			np.stage = np.npNext(dir, hasExps)
			if np.stage == npFilter {
				np.fltFocus = true
			} else {
				np.focusNav = true
			}
		}
	}
	if np.fltFocus {
		if gtx.Focused(&np.flt) {
			np.fltFocus = false
		} else {
			gtx.Execute(key.FocusCmd{Tag: &np.flt})
		}
	}
	if s.npFilterKeys(gtx, hasExps) {
		return
	}
	s.npNavKeys(gtx, hasExps)
	for {
		ev, ok := np.flt.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			np.err = ""
			np.reveal, np.top = true, 0
			s.npKeepSel()
		case widget.SubmitEvent:
			s.npFilterEnter()
			if !np.open {
				return
			}
		}
	}
	for {
		ev, ok := np.ed.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			np.err = ""
		case widget.SubmitEvent:
			s.createProject()
			if !np.open {
				return
			}
		}
	}

	titleSp, bodySp, descSp := unit.Sp(14), unit.Sp(13), unit.Sp(12)
	pad, gap := gtx.Dp(16), gtx.Dp(8)
	rowH, fieldH := gtx.Dp(22), gtx.Dp(26)
	boxW := min(gtx.Dp(540), win.X-2*gtx.Dp(20))
	innerW := boxW - 2*pad
	labelW := gtx.Dp(90)
	titleH := s.textH(gtx, titleSp)
	descH := 2 * s.textH(gtx, descSp)
	btnH := gtx.Dp(28)
	// A template for a machine with RAM expansions gets a row to pick one.
	var exps []string
	if np.sel >= 0 && np.sel < len(np.list) {
		exps = np.list[np.sel].Expansions()
	}
	expH := 0
	if len(exps) > 0 {
		expH = fieldH + gap
	}
	fltH := btnH
	topH := pad + titleH + gap + s.textH(gtx, bodySp) + gap/2 + fltH + gap/2
	// The line with the whole path of the new folder is under the fields.
	pathH := s.textH(gtx, descSp) + gap/2
	bottomH := gap + descH + gap + expH + fieldH + gap + fieldH + gap + pathH + s.textH(gtx, bodySp) + gap + btnH + pad
	vrows := s.npVisualRows()
	// The dialog always fits the window; the template list takes what is left.
	// The in-window menu bar stays visible above it.
	topM := gtx.Dp(16)
	if !s.nm.on() {
		topM = gtx.Dp(menuBarDp) + gtx.Dp(8)
	}
	// The box is as high as the whole list would make it, so it does not
	// change size while a filter is typed.
	boxH := min(topH+len(s.npRowsOf(false))*rowH+bottomH, max(win.Y-topM-gtx.Dp(16), topH+bottomH))
	listH := max(boxH-topH-bottomH, 0)
	np.listH, np.rowH = listH, rowH
	boxTop := max((win.Y-boxH)/4, topM)
	box := image.Rect((win.X-boxW)/2, boxTop, (win.X+boxW)/2, boxTop+boxH)
	np.boxR = box
	_ = areaS(gtx, &np.box, box, pointer.Press, pointer.CursorDefault, s.dlgSem(s.tr.T("newproj_title")))
	kit.Card(gtx.Ops, gtx, box) // rounded, like every floating card
	s.toasts.dlg = s.toasts.dlg.Union(box)
	// The key tag for the controls after the name needs an area to take the
	// focus; one pixel at the corner is enough.
	_ = areaS(gtx, &np.nav, image.Rectangle{Min: box.Min, Max: box.Min.Add(image.Pt(1, 1))}, pointer.Press, pointer.CursorDefault, s.dlgSem(s.tr.T("newproj_title")))

	x0 := box.Min.X + pad
	y := box.Min.Y + pad
	s.drawDialogTitle(gtx, image.Pt(x0, y), s.tr.T("newproj_title"), innerW)
	y += titleH + gap
	s.drawText(gtx, image.Pt(x0, y), s.tr.T("newproj_template"), bodySp, tok().TextSecondary, innerW)
	y += s.textH(gtx, bodySp) + gap/2

	// The filter: the shared bordered field with a search icon.
	{
		ic := gtx.Dp(14)
		icons.Draw(gtx.Ops, icons.Search, image.Rect(x0, y+(fltH-ic)/2, x0+ic, y+(fltH-ic)/2+ic), tok().TextSecondary)
		s.barInput(gtx, &np.flt, image.Rect(x0+ic+gap, y, x0+innerW, y+fltH), s.tr.T("newproj_filter_hint"), false)
		y += fltH + gap/2
	}

	// The list: grouped by machine, scrolled inside its own area.
	total := len(vrows) * rowH
	np.top = min(max(np.top, 0), max(total-listH, 0))
	if np.reveal {
		np.reveal = false
		for i, vr := range vrows {
			if vr.idx != np.sel {
				continue
			}
			first := i
			if i > 0 && vrows[i-1].idx < 0 {
				first = i - 1 // keep the machine's header with its first row
			}
			if first*rowH < np.top {
				np.top = first * rowH
			} else if (i+1)*rowH > np.top+listH {
				np.top = (i+1)*rowH - listH
			}
		}
		np.top = min(max(np.top, 0), max(total-listH, 0))
	}
	listR := image.Rect(box.Min.X+gtx.Dp(2), y, box.Max.X-gtx.Dp(2), y+listH)
	np.listR = listR
	// The wheel scrolls the list over its header bands and over its rows
	// alike: the rows are rowS areas, which pass the wheel on to this one.
	for _, ev := range area(gtx, &np.listAr, listR, pointer.Scroll, pointer.CursorDefault) {
		if ev.Kind == pointer.Scroll {
			d := 0
			if ev.Scroll.Y > 0 {
				d = 3 * rowH
			} else if ev.Scroll.Y < 0 {
				d = -3 * rowH
			}
			np.top = min(max(np.top+d, 0), max(total-listH, 0))
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	// The list is a framed box of its own, so its group headers read as
	// section titles of the box and not as rows that can be clicked.
	fill(gtx, listR, tok().Base)
	func() {
		defer clip.Rect(listR).Push(gtx.Ops).Pop()
		for i, vr := range vrows {
			ry := y + i*rowH - np.top
			if ry+rowH <= listR.Min.Y || ry >= listR.Max.Y {
				continue
			}
			r := image.Rect(listR.Min.X, ry, listR.Max.X, ry+rowH)
			if vr.idx < 0 {
				// A section header: a band of the chrome colour, bold
				// capitals, a line under it. It has no hit area, no hover
				// and no selection; Up and Down skip it.
				fill(gtx, r, tok().Chrome)
				fill(gtx, image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), tok().Border)
				s.drawRunFont(gtx, image.Pt(x0, ry+s.vcenter(gtx, descSp, rowH)), strings.ToUpper(vr.head), descSp, tok().TextSecondary, innerW, font.Font{Typeface: s.th.Face, Weight: font.Bold})
				continue
			}
			t := np.list[vr.idx]
			for _, pe := range rowS(gtx, np.rows[vr.idx], r, pointer.Press, pointer.CursorPointer, sem{role: roleTab, label: s.templateTitle(t.ID), selected: vr.idx == np.sel}) {
				if pe.Kind == pointer.Press {
					np.sel = vr.idx
					gtx.Execute(op.InvalidateCmd{})
				}
			}
			if vr.idx == np.sel {
				fill(gtx, r, tok().Selection)
			}
			bw := 0
			if t.Needs == "" {
				// Builds with what PageZero brings: no other program needed.
				badge := s.tr.T("newproj_badge_builtin")
				if t.ID == recommendedTemplate {
					badge = s.tr.T("newproj_badge_recommended")
				}
				bw = s.textW(gtx, badge, descSp) + gtx.Dp(14)
				bc := tok().TextSecondary
				if vr.idx == np.sel {
					bc = tok().OnSelection(bc) // the selected row is filled with Selection
				}
				s.drawText(gtx, image.Pt(listR.Max.X-bw-gtx.Dp(10), ry+s.vcenter(gtx, descSp, rowH)), badge, descSp, bc, bw)
			} else {
				// Needs another program: say which, so the row explains why
				// it may not build yet.
				badge := s.tr.TF("newproj_badge_needs", map[string]any{"Tool": strings.TrimPrefix(t.Needs, "the ")})
				bw = min(s.textW(gtx, badge, descSp)+gtx.Dp(14), innerW*2/5)
				bc := tok().TextSecondary
				if vr.idx == np.sel {
					bc = tok().OnSelection(bc)
				}
				s.drawText(gtx, image.Pt(listR.Max.X-bw-gtx.Dp(10), ry+s.vcenter(gtx, descSp, rowH)), badge, descSp, bc, bw)
			}
			s.drawText(gtx, image.Pt(x0+gtx.Dp(14), ry+s.vcenter(gtx, bodySp, rowH)), s.templateTitle(t.ID), bodySp, tok().Text, innerW-gtx.Dp(14)-bw)
		}
	}()
	if len(vrows) == 0 && listH > 0 {
		// No template matches: say so and give a way back.
		ty := listR.Min.Y + gtx.Dp(10)
		s.drawText(gtx, image.Pt(x0+gtx.Dp(14), ty), s.tr.T("newproj_filter_none"), bodySp, tok().TextSecondary, innerW-gtx.Dp(14))
		cl := s.tr.T("newproj_filter_clear")
		cw := s.textW(gtx, cl, bodySp) + 2*gtx.Dp(14)
		cr := image.Rect(x0+gtx.Dp(14), ty+s.textH(gtx, bodySp)+gap, x0+gtx.Dp(14)+cw, ty+s.textH(gtx, bodySp)+gap+fieldH)
		if cr.Max.Y <= listR.Max.Y {
			s.dialogBtn(gtx, &np.fltClear, cr, cl, bodySp, false, s.npClearFilter)
		}
	}
	if listH > 0 {
		outline(gtx, listR, tok().Border)
	}
	if total > listH && listH > 0 {
		th := max(listH*listH/total, gtx.Dp(16))
		ty := y + (listH-th)*np.top/max(total-listH, 1)
		fill(gtx, image.Rect(listR.Max.X-gtx.Dp(4), ty, listR.Max.X, ty+th), tok().Border)
	}
	y = box.Max.Y - bottomH + gap

	// What the chosen template is, and what it needs to build.
	if np.sel >= 0 && np.sel < len(np.list) && s.npShown(np.sel) {
		t := np.list[np.sel]
		desc := s.templateDesc(t.ID)
		if t.Needs != "" {
			desc += " " + s.tr.TF("newproj_needs", map[string]any{"Tool": t.Needs})
		}
		lb := material.Label(s.th, descSp, desc)
		lb.Color, lb.MaxLines = tok().TextSecondary, 2
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(innerW, descH)}
		func() {
			defer op.Offset(image.Pt(x0, y)).Push(gtx.Ops).Pop()
			lb.Layout(g)
		}()
	}
	y += descH + gap

	// The RAM expansion: a drop-down. The list opens under the button and is
	// drawn last, over the fields below.
	var expDrop func()
	if len(exps) > 0 {
		np.exp = min(max(np.exp, 0), len(exps)-1)
		s.drawText(gtx, image.Pt(x0, y+s.vcenter(gtx, bodySp, fieldH)), s.tr.T("newproj_expansion"), bodySp, tok().TextSecondary, labelW)
		label := s.expansionText(exps[np.exp]) + "  ▾"
		er := image.Rect(x0+labelW, y, x0+labelW+s.textW(gtx, label, bodySp)+2*gtx.Dp(14), y+fieldH)
		s.dialogBtn(gtx, &np.expBtn, er, label, bodySp, false, func() { np.expOpen = !np.expOpen; np.stage = npExp })
		if np.stage == npExp && gtx.Focused(&np.nav) {
			outline(gtx, er, tok().Focus)
			s.probeFocus(&np.expBtn)
		}
		if np.expOpen {
			expDrop = func() { s.npExpList(gtx, exps, er, bodySp) }
		}
		y += expH
	}

	// The name.
	s.drawText(gtx, image.Pt(x0, y+s.vcenter(gtx, bodySp, fieldH)), s.tr.T("newproj_name"), bodySp, tok().TextSecondary, labelW)
	in := image.Rect(x0+labelW, y, box.Max.X-pad, y+fieldH)
	fill(gtx, in, tok().Base)
	outline(gtx, in, tok().Focus)
	func() {
		np.ed.SemanticLabel = s.tr.T("newproj_name")
		m := material.Editor(s.th, &np.ed, "")
		m.TextSize, m.Color = bodySp, tok().Text
		kit.LineEditor(gtx, s.th, m, in, gtx.Dp(6))
	}()
	y += fieldH + gap

	// The folder, and the button that picks it.
	s.drawText(gtx, image.Pt(x0, y+s.vcenter(gtx, bodySp, fieldH)), s.tr.T("newproj_folder"), bodySp, tok().TextSecondary, labelW)
	bl := s.tr.T("newproj_browse")
	bw := s.textW(gtx, bl, bodySp) + 2*gtx.Dp(14)
	br := image.Rect(box.Max.X-pad-bw, y, box.Max.X-pad, y+fieldH)
	s.dialogBtn(gtx, &np.browse, br, bl, bodySp, false, s.browseNewProject)
	if np.stage == npBrowse && gtx.Focused(&np.nav) {
		outline(gtx, br, tok().Focus)
		s.probeFocus(&np.browse)
	}
	pr := image.Rect(x0+labelW, y, br.Min.X-gap, y+fieldH)
	s.drawText(gtx, image.Pt(pr.Min.X, y+s.vcenter(gtx, bodySp, fieldH)), np.parent, bodySp, tok().Text, pr.Dx())
	y += fieldH + gap/2

	// The whole path of the folder the project will be made in.
	name := strings.TrimSpace(np.ed.Text())
	if name == "" {
		name = s.tr.T("newproj_name_placeholder")
	}
	s.drawText(gtx, image.Pt(x0+labelW, y), s.tr.TF("newproj_target", map[string]any{"Path": filepath.Join(np.parent, name)}), descSp, tok().TextSecondary, innerW-labelW)
	y += pathH

	// The mistake, if any.
	if np.err != "" {
		s.drawText(gtx, image.Pt(x0, y), np.err, bodySp, tok().Error, innerW)
	}
	y += s.textH(gtx, bodySp) + gap

	// Buttons, right-aligned: Create is the default.
	cl, kl := s.tr.T("newproj_create"), s.tr.T("btn_cancel")
	cw := s.textW(gtx, cl, bodySp) + 2*gtx.Dp(14)
	kw := s.textW(gtx, kl, bodySp) + 2*gtx.Dp(14)
	cr := image.Rect(box.Max.X-pad-cw, y, box.Max.X-pad, y+btnH)
	kr := image.Rect(cr.Min.X-gap-kw, y, cr.Min.X-gap, y+btnH)
	np.createR, np.cancelR = cr, kr
	s.dialogBtn(gtx, &np.create, cr, cl, bodySp, true, s.createProject)
	if np.stage == npCreate && gtx.Focused(&np.nav) {
		outline(gtx, cr, tok().Focus)
		s.probeFocus(&np.create)
	}
	if np.open {
		s.dialogBtn(gtx, &np.cancel, kr, kl, bodySp, false, s.closeNewProject)
		if np.stage == npCancel && gtx.Focused(&np.nav) {
			outline(gtx, kr, tok().Focus)
			s.probeFocus(&np.cancel)
		}
	}
	if expDrop != nil {
		expDrop()
	}
}

// npExpList draws the open list of RAM expansions under the button r.
func (s *state) npExpList(gtx layout.Context, exps []string, r image.Rectangle, sp unit.Sp) {
	np := &s.np
	for len(np.expRows) < len(exps) {
		np.expRows = append(np.expRows, new(hit))
	}
	rowH := gtx.Dp(24)
	w := r.Dx()
	for _, e := range exps {
		w = max(w, s.textW(gtx, s.expansionText(e), sp)+gtx.Dp(28))
	}
	box := image.Rect(r.Min.X, r.Max.Y+gtx.Dp(2), r.Min.X+w, r.Max.Y+gtx.Dp(2)+len(exps)*rowH)
	kit.Card(gtx.Ops, gtx, box)
	for i, e := range exps {
		rr := image.Rect(box.Min.X+gtx.Dp(2), box.Min.Y+i*rowH, box.Max.X-gtx.Dp(2), box.Min.Y+(i+1)*rowH)
		for _, pe := range areaS(gtx, np.expRows[i], rr, pointer.Press, pointer.CursorPointer, sem{role: roleButton, label: s.expansionText(e), selected: i == np.exp}) {
			if pe.Kind == pointer.Press {
				np.exp, np.expOpen = i, false
				gtx.Execute(op.InvalidateCmd{})
			}
		}
		if i == np.exp {
			fill(gtx, rr, tok().Selection)
		}
		s.drawText(gtx, image.Pt(rr.Min.X+gtx.Dp(10), rr.Min.Y+s.vcenter(gtx, sp, rowH)), s.expansionText(e), sp, tok().Text, rr.Dx()-gtx.Dp(12))
	}
}

// npRow is a row of the template list: a machine's header (idx -1) or a
// template (idx into np.list).
type npRow struct {
	head string
	idx  int
}

// page is how many templates a PageUp or PageDown moves.
func (np *newProject) page() int {
	if np.rowH <= 0 {
		return 8
	}
	return max(np.listH/np.rowH-1, 1)
}

// npVisualRows lists the templates with a header at each change of machine.
func (s *state) npVisualRows() []npRow { return s.npRowsOf(true) }

// npRowsOf is npVisualRows with or without the filter applied.
func (s *state) npRowsOf(filtered bool) []npRow {
	var out []npRow
	prev := "\x00"
	for i, t := range s.np.list {
		if filtered && !s.npShown(i) {
			continue
		}
		if t.Machine != prev {
			prev = t.Machine
			out = append(out, npRow{head: s.machineGroup(t.Machine), idx: -1})
		}
		out = append(out, npRow{idx: i})
	}
	return out
}

// machineGroup is the header of a machine's templates.
func (s *state) machineGroup(id string) string {
	switch id {
	case machine.VIC20ID:
		return s.tr.T("newproj_group_vic20")
	case machine.Plus4ID:
		return s.tr.T("newproj_group_plus4")
	case machine.C128ID:
		return s.tr.T("newproj_group_c128")
	case machine.X16ID:
		return s.tr.T("newproj_group_x16")
	case machine.MEGA65ID:
		return s.tr.T("newproj_group_mega65")
	}
	return s.tr.T("newproj_group_c64")
}

// npShown reports whether template i passes the filter: every word of the
// filter (case-insensitive, any order) is a substring of the template's name,
// machine group, language or tool, or of its id. An empty filter shows all.
func (s *state) npShown(i int) bool {
	q := strings.ToLower(strings.TrimSpace(s.np.flt.Text()))
	if q == "" {
		return true
	}
	if i < 0 || i >= len(s.np.list) {
		return false
	}
	t := s.np.list[i]
	hay := strings.ToLower(s.templateTitle(t.ID) + "\n" + s.machineGroup(t.Machine) + "\n" + t.Needs + "\n" + t.ID)
	for _, w := range strings.Fields(q) {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}

// npShownList is the indexes of the templates the filter lets through.
func (s *state) npShownList() []int {
	var out []int
	for i := range s.np.list {
		if s.npShown(i) {
			out = append(out, i)
		}
	}
	return out
}

// npKeepSel keeps the selection on a shown template: when the chosen one is
// filtered out, the first match is chosen.
func (s *state) npKeepSel() {
	np := &s.np
	if s.npShown(np.sel) {
		return
	}
	if v := s.npShownList(); len(v) > 0 {
		np.sel = v[0]
	}
}

// npMove moves the selection by d shown templates, stopping at the ends.
func (s *state) npMove(d int) {
	np := &s.np
	v := s.npShownList()
	if len(v) == 0 {
		return
	}
	pos := -1
	for i, idx := range v {
		if idx == np.sel {
			pos = i
		}
	}
	if pos < 0 {
		pos = 0
		d = max(d, 0)
		if d > 0 {
			d--
		}
	}
	np.sel, np.reveal = v[clampSel(pos+d, len(v))], true
}

// npMoveTo selects the last (or first) shown template.
func (s *state) npMoveTo(last bool) {
	v := s.npShownList()
	if len(v) == 0 {
		return
	}
	s.np.sel, s.np.reveal = v[0], true
	if last {
		s.np.sel = v[len(v)-1]
	}
}

// npClearFilter empties the filter and gives the keyboard to it.
func (s *state) npClearFilter() {
	np := &s.np
	np.flt.SetText("")
	np.reveal, np.top = true, 0
	np.err = ""
	s.npKeepSel()
}

// npFilterEnter is Enter in the filter: with no name yet it hands the keyboard
// to the name; with a name it creates the project from the selected template,
// exactly as Create does. With no template matching it does nothing.
func (s *state) npFilterEnter() {
	np := &s.np
	if len(s.npShownList()) == 0 {
		return
	}
	if np.ed.Text() == "" {
		np.stage, np.focus = npName, true
		return
	}
	s.createProject()
}

// npFilterKeys handles the keys of the filter: Up, Down and the page keys move
// the selection in the list, Escape clears the text (and closes the dialog
// when it is empty), Tab and Shift+Tab move to the next and the previous
// control. It reports that the dialog closed.
func (s *state) npFilterKeys(gtx layout.Context, hasExps bool) bool {
	np := &s.np
	var fs []event.Filter
	fs = append(fs, key.Filter{Focus: &np.flt, Name: key.NameTab, Required: key.ModShift})
	for _, n := range []key.Name{key.NameEscape, key.NameUpArrow, key.NameDownArrow, key.NameTab, key.NamePageUp, key.NamePageDown} {
		fs = append(fs, key.Filter{Focus: &np.flt, Name: n})
	}
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			return false
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		switch ke.Name {
		case key.NameEscape:
			if np.flt.Text() != "" {
				s.npClearFilter()
				continue
			}
			s.closeNewProject()
			return true
		case key.NameUpArrow:
			s.npMove(-1)
		case key.NameDownArrow:
			s.npMove(1)
		case key.NamePageUp:
			s.npMove(-np.page())
		case key.NamePageDown:
			s.npMove(np.page())
		case key.NameTab:
			dir := 1
			if ke.Modifiers.Contain(key.ModShift) {
				dir = -1
			}
			np.stage = npFilter
			np.stage = np.npNext(dir, hasExps)
			if np.stage == npName {
				np.focus = true
			} else {
				np.focusNav = true
			}
		}
	}
}
