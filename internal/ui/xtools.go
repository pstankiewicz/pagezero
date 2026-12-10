package ui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"pagezero/internal/extools"
	"pagezero/internal/settings"
)

// The Tools window (Tools > Tools and Emulators…): every external program
// and data file PageZero can use, with its state (found, version and path;
// missing; too old; not working) and what can be done about it: install it
// with a package manager or a checked download, locate it with a file
// dialog, open its homepage, check again. Nothing here uses the network
// except an install the user confirmed; the checks run the tools' version
// probes off the UI goroutine.

type xtBtn struct {
	label string
	act   func()
}

type xtUI struct {
	open    bool
	tools   []extools.Tool
	states  map[string]extools.State
	gen     int // the generation of the running checks; older answers are dropped
	pending int
	sel     int
	top     int
	focus   bool
	note    string

	tag, scrim, box, list hit
	btnHits               []*hit

	log    extools.Log
	busy   bool
	cancel context.CancelFunc
	ch     chan func()
	chOnce sync.Once

	// The outside world; tests replace these.
	check    func(context.Context, extools.Tool, extools.Env) extools.State
	runner   extools.Runner
	get      extools.Getter
	toolsDir func() (string, error)
	openURL  func(string) error
	goos     string

	// missing is the tool of the last "not found" message, for the status
	// bar's Install or Locate link ("" for none).
	missing  string
	missText string // the status message missing goes with
	missHit  hit
	missSeen uint64
}

const xtVisible = 12

func (s *state) xtInit() *xtUI {
	x := &s.xt
	x.chOnce.Do(func() {
		x.ch = make(chan func(), 16)
		if x.check == nil {
			x.check = extools.Check
		}
		if x.toolsDir == nil {
			x.toolsDir = extools.ToolsDir
		}
		if x.openURL == nil {
			x.openURL = extools.OpenURL
		}
		if x.get == nil {
			x.get = extools.Curl(nil)
		}
		if x.goos == "" {
			x.goos = runtime.GOOS
		}
		if x.runner.GOOS == "" {
			x.runner.GOOS = x.goos
		}
		wake := s.wake
		x.log.Notify = wake
	})
	return x
}

// post runs f on the UI goroutine at the next frame.
func (s *state) xtPost(f func()) {
	x := &s.xt
	x.ch <- f
	if s.wake != nil {
		s.wake()
	}
}

// pollXT runs what the background work handed back.
func (s *state) pollXT() {
	x := &s.xt
	if x.ch == nil {
		return
	}
	for {
		select {
		case f := <-x.ch:
			f()
		default:
			return
		}
	}
}

// openTools opens the window, on the tool id when it is not "".
func (s *state) openTools(id string) {
	x := s.xtInit()
	s.closeMenus()
	s.pal.open = false
	x.tools = extools.All()
	for len(x.btnHits) < 12 {
		x.btnHits = append(x.btnHits, new(hit))
	}
	x.open, x.focus, x.note = true, true, ""
	x.sel, x.top = 0, 0
	for i, t := range x.tools {
		if t.ID == id {
			x.sel = i
		}
	}
	x.scrollToSel()
	s.xtRecheck()
}

func (s *state) closeTools() {
	s.xt.open = false
	s.refocus()
}

func (x *xtUI) scrollToSel() {
	x.sel = min(max(x.sel, 0), max(len(x.tools)-1, 0))
	if x.sel < x.top {
		x.top = x.sel
	}
	if x.sel >= x.top+xtVisible {
		x.top = x.sel - xtVisible + 1
	}
	x.top = min(max(x.top, 0), max(len(x.tools)-xtVisible, 0))
}

func (x *xtUI) selected() (extools.Tool, bool) {
	if x.sel < 0 || x.sel >= len(x.tools) {
		return extools.Tool{}, false
	}
	return x.tools[x.sel], true
}

// xtRecheck checks every tool again in the background. The probes of
// different tools run one after the other on one goroutine, so at most one
// tool's program runs at a time.
func (s *state) xtRecheck() {
	x := s.xtInit()
	x.gen++
	gen := x.gen
	x.states = map[string]extools.State{}
	x.pending = len(x.tools)
	env := extools.Env{Settings: s.userSettings(), GOOS: x.goos}
	tools := append([]extools.Tool(nil), x.tools...)
	check := x.check
	go func() {
		defer func() { _ = recover() }()
		for _, t := range tools {
			st := check(context.Background(), t, env)
			s.xtPost(func() {
				if x.gen == gen {
					x.states[t.ID] = st
					x.pending--
				}
			})
		}
	}()
}

// xtStateText is the state column of a tool.
func (s *state) xtStateText(t extools.Tool) (string, bool) {
	st, ok := s.xt.states[t.ID]
	if !ok {
		return s.tr.T("xt_state_checking"), false
	}
	switch st.Status {
	case extools.Found:
		if st.Version != "" {
			return s.tr.TF("xt_state_found_version", map[string]any{"Version": st.Version}), true
		}
		return s.tr.T("xt_state_found"), true
	case extools.Old:
		return s.tr.TF("xt_state_old", map[string]any{"Version": st.Version, "Min": t.MinVersion}), false
	case extools.Broken:
		return s.tr.T("xt_state_broken"), false
	}
	return s.tr.T("xt_state_missing"), false
}

// xtDetails are the lines under the list for the selected tool.
func (s *state) xtDetails(t extools.Tool) []string {
	lines := []string{s.tr.T("xt_purpose_" + t.ID)}
	lines = append(lines, s.tr.TF("xt_licence", map[string]any{"Licence": t.Licence, "Key": string(t.Setting)}))
	st, ok := s.xt.states[t.ID]
	if ok && st.Path != "" {
		if st.Unsaved {
			lines = append(lines, s.tr.TF("xt_path_unsaved", map[string]any{"Path": st.Path}))
		} else {
			lines = append(lines, s.tr.TF("xt_path", map[string]any{"Path": st.Path}))
		}
	}
	if ok && st.Status == extools.Broken && st.Detail != "" {
		lines = append(lines, s.tr.TF("xt_problem", map[string]any{"Detail": st.Detail}))
	}
	if len(t.Needs) > 0 {
		var names []string
		for _, n := range t.Needs {
			if nt, ok := extools.ByID(n); ok {
				names = append(names, nt.Name)
			}
		}
		lines = append(lines, s.tr.TF("xt_needs", map[string]any{"Names": strings.Join(names, ", ")}))
	}
	switch {
	case t.Access == extools.LocateOnly:
		where := s.tr.T("xt_where_own_copy")
		if t.WhereKey != "" {
			where = s.tr.T(t.WhereKey)
		}
		lines = append(lines, s.tr.TF("xt_locate_only", map[string]any{"Where": where}))
	case t.WhereKey != "":
		lines = append(lines, s.tr.T(t.WhereKey))
	case len(t.RecipesFor(s.xt.goos)) == 0 && t.Homepage != "":
		lines = append(lines, s.tr.T("xt_no_recipe"))
	}
	return lines
}

// xtMethodLabel names an install button.
func (s *state) xtMethodLabel(r extools.Recipe) string {
	switch r.Method {
	case extools.Brew:
		return s.tr.T("xt_btn_brew")
	case extools.Winget:
		return s.tr.T("xt_btn_winget")
	case extools.Download:
		return s.tr.TF("xt_btn_download", map[string]any{"Version": r.Version})
	}
	return s.tr.TF("xt_btn_copy", map[string]any{"Method": string(r.Method)})
}

// xtButtons are the actions for the selected tool.
func (s *state) xtButtons() []xtBtn {
	x := &s.xt
	t, ok := x.selected()
	if !ok {
		return nil
	}
	var out []xtBtn
	if x.busy {
		return []xtBtn{{s.tr.T("xt_btn_cancel"), func() {
			if x.cancel != nil {
				x.cancel()
			}
		}}}
	}
	for _, r := range t.RecipesFor(x.goos) {
		out = append(out, xtBtn{s.xtMethodLabel(r), func() { s.xtAskInstall(t, r) }})
	}
	if st, ok := x.states[t.ID]; ok && st.Unsaved && st.Path != "" {
		p := st.Path
		out = append(out, xtBtn{s.tr.T("xt_btn_use"), func() { s.xtSetPath(t, p) }})
	}
	if t.Probe.Kind != extools.ProbeROM {
		out = append(out, xtBtn{s.tr.T("xt_btn_locate"), func() { s.xtLocate(t) }})
	}
	if t.Homepage != "" {
		out = append(out, xtBtn{s.tr.T("xt_btn_homepage"), func() {
			if err := x.openURL(t.Homepage); err != nil {
				x.note = s.tr.TF("xt_failed", map[string]any{"Err": err})
			}
		}})
	}
	out = append(out, xtBtn{s.tr.T("xt_btn_recheck"), s.xtRecheck})
	return out
}

// xtConfirmText says exactly what an install will do: the command, or the
// address, the checksum and the folder, and the licence.
func (s *state) xtConfirmText(t extools.Tool, r extools.Recipe) string {
	var b strings.Builder
	var cmds []string
	for _, c := range r.Commands() {
		cmds = append(cmds, extools.Display(c))
	}
	data := map[string]any{"Name": t.Name, "Licence": t.Licence, "Command": strings.Join(cmds, "\n"), "Key": string(t.Setting)}
	switch {
	case r.Method == extools.Download:
		dir, err := s.xt.toolsDir()
		if err != nil {
			dir = "?"
		}
		dest := filepath.Join(dir, r.Dir)
		data["URL"], data["Version"], data["SHA"], data["Dest"] = r.URL, r.Version, r.SHA256, dest
		data["Size"] = fmt.Sprintf("%.1f MB", float64(r.Size)/(1<<20))
		data["Binary"] = filepath.Join(dest, filepath.FromSlash(r.Binary))
		b.WriteString(s.tr.TF("xt_confirm_download", data))
		if extools.HasQuarantine {
			b.WriteString("\n\n" + s.tr.T("xt_confirm_quarantine"))
		}
	case r.Method.Runs():
		b.WriteString(s.tr.TF("xt_confirm_run", data))
	default:
		b.WriteString(s.tr.TF("xt_confirm_copy", data))
	}
	if r.NoteKey != "" {
		b.WriteString("\n\n" + s.tr.T(r.NoteKey))
	}
	return b.String()
}

// xtAskInstall shows what will happen and waits for the user.
func (s *state) xtAskInstall(t extools.Tool, r extools.Recipe) {
	title := s.tr.TF("xt_confirm_title", map[string]any{"Name": t.Name})
	msg := s.xtConfirmText(t, r)
	if !r.Method.Runs() {
		var cmds []string
		for _, c := range r.Commands() {
			cmds = append(cmds, extools.Display(c))
		}
		text := strings.Join(cmds, "\n")
		s.showModal(title, msg,
			modalBtn{label: s.tr.T("xt_btn_copy_command"), act: func() { s.xtCopy(text) }, def: true},
			modalBtn{label: s.tr.T("btn_close"), cancel: true})
		return
	}
	s.showModal(title, msg,
		modalBtn{label: s.tr.T("xt_btn_install"), act: func() { s.xtInstall(t, r) }, def: true},
		modalBtn{label: s.tr.T("btn_cancel"), cancel: true})
}

func (s *state) xtCopy(text string) {
	s.xt.note = s.tr.T("xt_copied")
	if s.gtx.Ops == nil {
		return
	}
	s.gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(text))})
}

// xtInstall runs a confirmed recipe in the background, with its output in
// the log pane.
func (s *state) xtInstall(t extools.Tool, r extools.Recipe) {
	x := s.xtInit()
	if x.busy {
		return
	}
	x.busy, x.note = true, s.tr.TF("xt_installing", map[string]any{"Name": t.Name})
	x.log.Reset()
	ctx, cancel := context.WithCancel(context.Background())
	x.cancel = cancel
	runner, get, toolsDir := x.runner, x.get, x.toolsDir
	go func() {
		defer cancel()
		var bin, dest string
		var err error
		func() {
			defer func() {
				if p := recover(); p != nil {
					err = fmt.Errorf("install failed: %v", p)
				}
			}()
			if r.Method == extools.Download {
				var dir string
				if dir, err = toolsDir(); err != nil {
					return
				}
				dest = filepath.Join(dir, r.Dir)
				bin, err = extools.Install(ctx, get, r, dir, &x.log)
				if err == nil {
					err = extools.MarkQuarantine(dest)
				}
				return
			}
			err = runner.Run(ctx, r, &x.log)
		}()
		s.xtPost(func() { s.xtInstalled(t, r, bin, dest, err) })
	}()
}

// xtInstalled runs on the UI goroutine after an install.
func (s *state) xtInstalled(t extools.Tool, r extools.Recipe, bin, dest string, err error) {
	x := &s.xt
	x.busy, x.cancel = false, nil
	if err != nil {
		x.log.Printf("%v", err)
		x.note = s.tr.TF("xt_install_failed", map[string]any{"Err": firstLine(err)})
		if errors.Is(err, context.Canceled) {
			x.note = s.tr.T("xt_install_cancelled")
		}
		return
	}
	x.note = s.tr.TF("xt_installed", map[string]any{"Name": t.Name})
	if bin != "" {
		if t.ID == "mega65_rom" && s.xtHasPath(t) {
			// The free Open-ROMs never replace a ROM the user set.
			x.note = s.tr.TF("xt_installed_kept", map[string]any{"Name": t.Name, "Key": string(t.Setting)})
			s.xtRecheck()
			return
		}
		s.xtSetPath(t, bin)
		if extools.HasQuarantine && dest != "" && t.Kind == extools.KindProgram {
			s.xtAskQuarantine(dest)
		}
		return
	}
	// A package manager: look again; a tool outside PATH (a keg-only
	// formula, a winget portable package) is saved when found.
	env := extools.Env{Settings: s.userSettings(), GOOS: x.goos}
	check := x.check
	go func() {
		st := check(context.Background(), t, env)
		s.xtPost(func() {
			if st.Unsaved && st.Path != "" {
				s.xtSetPath(t, st.Path)
				return
			}
			s.xtRecheck()
		})
	}()
}

// xtAskQuarantine asks before removing macOS's downloaded-file mark from a
// tool PageZero installed itself. It is never removed without asking.
func (s *state) xtAskQuarantine(dest string) {
	s.showModal(s.tr.T("xt_quarantine_title"), s.tr.TF("xt_quarantine_message", map[string]any{"Dir": dest}),
		modalBtn{label: s.tr.T("xt_quarantine_remove"), act: func() {
			if err := extools.ClearQuarantine(dest); err != nil {
				s.xt.note = s.tr.TF("xt_failed", map[string]any{"Err": err})
			}
			s.xtRecheck()
		}},
		modalBtn{label: s.tr.T("xt_quarantine_keep"), cancel: true, def: true})
}

// xtHasPath reports whether the user's settings already name a file for t.
func (s *state) xtHasPath(t extools.Tool) bool {
	if s.cfg == nil {
		return false
	}
	_, key, ok := strings.Cut(string(t.Setting), ".")
	return ok && key != "" && s.userSettings().Images[key] != ""
}

// xtSetPath writes the tool's settings key and checks again.
func (s *state) xtSetPath(t extools.Tool, p string) {
	x := &s.xt
	if s.cfg == nil {
		x.note = s.tr.T("xt_no_settings")
		return
	}
	if err := settings.SetPath(s.cfg.SettingsPath(), string(t.Setting), p); err != nil {
		x.note = s.tr.TF("xt_failed", map[string]any{"Err": err})
		return
	}
	x.note = s.tr.TF("xt_saved", map[string]any{"Key": string(t.Setting), "Path": p})
	s.reloadTrust()
	s.xtRecheck()
}

// xtLocate lets the user pick the file or folder and saves it.
func (s *state) xtLocate(t extools.Tool) {
	run := s.dlg.chooseFile
	if t.Kind == extools.KindFolder {
		run = s.dlg.chooseFolder
	}
	s.ask1(run, func(p string) { s.xtSetPath(t, p) })
}

// layoutTools draws the window over everything.
func (s *state) layoutTools(gtx layout.Context) {
	x := &s.xt
	if !x.open {
		return
	}
	win := gtx.Constraints.Max
	fill(gtx, image.Rectangle{Max: win}, colScrim)
	_ = area(gtx, &x.scrim, image.Rectangle{Max: win}, pointer.Press, pointer.CursorDefault)
	if x.focus {
		x.focus = false
		gtx.Execute(key.FocusCmd{Tag: &x.tag})
	}
	var fs []event.Filter
	for _, n := range []key.Name{key.NameEscape, key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown} {
		fs = append(fs, key.Filter{Focus: &x.tag, Name: n})
	}
	fs = append(fs, key.FocusFilter{Target: &x.tag})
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
			s.closeTools()
			return
		case key.NameUpArrow:
			x.sel--
		case key.NameDownArrow:
			x.sel++
		case key.NamePageUp:
			x.sel -= xtVisible
		case key.NamePageDown:
			x.sel += xtVisible
		}
		x.scrollToSel()
	}

	titleSp, bodySp := unit.Sp(14), unit.Sp(13)
	pad, gap := gtx.Dp(16), gtx.Dp(8)
	rowH, btnH, lineH := gtx.Dp(22), gtx.Dp(26), s.textH(gtx, bodySp)+gtx.Dp(2)
	boxW := min(gtx.Dp(760), win.X-2*gtx.Dp(20))
	innerW := boxW - 2*pad
	t, _ := x.selected()
	details := s.xtDetails(t)
	btns := s.xtButtons()

	// The buttons, wrapped into rows.
	type placed struct {
		r image.Rectangle
		b xtBtn
	}
	var bp []placed
	bx, brow := 0, 0
	for _, b := range btns {
		w := s.textW(gtx, b.label, bodySp) + 2*gtx.Dp(12)
		if bx > 0 && bx+w > innerW {
			bx, brow = 0, brow+1
		}
		bp = append(bp, placed{image.Rect(bx, brow*(btnH+gap), bx+w, brow*(btnH+gap)+btnH), b})
		bx += w + gap
	}
	logLines, _ := x.log.Lines()
	const logShown = 8
	logH := 0
	if len(logLines) > 0 {
		logH = logShown*lineH + gap
	}
	rows := min(len(x.tools), xtVisible)
	boxH := pad + s.textH(gtx, titleSp) + gap + rows*rowH + gap + len(details)*lineH + gap + (brow+1)*(btnH+gap) + lineH + gap + logH + pad
	top := max((win.Y-boxH)/6, 0)
	box := image.Rect((win.X-boxW)/2, top, (win.X+boxW)/2, top+boxH)
	_ = areaS(gtx, &x.tag, box, pointer.Press, pointer.CursorDefault, s.dlgSem(s.tr.T("xt_title")))
	fill(gtx, box, colPopup)
	outline(gtx, box, colBorder)
	x0, y := box.Min.X+pad, box.Min.Y+pad
	title := s.tr.T("xt_title")
	if x.pending > 0 {
		title += "  " + s.tr.T("xt_checking")
	}
	s.drawText(gtx, image.Pt(x0, y), title, titleSp, colText, innerW)
	y += s.textH(gtx, titleSp) + gap

	// The list.
	listR := image.Rect(box.Min.X+gtx.Dp(2), y, box.Max.X-gtx.Dp(2), y+rows*rowH)
	for _, pe := range areaS(gtx, &x.list, listR, pointer.Press|pointer.Scroll, pointer.CursorPointer, sem{label: s.tr.T("xt_title")}) {
		switch pe.Kind {
		case pointer.Scroll:
			step := int(pe.Scroll.Y) / max(rowH, 1)
			if step == 0 && pe.Scroll.Y != 0 {
				step = int(sign(pe.Scroll.Y))
			}
			x.top = min(max(x.top+step, 0), max(len(x.tools)-xtVisible, 0))
		case pointer.Press:
			if i := x.top + int(pe.Position.Y)/rowH; i >= 0 && i < len(x.tools) {
				x.sel = i
				x.note = ""
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}
	nameW := innerW * 45 / 100
	for n := 0; n < rows; n++ {
		i := x.top + n
		if i >= len(x.tools) {
			break
		}
		tl := x.tools[i]
		rr := image.Rect(listR.Min.X, y, listR.Max.X, y+rowH)
		if i == x.sel {
			fill(gtx, rr, colSel)
		}
		ty := y + s.vcenter(gtx, bodySp, rowH)
		s.drawText(gtx, image.Pt(x0, ty), tl.Name, bodySp, colText, nameW)
		txt, good := s.xtStateText(tl)
		col := colDim
		if good {
			col = colAccent
		} else if st, ok := x.states[tl.ID]; ok && (st.Status == extools.Broken || st.Status == extools.Old) {
			col = colError
		}
		s.drawText(gtx, image.Pt(x0+nameW+gap, ty), txt, bodySp, col, innerW-nameW-gap)
		y += rowH
	}
	y += gap
	for _, l := range details {
		s.drawText(gtx, image.Pt(x0, y), l, bodySp, colText, innerW)
		y += lineH
	}
	y += gap
	for i, p := range bp {
		if i >= len(x.btnHits) {
			x.btnHits = append(x.btnHits, new(hit))
		}
		r := p.r.Add(image.Pt(x0, y))
		for _, pe := range areaS(gtx, x.btnHits[i], r, pointer.Press, pointer.CursorPointer, btnSem(p.b.label)) {
			if pe.Kind == pointer.Press {
				p.b.act()
				gtx.Execute(op.InvalidateCmd{})
			}
		}
		fill(gtx, r, colHover)
		s.drawText(gtx, image.Pt(r.Min.X+gtx.Dp(12), r.Min.Y+s.vcenter(gtx, bodySp, btnH)), p.b.label, bodySp, colText, 0)
	}
	y += (brow + 1) * (btnH + gap)
	if x.note != "" {
		s.drawText(gtx, image.Pt(x0, y), x.note, bodySp, colDim, innerW)
	}
	y += lineH + gap
	if len(logLines) > 0 {
		lr := image.Rect(x0, y, box.Max.X-pad, y+logShown*lineH)
		fill(gtx, lr, colBg)
		semOnly(gtx, lr, sem{label: s.tr.T("xt_log"), desc: strings.Join(logLines[max(len(logLines)-logShown, 0):], "\n")})
		ly := y
		for _, l := range logLines[max(len(logLines)-logShown, 0):] {
			s.drawText(gtx, image.Pt(lr.Min.X+gtx.Dp(4), ly), l, bodySp, colDim, lr.Dx()-gtx.Dp(8))
			ly += lineH
		}
	}
}

// ---- the "not found" link of the status bar ----

// xtMissingLink draws "Install or locate…" at the right end of the status
// message when the last message said a tool is missing. It returns the width
// it took.
func (s *state) xtMissingLink(gtx layout.Context, size image.Point) int {
	x := &s.xt
	if x.missing == "" || s.status == "" || s.status != x.missText {
		return 0
	}
	label := s.tr.T("xt_missing_link")
	w := s.textW(gtx, label, shellTextSp) + gtx.Dp(16)
	r := image.Rect(size.X-w, 0, size.X, size.Y)
	id := x.missing
	for _, pe := range areaS(gtx, &x.missHit, r, pointer.Press, pointer.CursorPointer, btnSem(label)) {
		if pe.Kind == pointer.Press {
			s.openTools(id)
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	fill(gtx, r, colAccentB)
	s.drawText(gtx, image.Pt(r.Min.X+gtx.Dp(8), s.vcenter(gtx, shellTextSp, size.Y)), label, shellTextSp, colText, 0)
	return w
}
