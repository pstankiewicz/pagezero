package ui

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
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
	// exp is the chosen RAM expansion (an index into the template's
	// Expansions) of a template for a machine that has them; expBtn
	// cycles it.
	exp    int
	expBtn hit
	// last remembers the parent folder between uses of the dialog.
	last string
}

// openNewProject opens the dialog. The parent folder starts as the folder
// above the current project, or the home folder.
func (s *state) openNewProject() {
	np := &s.np
	s.closeMenus()
	s.pal.open = false
	if np.list == nil {
		np.list = templates.All()
		np.rows = make([]*hit, len(np.list))
		for i := range np.rows {
			np.rows[i] = new(hit)
		}
		np.ed.SingleLine, np.ed.Submit = true, true
	}
	np.open, np.focus, np.err = true, true, ""
	np.ed.SetText("")
	np.parent = np.last
	if np.parent == "" {
		if root := s.exp.rootPath(); root != "" {
			np.parent = filepath.Dir(root)
		} else if home, err := os.UserHomeDir(); err == nil {
			np.parent = home
		}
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
		return s.tr.T("newproj_err_no_parent")
	case errors.Is(err, templates.ErrExists):
		return s.tr.T("newproj_err_exists")
	}
	return s.tr.TF("newproj_err_other", map[string]any{"Err": err})
}

// createProject makes the project and opens it. On a mistake the dialog
// stays open and says what is wrong.
func (s *state) createProject() {
	np := &s.np
	if np.sel < 0 || np.sel >= len(np.list) {
		return
	}
	name := np.ed.Text()
	var opt templates.Options
	if exps := np.list[np.sel].Expansions(); len(exps) > 0 {
		opt.Expansion = exps[min(max(np.exp, 0), len(exps)-1)]
	}
	dir, err := templates.CreateWith(np.list[np.sel].ID, name, np.parent, opt)
	if err != nil {
		np.err = s.newProjectError(err)
		return
	}
	np.last = np.parent
	np.open = false
	s.openFolderPath(dir)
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

	if np.focus {
		np.focus = false
		gtx.Execute(key.FocusCmd{Tag: &np.ed})
	}
	// My keys first: the editor would take Up and Down for itself.
	var fs []event.Filter
	for _, n := range []key.Name{key.NameEscape, key.NameUpArrow, key.NameDownArrow, key.NameTab} {
		fs = append(fs, key.Filter{Focus: &np.ed, Name: n})
	}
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
			np.sel = max(np.sel-1, 0)
		case key.NameDownArrow:
			np.sel = min(np.sel+1, len(np.list)-1)
		case key.NameTab:
			s.browseNewProject()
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
	boxH := expH + pad + titleH + gap + s.textH(gtx, bodySp) + gap/2 + len(np.list)*rowH + gap + descH + gap +
		fieldH + gap + fieldH + gap + s.textH(gtx, bodySp) + gap + btnH + pad
	box := image.Rect((win.X-boxW)/2, max((win.Y-boxH)/4, 0), (win.X+boxW)/2, max((win.Y-boxH)/4, 0)+boxH)
	_ = areaS(gtx, &np.box, box, pointer.Press, pointer.CursorDefault, s.dlgSem(s.tr.T("newproj_title")))
	fill(gtx, box, tok().Overlay)
	outline(gtx, box, tok().Border)

	x0 := box.Min.X + pad
	y := box.Min.Y + pad
	s.drawText(gtx, image.Pt(x0, y), s.tr.T("newproj_title"), titleSp, tok().Text, innerW)
	y += titleH + gap
	s.drawText(gtx, image.Pt(x0, y), s.tr.T("newproj_template"), bodySp, tok().TextSecondary, innerW)
	y += s.textH(gtx, bodySp) + gap/2

	for i, t := range np.list {
		r := image.Rect(box.Min.X+gtx.Dp(2), y, box.Max.X-gtx.Dp(2), y+rowH)
		for _, pe := range areaS(gtx, np.rows[i], r, pointer.Press, pointer.CursorPointer, sem{role: roleTab, label: s.templateTitle(t.ID), selected: i == np.sel}) {
			if pe.Kind == pointer.Press {
				np.sel = i
				gtx.Execute(op.InvalidateCmd{})
			}
		}
		if i == np.sel {
			fill(gtx, r, tok().Selection)
		}
		s.drawText(gtx, image.Pt(x0, y+s.vcenter(gtx, bodySp, rowH)), s.templateTitle(t.ID), bodySp, tok().Text, innerW)
		y += rowH
	}
	y += gap

	// What the chosen template is, and what it needs to build.
	if np.sel >= 0 && np.sel < len(np.list) {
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

	// The RAM expansion: a button that steps through them.
	if len(exps) > 0 {
		np.exp = min(max(np.exp, 0), len(exps)-1)
		s.drawText(gtx, image.Pt(x0, y+s.vcenter(gtx, bodySp, fieldH)), s.tr.T("newproj_expansion"), bodySp, tok().TextSecondary, labelW)
		label := s.expansionText(exps[np.exp])
		er := image.Rect(x0+labelW, y, x0+labelW+s.textW(gtx, label, bodySp)+2*gtx.Dp(14), y+fieldH)
		for _, pe := range area(gtx, &np.expBtn, er, pointer.Press, pointer.CursorPointer) {
			if pe.Kind == pointer.Press {
				np.exp = (np.exp + 1) % len(exps)
				gtx.Execute(op.InvalidateCmd{})
			}
		}
		fill(gtx, er, tok().Hover)
		s.drawText(gtx, image.Pt(er.Min.X+gtx.Dp(14), y+s.vcenter(gtx, bodySp, fieldH)), label, bodySp, tok().Text, 0)
		y += expH
	}

	// The name.
	s.drawText(gtx, image.Pt(x0, y+s.vcenter(gtx, bodySp, fieldH)), s.tr.T("newproj_name"), bodySp, tok().TextSecondary, labelW)
	in := image.Rect(x0+labelW, y, box.Max.X-pad, y+fieldH)
	fill(gtx, in, tok().Base)
	outline(gtx, in, tok().Focus)
	func() {
		defer op.Offset(in.Min.Add(image.Pt(gtx.Dp(6), gtx.Dp(3)))).Push(gtx.Ops).Pop()
		g := gtx
		g.Constraints = layout.Exact(in.Size().Sub(image.Pt(gtx.Dp(12), gtx.Dp(6))))
		np.ed.SemanticLabel = s.tr.T("newproj_name")
		m := material.Editor(s.th, &np.ed, "")
		m.TextSize, m.Color = bodySp, tok().Text
		m.Layout(g)
	}()
	y += fieldH + gap

	// The folder, and the button that picks it.
	s.drawText(gtx, image.Pt(x0, y+s.vcenter(gtx, bodySp, fieldH)), s.tr.T("newproj_folder"), bodySp, tok().TextSecondary, labelW)
	bl := s.tr.T("newproj_browse")
	bw := s.textW(gtx, bl, bodySp) + 2*gtx.Dp(14)
	br := image.Rect(box.Max.X-pad-bw, y, box.Max.X-pad, y+fieldH)
	for _, pe := range areaS(gtx, &np.browse, br, pointer.Press, pointer.CursorPointer, btnSem(bl)) {
		if pe.Kind == pointer.Press {
			s.browseNewProject()
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	fill(gtx, br, tok().Hover)
	s.drawText(gtx, image.Pt(br.Min.X+gtx.Dp(14), y+s.vcenter(gtx, bodySp, fieldH)), bl, bodySp, tok().Text, 0)
	pr := image.Rect(x0+labelW, y, br.Min.X-gap, y+fieldH)
	s.drawText(gtx, image.Pt(pr.Min.X, y+s.vcenter(gtx, bodySp, fieldH)), np.parent, bodySp, tok().Text, pr.Dx())
	y += fieldH + gap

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
	for _, pe := range areaS(gtx, &np.create, cr, pointer.Press, pointer.CursorPointer, btnSem(cl)) {
		if pe.Kind == pointer.Press {
			s.createProject()
			gtx.Execute(op.InvalidateCmd{})
			if !np.open {
				return
			}
		}
	}
	for _, pe := range areaS(gtx, &np.cancel, kr, pointer.Press, pointer.CursorPointer, btnSem(kl)) {
		if pe.Kind == pointer.Press {
			s.closeNewProject()
			gtx.Execute(op.InvalidateCmd{})
			return
		}
	}
	fill(gtx, cr, tok().AccentFill)
	outline(gtx, cr, tok().Focus)
	s.drawText(gtx, image.Pt(cr.Min.X+gtx.Dp(14), y+s.vcenter(gtx, bodySp, btnH)), cl, bodySp, tok().Text, 0)
	fill(gtx, kr, tok().Hover)
	s.drawText(gtx, image.Pt(kr.Min.X+gtx.Dp(14), y+s.vcenter(gtx, bodySp, btnH)), kl, bodySp, tok().Text, 0)
}
