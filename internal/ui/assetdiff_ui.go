package ui

import (
	"context"
	"errors"
	"image"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"pagezero/internal/assetdiff"
	"pagezero/internal/fsutil"
	"pagezero/internal/gitrepo"
	"pagezero/internal/ide"
	"pagezero/internal/ui/kit"
)

// The visual diff of graphics and music files in the Git panel's diffs
// (Changes, History and Compare with HEAD). A diff tab of such a file keeps
// an assetView next to its text. The two versions are read from git (or the
// work tree), decoded and compared in the git worker; the frame only draws
// the result: both pictures side by side and a third one with the changes
// marked. The text diff stays the fallback and is one command away.

// assetRef names one version of a file.
type assetRef struct {
	rev  string // a revision for gitrepo.Blob, when disk is false
	disk bool   // the file in the work tree
	none bool   // there is no such version (a new file)
}

// assetSrc is what to compare.
type assetSrc struct {
	oldPath, path string // oldPath is the name of the old version (a rename)
	// how names the pair for the header: head, index, staged, commit, new.
	how, hash string
	old, cur  assetRef
}

// assetView is the visual diff kept by a diff tab.
type assetView struct {
	src     assetSrc
	name    string
	loading bool
	res     *assetdiff.Result
	// visual: the visual diff is shown instead of the text.
	visual bool
	// why is the note of a file that cannot be shown visually.
	why string

	pane     int // the pane of a narrow layout: 0 old, 1 new, 2 changes
	sel      int // the item selected, -1 for none
	tag      hit
	focusReq bool
	seg      segState
	bToggle  btnState
	bPrev    btnState
	bNext    btnState

	// The pictures made for the frame, valid for this result.
	ops    [2]paint.ImageOp
	opsOK  bool
	mask   paint.ImageOp
	maskOK bool
	maskC  color.NRGBA
}

// assetLoaded is what the job brings.
type assetLoaded struct {
	res *assetdiff.Result
	err error
}

// attachAssetDiff makes the diff tab od a visual diff when the file is an
// asset PageZero reads. The versions are read in the background; until they
// are here, and when they cannot be read, the text diff shows.
func (s *state) attachAssetDiff(od *openDoc, src assetSrc) {
	c := s.gp.client
	if od == nil || c == nil || !assetdiff.IsAssetPath(src.path) {
		return
	}
	av := &assetView{src: src, name: filepath.Base(src.path), loading: true, sel: -1}
	od.avd = av
	gen := s.gp.gen
	s.gitWorker().Submit(&gitrepo.Job{Name: "assetdiff", Run: func(ctx context.Context) (any, error) {
		res, err := loadAssetDiff(ctx, c, src)
		return &assetLoaded{res: res, err: err}, nil
	}, Done: func(v any, _ error) {
		if gen != s.gp.gen || od.avd != av || !s.hasDocument(od) {
			return
		}
		av.loading = false
		l, _ := v.(*assetLoaded)
		if l == nil || l.err != nil {
			av.why = s.assetWhy(av, l)
			s.status = av.why
			return
		}
		av.res, av.visual, av.focusReq = l.res, true, true
		if len(l.res.Items) > 0 {
			av.sel = 0
		}
	}})
}

// loadAssetDiff reads, decodes and compares the two versions. It runs in the
// worker; nothing here is called on the UI goroutine.
func loadAssetDiff(ctx context.Context, c *gitrepo.Client, src assetSrc) (*assetdiff.Result, error) {
	read := func(ref assetRef, path string) ([]byte, bool, error) {
		switch {
		case ref.none:
			return nil, false, nil
		case ref.disk:
			return readAssetDisk(c, path)
		}
		return c.Blob(ctx, ref.rev, path, 0)
	}
	oldPath := src.oldPath
	if oldPath == "" {
		oldPath = src.path
	}
	ob, oOK, err := read(src.old, oldPath)
	if err != nil {
		return nil, &assetErr{side: "old", err: err}
	}
	nb, nOK, err := read(src.cur, src.path)
	if err != nil {
		return nil, &assetErr{side: "new", err: err}
	}
	var oa, na *assetdiff.Asset
	if oOK {
		if oa, err = assetdiff.Decode(oldPath, ob); err != nil {
			return nil, sideErr(err, "old")
		}
	}
	if nOK {
		if na, err = assetdiff.Decode(src.path, nb); err != nil {
			return nil, sideErr(err, "new")
		}
	}
	if oa == nil && na == nil {
		return nil, &assetErr{side: "new", err: os.ErrNotExist}
	}
	res, err := assetdiff.Compare(oa, na)
	if err != nil {
		return nil, sideErr(err, "new")
	}
	return res, nil
}

// assetErr is a version that could not be read from git or the disk.
type assetErr struct {
	side string
	err  error
}

func (e *assetErr) Error() string { return "assetdiff: cannot read the " + e.side + " version" }

func (e *assetErr) Unwrap() error { return e.err }

func sideErr(err error, side string) error {
	var e *assetdiff.Error
	if errors.As(err, &e) && e.Side == "" {
		c := *e
		c.Side = side
		return &c
	}
	return err
}

// readAssetDisk reads a file of the work tree, never following a link out
// of it.
func readAssetDisk(c *gitrepo.Client, path string) ([]byte, bool, error) {
	if err := gitrepo.ValidPath(path); err != nil {
		return nil, false, err
	}
	abs := filepath.Join(c.Root, filepath.FromSlash(path))
	st, err := os.Lstat(abs)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !st.Mode().IsRegular() {
		return nil, false, errors.New("not a regular file")
	}
	if st.Size() > gitrepo.MaxBlobBytes {
		return nil, true, gitrepo.ErrBlobTooBig
	}
	f, err := fsutil.OpenRegular(abs)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, gitrepo.MaxBlobBytes+1))
	return b, true, err
}

// assetWhy is the note that says why a file shows as text.
func (s *state) assetWhy(av *assetView, l *assetLoaded) string {
	data := map[string]any{"Name": av.name, "Side": s.tr.T("av_side_new"), "Detail": ""}
	if l == nil {
		return s.tr.TF("av_why_git", map[string]any{"Name": av.name, "Err": "?"})
	}
	var ae *assetErr
	if errors.As(l.err, &ae) {
		if ae.side == "old" {
			data["Side"] = s.tr.T("av_side_old")
		}
		if errors.Is(ae.err, gitrepo.ErrBlobTooBig) {
			return s.tr.TF("av_why_too_big", data)
		}
		data["Err"] = s.gitErrText(ae.err)
		return s.tr.TF("av_why_git", data)
	}
	var e *assetdiff.Error
	if !errors.As(l.err, &e) {
		data["Err"] = "?"
		return s.tr.TF("av_why_git", data)
	}
	if e.Side == "old" {
		data["Side"] = s.tr.T("av_side_old")
	}
	data["Detail"] = e.Detail
	switch e.Reason {
	case assetdiff.ReasonUnsupported:
		return s.tr.TF("av_why_unsupported", data)
	case assetdiff.ReasonAmbiguous:
		return s.tr.TF("av_why_ambiguous", data)
	case assetdiff.ReasonTooBig:
		return s.tr.TF("av_why_too_big", data)
	case assetdiff.ReasonMixed:
		return s.tr.TF("av_why_mixed", data)
	}
	return s.tr.TF("av_why_unreadable", data)
}

// ---- commands ----

// curAssetView is the visual diff of the shown tab, or nil.
func (s *state) curAssetView() *assetView {
	t := s.fgroup().cur()
	if t == nil || t.od == nil || t.od.avd == nil {
		return nil
	}
	return t.od.avd
}

// assetToggle switches the shown tab between the visual and the text diff.
func (s *state) assetToggle() {
	av := s.curAssetView()
	switch {
	case av == nil:
		s.status = s.tr.T("why_git_no_asset_diff")
	case av.loading:
		s.status = s.tr.T("av_loading")
	case av.res == nil:
		s.status = av.why
	default:
		av.visual = !av.visual
		av.focusReq = av.visual
		if av.visual {
			s.status = s.tr.T("av_status_visual")
		} else {
			s.status = s.tr.T("av_status_text")
		}
	}
}

func (s *state) assetCanStep() bool {
	av := s.curAssetView()
	return av != nil && av.visual && av.res != nil && len(av.res.Items) > 0
}

// assetStep selects the next (d = 1) or the previous (d = -1) change; it
// wraps round, and the status line says which one it is.
func (s *state) assetStep(d int) {
	if !s.assetCanStep() {
		s.status = s.tr.T("why_git_no_asset_diff")
		return
	}
	av := s.curAssetView()
	n := len(av.res.Items)
	switch {
	case av.sel < 0:
		av.sel = 0
		if d < 0 {
			av.sel = n - 1
		}
	default:
		av.sel = (av.sel + d + n) % n
	}
	if !av.res.Items[av.sel].R.Empty() {
		av.pane = 2 // a narrow layout shows the changes
	}
	s.status = s.assetItemText(av)
}

// ---- texts ----

// assetCount says "N things changed" for a kind of thing in the right plural
// form (the keys are literals, so the translation checks see them used).
func (s *state) assetCount(kind string, n int) string {
	d := map[string]any{"N": n}
	f := plCount(n) // 0 one, 1 few, 2 many
	switch kind {
	case "chars":
		switch f {
		case 0:
			return s.tr.TF("av_sum_chars_one", d)
		case 1:
			return s.tr.TF("av_sum_chars_few", d)
		}
		return s.tr.TF("av_sum_chars_many", d)
	case "sprites":
		switch f {
		case 0:
			return s.tr.TF("av_sum_sprites_one", d)
		case 1:
			return s.tr.TF("av_sum_sprites_few", d)
		}
		return s.tr.TF("av_sum_sprites_many", d)
	case "tiles":
		switch f {
		case 0:
			return s.tr.TF("av_sum_tiles_one", d)
		case 1:
			return s.tr.TF("av_sum_tiles_few", d)
		}
		return s.tr.TF("av_sum_tiles_many", d)
	case "map":
		switch f {
		case 0:
			return s.tr.TF("av_sum_map_one", d)
		case 1:
			return s.tr.TF("av_sum_map_few", d)
		}
		return s.tr.TF("av_sum_map_many", d)
	case "cells":
		switch f {
		case 0:
			return s.tr.TF("av_sum_cells_one", d)
		case 1:
			return s.tr.TF("av_sum_cells_few", d)
		}
		return s.tr.TF("av_sum_cells_many", d)
	case "colour_cells":
		switch f {
		case 0:
			return s.tr.TF("av_sum_colour_cells_one", d)
		case 1:
			return s.tr.TF("av_sum_colour_cells_few", d)
		}
		return s.tr.TF("av_sum_colour_cells_many", d)
	case "screen":
		switch f {
		case 0:
			return s.tr.TF("av_sum_screen_one", d)
		case 1:
			return s.tr.TF("av_sum_screen_few", d)
		}
		return s.tr.TF("av_sum_screen_many", d)
	case "bytes":
		switch f {
		case 0:
			return s.tr.TF("av_sum_bytes_one", d)
		case 1:
			return s.tr.TF("av_sum_bytes_few", d)
		}
		return s.tr.TF("av_sum_bytes_many", d)
	}
	return ""
}

// assetDiffer says "N bytes differ".
func (s *state) assetDiffer(n int) string {
	d := map[string]any{"N": n}
	switch plCount(n) {
	case 0:
		return s.tr.TF("av_sid_differ_one", d)
	case 1:
		return s.tr.TF("av_sid_differ_few", d)
	}
	return s.tr.TF("av_sid_differ_many", d)
}

// assetFieldName is the label of a SID header field.
func (s *state) assetFieldName(name string) string {
	switch name {
	case assetdiff.FieldTitle:
		return s.tr.T("av_f_title")
	case assetdiff.FieldAuthor:
		return s.tr.T("av_f_author")
	case assetdiff.FieldReleased:
		return s.tr.T("av_f_released")
	case assetdiff.FieldFormat:
		return s.tr.T("av_f_format")
	case assetdiff.FieldLoad:
		return s.tr.T("av_f_load")
	case assetdiff.FieldInit:
		return s.tr.T("av_f_init")
	case assetdiff.FieldPlay:
		return s.tr.T("av_f_play")
	case assetdiff.FieldSongs:
		return s.tr.T("av_f_songs")
	case assetdiff.FieldSpeed:
		return s.tr.T("av_f_speed")
	}
	return s.tr.T("av_f_model")
}

// assetSummary is the line over the pictures: "12 characters changed, 3
// sprites changed, map: 41 cells".
func (s *state) assetSummary(r *assetdiff.Result) string {
	switch {
	case r.Added:
		return s.tr.T("av_added")
	case r.Removed:
		return s.tr.T("av_removed")
	case r.Same:
		return s.tr.T("av_same")
	}
	c := r.Counts
	var parts []string
	for _, k := range []struct {
		n    int
		kind string
	}{
		{c.Chars, "chars"},
		{c.Sprites, "sprites"},
		{c.Tiles, "tiles"},
		{c.MapCells, "map"},
		{c.Cells, "cells"},
		{c.ColourCells, "colour_cells"},
		{c.ScreenCells, "screen"},
		{c.Bytes, "bytes"},
	} {
		if k.n > 0 {
			parts = append(parts, s.assetCount(k.kind, k.n))
		}
	}
	if c.Colours {
		parts = append(parts, s.tr.T("av_sum_colours"))
	}
	if r.SID != nil && r.SID.OldData != r.SID.NewData {
		parts = append(parts, s.tr.T("av_sum_size"))
	}
	if r.SID != nil {
		for _, f := range r.SID.Fields {
			if f.Changed {
				parts = append(parts, s.tr.T("av_sum_header"))
				break
			}
		}
	}
	if len(parts) == 0 {
		return s.tr.T("av_same")
	}
	return strings.Join(parts, ", ")
}

// assetHow says which two versions the pictures compare.
func (s *state) assetHow(src assetSrc) string {
	switch src.how {
	case "head":
		return s.tr.T("av_cmp_head")
	case "index":
		return s.tr.T("av_cmp_index")
	case "staged":
		return s.tr.T("av_cmp_staged")
	case "new":
		return s.tr.T("av_cmp_new")
	case "commit":
		return s.tr.TF("av_cmp_commit", map[string]any{"Hash": src.hash})
	}
	return ""
}

// assetItemText names the selected change for the status line.
func (s *state) assetItemText(av *assetView) string {
	if av.res == nil || av.sel < 0 || av.sel >= len(av.res.Items) {
		return s.tr.T("av_no_items")
	}
	it := av.res.Items[av.sel]
	data := map[string]any{"N": it.A, "X": it.A, "Y": it.B, "Code": strings.ToUpper(strconv.FormatInt(int64(it.A), 16))}
	var name string
	switch it.Kind {
	case assetdiff.ItemChar:
		name = s.tr.TF("av_item_char", data)
	case assetdiff.ItemSprite:
		name = s.tr.TF("av_item_sprite", data)
	case assetdiff.ItemCell:
		name = s.tr.TF("av_item_cell", data)
		if it.Colour {
			name = s.tr.TF("av_item_cell_colour", data)
		}
	case assetdiff.ItemTile:
		name = s.tr.TF("av_item_tile", data)
	case assetdiff.ItemMapCell:
		name = s.tr.TF("av_item_map", data)
	case assetdiff.ItemScreen:
		name = s.tr.TF("av_item_screen", data)
	default:
		name = s.tr.T("av_item_colours")
	}
	return s.tr.TF("av_item_pos", map[string]any{"Item": name, "I": av.sel + 1, "N": len(av.res.Items)})
}

func (s *state) assetNote(r *assetdiff.Result) string {
	switch r.Note {
	case assetdiff.NoteScreens:
		var l []string
		for _, i := range r.ChangedScreens {
			l = append(l, strconv.Itoa(i+1))
		}
		return s.tr.TF("av_note_screens", map[string]any{"List": strings.Join(l, ", "), "Shown": r.Shown + 1})
	case assetdiff.NoteCropped:
		return s.tr.T("av_note_cropped")
	}
	return ""
}

// ---- drawing ----

const assetWideDp = 560

// layoutAssetDiff draws the visual diff of a tab.
func (s *state) layoutAssetDiff(gtx layout.Context, od *openDoc, focused bool) layout.Dimensions {
	av := od.avd
	size := gtx.Constraints.Max
	fill(gtx, image.Rectangle{Max: size}, tok().Base)
	r := av.res
	if r == nil {
		return layout.Dimensions{Size: size}
	}
	if focused && av.focusReq {
		if gtx.Focused(&av.tag) {
			av.focusReq = false
		} else {
			gtx.Execute(key.FocusCmd{Tag: &av.tag})
		}
	}
	if focused {
		s.assetKeys(gtx, av)
	}
	area := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	event.Op(gtx.Ops, &av.tag)
	area.Pop()

	pad := gtx.Dp(8)
	sp := shellTextSp
	lineH := s.textH(gtx, sp)
	y := pad
	w := size.X - 2*pad

	// Buttons, wrapping when the width is short.
	btns := []struct {
		st *btnState
		b  btnSpec
		do func()
	}{
		{&av.bToggle, btnSpec{label: s.tr.T("av_btn_text"), size: kit.Small, cmd: ide.CmdGitToggleVisualDiff}, s.assetToggle},
		{&av.bPrev, btnSpec{label: s.tr.T("av_btn_prev"), size: kit.Small, cmd: ide.CmdGitPrevAssetChange, off: len(r.Items) == 0}, func() { s.assetStep(-1) }},
		{&av.bNext, btnSpec{label: s.tr.T("av_btn_next"), size: kit.Small, cmd: ide.CmdGitNextAssetChange, off: len(r.Items) == 0}, func() { s.assetStep(1) }},
	}
	x, rowH := pad, 0
	for _, b := range btns {
		bw, bh := s.btnW(gtx, b.b), btnH(gtx, b.b)
		if x+bw > size.X-pad && x > pad {
			x, y = pad, y+rowH+gtx.Dp(4)
		}
		rowH = bh
		if s.btn(gtx, b.st, image.Rect(x, y, x+bw, y+bh), b.b) {
			b.do()
		}
		x += bw + gtx.Dp(6)
	}
	y += rowH + gtx.Dp(6)

	// The summary, the selected change and the note, wrapped by width.
	text := func(t string, c color.NRGBA) {
		for _, l := range s.wrapW(gtx, t, sp, w, 3) {
			s.drawText(gtx, image.Pt(pad, y), l, sp, c, w)
			y += lineH
		}
	}
	if h := s.assetHow(av.src); h != "" {
		text(h, tok().TextSecondary)
	}
	text(s.assetSummary(r), tok().Text)
	if len(r.Items) > 0 && av.sel >= 0 {
		text(s.assetItemText(av), tok().TextSecondary)
	}
	if n := s.assetNote(r); n != "" {
		text(n, tok().TextSecondary)
	}
	y += gtx.Dp(4)
	body := image.Rect(pad, y, size.X-pad, size.Y-pad)
	if body.Dy() < gtx.Dp(40) {
		return layout.Dimensions{Size: size}
	}
	if r.SID != nil {
		s.drawSIDDiff(gtx, r.SID, body)
		return layout.Dimensions{Size: size}
	}
	s.assetPictures(gtx, av, body)
	return layout.Dimensions{Size: size}
}

// assetKeys handles the arrows: they step between the changes.
func (s *state) assetKeys(gtx layout.Context, av *assetView) {
	var fs []event.Filter
	names := []key.Name{key.NameLeftArrow, key.NameUpArrow, key.NameRightArrow, key.NameDownArrow, key.NameHome, key.NameEnd}
	for _, n := range names {
		fs = append(fs, key.Filter{Focus: &av.tag, Name: n})
	}
	fs = append(fs, key.FocusFilter{Target: &av.tag})
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			return
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press || av.res == nil || len(av.res.Items) == 0 {
			continue
		}
		switch ke.Name {
		case key.NameLeftArrow, key.NameUpArrow:
			s.assetStep(-1)
		case key.NameRightArrow, key.NameDownArrow:
			s.assetStep(1)
		case key.NameHome:
			av.sel = len(av.res.Items) - 1
			s.assetStep(1)
		case key.NameEnd:
			av.sel = 0
			s.assetStep(-1)
		}
	}
}

// assetImages makes the picture ops of the result once.
func (av *assetView) assetImages() {
	if av.opsOK || av.res == nil {
		return
	}
	for i, im := range []*image.NRGBA{av.res.Old, av.res.New} {
		if im != nil {
			av.ops[i] = paint.NewImageOp(im)
			av.ops[i].Filter = paint.FilterNearest
		}
	}
	av.opsOK = true
}

// assetMask makes the picture of the changed pixels in the colour of the
// theme's "changed" marks.
func (av *assetView) assetMask(c color.NRGBA) {
	m := av.res.Mask
	if m == nil {
		return
	}
	if av.maskOK && av.maskC == c {
		return
	}
	img := image.NewNRGBA(m.Rect)
	for i, a := range m.Pix {
		if a != 0 {
			img.Pix[4*i], img.Pix[4*i+1], img.Pix[4*i+2], img.Pix[4*i+3] = c.R, c.G, c.B, 200
		}
	}
	av.mask = paint.NewImageOp(img)
	av.mask.Filter = paint.FilterNearest
	av.maskOK, av.maskC = true, c
}

// fitRect is the largest centred rectangle of the picture's aspect inside r,
// at a whole scale when it is 1 or more.
func fitRect(r image.Rectangle, iw, ih int) (image.Rectangle, float32) {
	if iw <= 0 || ih <= 0 || r.Empty() {
		return image.Rectangle{}, 1
	}
	sc := min(float32(r.Dx())/float32(iw), float32(r.Dy())/float32(ih))
	if sc >= 1 {
		sc = float32(int(sc))
	}
	w, h := int(float32(iw)*sc), int(float32(ih)*sc)
	x, y := r.Min.X+(r.Dx()-w)/2, r.Min.Y+(r.Dy()-h)/2
	return image.Rect(x, y, x+w, y+h), sc
}

func paintOp(gtx layout.Context, im paint.ImageOp, dst image.Rectangle) {
	sz := im.Size()
	if sz.X == 0 || sz.Y == 0 || dst.Empty() {
		return
	}
	defer clip.Rect(dst).Push(gtx.Ops).Pop()
	sx, sy := float32(dst.Dx())/float32(sz.X), float32(dst.Dy())/float32(sz.Y)
	defer op.Affine(f32.AffineId().Scale(f32.Pt(0, 0), f32.Pt(sx, sy)).Offset(f32.Pt(float32(dst.Min.X), float32(dst.Min.Y)))).Push(gtx.Ops).Pop()
	im.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

// assetPictures draws old, new and changes: side by side when the width
// allows, else one at a time with a switch.
func (s *state) assetPictures(gtx layout.Context, av *assetView, body image.Rectangle) {
	av.assetImages()
	labels := []string{s.tr.T("av_pane_old"), s.tr.T("av_pane_new"), s.tr.T("av_pane_changes")}
	var panes [3]image.Rectangle
	labelH := s.textH(gtx, shellTextSp) + gtx.Dp(4)
	if body.Dx() >= gtx.Dp(assetWideDp) {
		gap := gtx.Dp(8)
		pw := (body.Dx() - 2*gap) / 3
		for i := range panes {
			x := body.Min.X + i*(pw+gap)
			panes[i] = image.Rect(x, body.Min.Y, x+pw, body.Max.Y)
		}
	} else {
		segH := btnH(gtx, btnSpec{size: kit.Small})
		if c := s.segmented(gtx, &av.seg, image.Rect(body.Min.X, body.Min.Y, body.Max.X, body.Min.Y+segH), labels, av.pane); c >= 0 {
			av.pane = c
		}
		panes[av.pane] = image.Rect(body.Min.X, body.Min.Y+segH+gtx.Dp(4), body.Max.X, body.Max.Y)
		labelH = 0
	}
	for i, p := range panes {
		if p.Empty() {
			continue
		}
		if labelH > 0 {
			s.drawText(gtx, p.Min, labels[i], shellTextSp, tok().TextSecondary, p.Dx())
		}
		area := image.Rect(p.Min.X, p.Min.Y+labelH, p.Max.X, p.Max.Y)
		fill(gtx, area, tok().Raised)
		semOnly(gtx, area, sem{role: roleGroup, label: s.tr.TF("av_pane_label", map[string]any{"Pane": labels[i], "Name": av.name}), desc: s.assetSummary(av.res)})
		s.assetPane(gtx, av, i, area)
	}
}

// assetPane draws one picture; pane 2 is the changes.
func (s *state) assetPane(gtx layout.Context, av *assetView, pane int, area image.Rectangle) {
	r := av.res
	src := pane
	if pane == 2 {
		src = 1
	}
	im := r.New
	if src == 0 {
		im = r.Old
	}
	if pane == 2 && im == nil {
		im, src = r.Old, 0
	}
	if im == nil {
		s.drawText(gtx, area.Min.Add(image.Pt(gtx.Dp(6), gtx.Dp(6))), s.tr.T("av_no_version"), shellTextSp, tok().TextDisabled, area.Dx())
		return
	}
	dst, sc := fitRect(area, max(r.Size.X, im.Rect.Dx()), max(r.Size.Y, im.Rect.Dy()))
	idst := image.Rect(dst.Min.X, dst.Min.Y, dst.Min.X+int(float32(im.Rect.Dx())*sc), dst.Min.Y+int(float32(im.Rect.Dy())*sc))
	paintOp(gtx, av.ops[src], idst)
	if pane != 2 {
		return
	}
	if r.Mask != nil && !r.Added && !r.Removed {
		av.assetMask(tok().Changed)
		paintOp(gtx, av.mask, idst)
	}
	at := func(it assetdiffRect) image.Rectangle {
		return image.Rect(dst.Min.X+int(float32(it.Min.X)*sc), dst.Min.Y+int(float32(it.Min.Y)*sc),
			dst.Min.X+int(float32(it.Max.X)*sc), dst.Min.Y+int(float32(it.Max.Y)*sc))
	}
	for i, it := range r.Items {
		if it.R.Empty() || i == av.sel {
			continue
		}
		c := tok().Changed
		if it.Colour {
			c = tok().Info
		}
		outline(gtx, at(it.R), c)
	}
	if av.sel >= 0 && av.sel < len(r.Items) && !r.Items[av.sel].R.Empty() {
		sr := at(r.Items[av.sel].R).Inset(-1)
		outline(gtx, sr, tok().Focus)
		outline(gtx, sr.Inset(1), tok().Focus)
	}
}

type assetdiffRect = image.Rectangle

// drawSIDDiff draws the header fields of the two versions side by side.
func (s *state) drawSIDDiff(gtx layout.Context, d *assetdiff.SIDDiff, body image.Rectangle) {
	sp := shellTextSp
	lh := s.textH(gtx, sp) + gtx.Dp(3)
	labW := min(gtx.Dp(110), body.Dx()/4)
	colW := (body.Dx() - labW) / 2
	y := body.Min.Y
	s.drawText(gtx, image.Pt(body.Min.X+labW, y), s.tr.T("av_pane_old"), sp, tok().TextSecondary, colW)
	s.drawText(gtx, image.Pt(body.Min.X+labW+colW, y), s.tr.T("av_pane_new"), sp, tok().TextSecondary, colW)
	y += lh
	row := func(label, o, n string, changed bool) {
		if y+lh > body.Max.Y {
			return
		}
		c, lc := tok().Text, tok().TextSecondary
		if changed {
			fill(gtx, image.Rect(body.Min.X, y, body.Max.X, y+lh), tok().Selection)
			c, lc = tok().OnSelection(tok().Changed), tok().OnSelection(lc)
		}
		s.drawText(gtx, image.Pt(body.Min.X, y), label, sp, lc, labW)
		s.drawText(gtx, image.Pt(body.Min.X+labW, y), o, sp, c, colW-gtx.Dp(6))
		s.drawText(gtx, image.Pt(body.Min.X+labW+colW, y), n, sp, c, colW-gtx.Dp(6))
		y += lh
	}
	for _, f := range d.Fields {
		row(s.assetFieldName(f.Name), f.Old, f.New, f.Changed)
	}
	size := func(n int) string {
		if n < 0 {
			return ""
		}
		return s.bytesText(n)
	}
	row(s.tr.T("av_f_size"), size(d.OldData), size(d.NewData), d.OldData != d.NewData || d.DataBytes > 0)
	if d.DataBytes > 0 {
		row(s.tr.T("av_f_data"), "", s.assetDiffer(d.DataBytes), true)
	}
}

// assetSrcOfEntry says what to compare for a file of the Changes list.
func assetSrcOfEntry(e gitrepo.Entry, grp gitGroup) (assetSrc, bool) {
	src := assetSrc{path: e.Path}
	switch grp {
	case ggStaged:
		src.old, src.cur, src.how = assetRef{rev: gitrepo.RevHEAD}, assetRef{rev: gitrepo.RevIndex}, "staged"
		if e.Orig != "" {
			src.oldPath = e.Orig
		}
		if e.Code == 'A' {
			src.old = assetRef{none: true}
		}
	case ggUnstaged:
		src.old, src.cur, src.how = assetRef{rev: gitrepo.RevIndex}, assetRef{disk: true}, "index"
	case ggUntracked:
		src.old, src.cur, src.how = assetRef{none: true}, assetRef{disk: true}, "new"
	default:
		return src, false
	}
	return src, assetdiff.IsAssetPath(e.Path)
}

// assetCompareHEAD is Compare with HEAD for an asset file: a diff tab of the
// file against its last commit, shown visually.
func (s *state) assetCompareHEAD(abs string) {
	c := s.gp.client
	if c == nil || s.gp.state != gpsOK {
		s.showGitTab(s.gp.tab)
		if c = s.gp.client; c == nil || s.gp.state != gpsOK {
			s.status = s.tr.T("git_not_ready")
			return
		}
	}
	rel, err := filepath.Rel(c.Root, abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		s.status = s.tr.T("status_git_not_repo")
		return
	}
	rel = filepath.ToSlash(rel)
	title := s.tr.TF("git_head_title", map[string]any{"Name": filepath.Base(abs)})
	s.gitJob("diff", "", false, func(ctx context.Context, cl *gitrepo.Client) (any, error) {
		t, trunc, err := cl.DiffHead(ctx, rel)
		return gitTrunc(t, trunc), err
	}, func(v any) {
		t, _ := v.(string)
		if strings.TrimSpace(t) == "" {
			t = s.tr.T("git_diff_empty")
		}
		od := s.gitOpenText(title, t)
		s.attachAssetDiff(od, assetSrc{path: rel, old: assetRef{rev: gitrepo.RevHEAD}, cur: assetRef{disk: true}, how: "head"})
	})
}
