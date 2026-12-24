package ui

import (
	"context"
	"errors"
	"image"
	"image/color"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"pagezero/internal/c64/screen"
	"pagezero/internal/fsutil"
	"pagezero/internal/gfx"
	"pagezero/internal/gfx/convert"
	"pagezero/internal/ide"
	"pagezero/internal/ui/gfxed"
	"pagezero/internal/ui/kit"
	"pagezero/internal/walkguard"
)

// Import turns a picture into C64 graphics. The dialog replaces the editor
// area while it is open: a list of the pictures of the project (or a typed
// path), then the options with a before and after preview and the error of
// the conversion. The conversion runs in a goroutine and is cancelled when
// an option changes or the dialog closes; the result is applied as one undo
// step.

type impTarget struct {
	id    string
	kind  gfxed.Kind
	multi bool
	fli   gfxed.FLITarget // the mode of an FLI family target
}

var impTargets = []impTarget{
	{"bitmap", gfxed.KindBitmap, false, 0},
	{"bitmap_mc", gfxed.KindBitmap, true, 0},
	{"sprite", gfxed.KindSprites, false, 0},
	{"sprite_mc", gfxed.KindSprites, true, 0},
	{"text", gfxed.KindScreen, false, 0},
	{"text_mc", gfxed.KindScreen, true, 0},
	// AFLI, FLI, IFLI and NUFLI are converted line by line within the limits
	// of the mode (NUFLI: ink and paper of each 8x2 cell and the colours of
	// the sprite underlay).
	{"afli", gfxed.KindFLI, false, gfxed.TargetAFLI},
	{"fli", gfxed.KindFLI, true, gfxed.TargetFLI},
	{"ifli", gfxed.KindFLI, true, gfxed.TargetIFLI},
	{"nufli", gfxed.KindNUFLI, false, gfxed.TargetNUFLI},
	// A tile/map project: the picture is cut into characters, tiles and a
	// map (see gfx_import_tiles.go).
	{"tiles", gfxed.KindTiles, false, 0},
	{"tiles_mc", gfxed.KindTiles, true, 0},
	// A sprite sheet: the picture is cut into cells of one sprite (24x21)
	// and each cell becomes a sprite of one set.
	{"sheet", gfxed.KindSprites, false, 0},
	{"sheet_mc", gfxed.KindSprites, true, 0},
}

// isSheet reports whether the target cuts a picture into several sprites.
func (t impTarget) isSheet() bool { return t.id == "sheet" || t.id == "sheet_mc" }

// Limits of the sheet cutting: the offset of the first cell and the gap
// between cells, in pixels of the picture.
const maxSheetStep = 255

// impPrefs are the choices of the import dialog, kept for the session so the
// next import starts with them.
type impPrefs struct {
	set                      bool
	target, pal, dither, fit int
	fixedBg                  bool
	bg, romHalf              int
	sheetOff, sheetGap       int
}

var impDithers = []convert.Dither{convert.DitherNone, convert.DitherFloydSteinberg, convert.DitherBayer2, convert.DitherBayer4, convert.DitherBayer8}
var impFits = []convert.Fit{convert.FitContain, convert.FitCover, convert.FitStretch}
var impPalettes = []string{"pepto", "colodore", "vice"}

// importResult is one finished conversion.
type importResult struct {
	gen     int
	target  int
	errv    float64
	preview *image.NRGBA
	bm      *convert.Bitmap
	fli     *convert.FLIResult
	tiles   *tilesResult
	nu      *convert.NUFLIResult
	sp      *convert.Sprite
	sheet   []*convert.Sprite // the frames of a sprite sheet
	cols    int
	rows    int
	tx      *convert.Text
	err     error
}

type importDlg struct {
	files    []string
	scanning bool

	path    string
	img     image.Image
	loading bool
	loadErr error
	before  paint.ImageOp
	hasBef  bool

	target, pal, dither, fit int
	fixedBg                  bool
	bg                       int
	romHalf                  int
	note                     string
	tp                       tileParams // the tile project a picture goes into
	sheetOff, sheetGap       int        // the cutting of a sprite sheet

	res    *importResult
	after  paint.ImageOp
	hasAft bool
	busy   bool
	gen    int
	cancel context.CancelFunc

	mu       sync.Mutex
	inbox    *importResult
	loaded   *loadedImage
	scanned  []string
	scanDone bool // the scan goroutine has ended (guarded by mu); scanned may be empty
	hits     map[string]*btnState
	// ring is the Tab ring over the buttons of the picture page (B28-P4).
	ring     dlgRing
	ringInit bool
	// The picture list is a stop of its own (B29-N2): Up, Down, Home and End
	// choose a picture, Enter opens it.
	listTag      byte
	listSel      int
	listTop      int
	listSelShown int
}

type loadedImage struct {
	path string
	img  image.Image
	err  error
}

// close cancels what the dialog still computes.
func (d *importDlg) close() {
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
	d.gen++ // late results are dropped
}

// startImport opens the import dialog.
func (s *state) startImport() {
	if s.gfx.imp != nil || s.gfxRefused() {
		return
	}
	d := &importDlg{scanning: true, hits: map[string]*btnState{}}
	if p := s.gfx.impPrefs; p.set {
		d.target, d.pal, d.dither, d.fit = p.target, p.pal, p.dither, p.fit
		d.fixedBg, d.bg, d.romHalf = p.fixedBg, p.bg, p.romHalf
		d.sheetOff, d.sheetGap = p.sheetOff, p.sheetGap
	}
	// The target follows the editor that is open.
	if t := s.curGfx(); t != nil {
		switch t.ed.Kind {
		case gfxed.KindBitmap:
			d.target = 0
			if t.ed.Model().(*gfx.Bitmap).Multi() {
				d.target = 1
			}
		case gfxed.KindSprites:
			d.target = 2
			if t.ed.Model().(*gfx.SpriteSet).Sprite(t.ed.CurrentSprite()).Multi() {
				d.target = 3
			}
		case gfxed.KindScreen:
			d.target = 4
			if t.ed.Model().(*gfx.TextScreen).Mode() == gfx.TextMulticolour {
				d.target = 5
			}
		case gfxed.KindFLI, gfxed.KindNUFLI:
			if tg, ok := t.ed.Target(); ok {
				d.target = 6 + int(tg)
			}
		case gfxed.KindTiles:
			d.target = 10
			if t.ed.Model().(*gfx.TileMap).Mode() == gfx.TileMulti {
				d.target = 11
			}
		}
	}
	s.gfx.imp = d
	root := ""
	switch {
	case s.ws.Project != nil:
		root = s.ws.Project.Root
	case s.doc.Path != "":
		root = filepath.Dir(s.doc.Path)
	}
	go d.scan(root, scanPictures, s.wake)
	s.ask(s.tr.T("gfx_import_path"), "", nil, func(text string) { s.loadImage(text) })
	if a := s.gfx.ask; a != nil && a.hasText {
		// Down in the path field goes to the picture list (Tab stays with
		// the field).
		a.down = func(gtx layout.Context) {
			if s.gfx.imp == d && d.img == nil && len(d.files) > 0 {
				gtx.Execute(key.FocusCmd{Tag: &d.listTag})
			}
		}
	}
}

// scan runs the picture scan (walk) and hands its result to the dialog. A
// walk that panics ends as an empty result, so the dialog stops looking.
func (d *importDlg) scan(root string, walk func(string) []string, wake func()) {
	var files []string
	defer func() {
		_ = recover()
		d.mu.Lock()
		d.scanned, d.scanDone = files, true
		d.mu.Unlock()
		wake()
	}()
	files = walk(root)
}

// scanPictures lists the pictures below root (a few levels, bounded), as
// paths relative to it.
func scanPictures(root string) []string {
	if root == "" || walkguard.Refused(root) {
		return nil
	}
	var out []string
	visited := 0
	_ = filepath.WalkDir(root, func(p string, de fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		visited++
		if visited > 5000 || len(out) >= 40 {
			return filepath.SkipAll
		}
		rel, _ := filepath.Rel(root, p)
		if de.IsDir() {
			if rel != "." && (strings.HasPrefix(de.Name(), ".") || walkguard.SkipTree[de.Name()] || walkguard.Skip(root, p) || strings.Count(rel, string(filepath.Separator)) >= 4) {
				return filepath.SkipDir
			}
			return nil
		}
		switch strings.ToLower(filepath.Ext(p)) {
		case ".png", ".jpg", ".jpeg", ".gif":
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(out)
	return out
}

// loadImage decodes a picture in the background.
func (s *state) loadImage(text string) {
	d := s.gfx.imp
	if d == nil {
		return
	}
	abs, err := s.resolveUserPath(text)
	if err != nil {
		d.loadErr = err
		return
	}
	d.loading, d.loadErr, d.path = true, nil, abs
	go func() {
		defer func() { _ = recover() }()
		li := &loadedImage{path: abs}
		f, err := fsutil.OpenRegular(abs)
		if err == nil {
			li.img, _, err = convert.Decode(f, convert.DefaultLimits)
			f.Close()
		}
		li.err = err
		d.mu.Lock()
		d.loaded = li
		d.mu.Unlock()
		s.wake()
	}()
}

// importErrText is the text of a failure to load a picture: a translated
// sentence for a file that is no picture or too big, the usual file error text
// for everything else (never the decoder's English text).
func (s *state) importErrText(err error) string {
	lim := convert.DefaultLimits
	switch {
	case errors.Is(err, convert.ErrTooBig):
		return s.tr.TF("gfx_import_err_big", map[string]any{"W": lim.MaxWidth, "H": lim.MaxHeight, "MB": lim.MaxBytes >> 20})
	case errors.Is(err, convert.ErrEmpty):
		return s.tr.T("gfx_import_err_empty")
	case errors.Is(err, convert.ErrFormat):
		return s.tr.T("gfx_import_err_format")
	}
	return s.osErrText(err)
}

// pollImport takes in what the goroutines of the dialog produced.
func (s *state) pollImport(d *importDlg) {
	d.mu.Lock()
	li, res, scanned, scanDone := d.loaded, d.inbox, d.scanned, d.scanDone
	d.loaded, d.inbox, d.scanned, d.scanDone = nil, nil, nil, false
	d.mu.Unlock()
	if scanDone {
		// Only the end of the walk ends the "looking" state: an empty
		// result is a result, not a walk in progress.
		d.files, d.scanning = scanned, false
	}
	if li != nil && li.path == d.path {
		d.loading = false
		if li.err != nil {
			d.loadErr = li.err
		} else {
			d.img = li.img
			d.before = paint.NewImageOp(thumbnail(li.img, 320, 200))
			d.before.Filter = paint.FilterNearest
			d.hasBef = true
			s.runImport()
		}
	}
	if res != nil && res.gen == d.gen {
		d.busy = false
		d.res = res
		if res.preview != nil {
			d.after = paint.NewImageOp(res.preview)
			d.after.Filter = paint.FilterNearest
			d.hasAft = true
		}
	}
}

// thumbnail fits the picture into w x h (nearest neighbour, keeps the
// aspect ratio).
func thumbnail(src image.Image, w, h int) *image.NRGBA {
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	if b.Dx() == 0 || b.Dy() == 0 {
		return dst
	}
	sc := min(float64(w)/float64(b.Dx()), float64(h)/float64(b.Dy()))
	tw, th := max(int(float64(b.Dx())*sc), 1), max(int(float64(b.Dy())*sc), 1)
	ox, oy := (w-tw)/2, (h-th)/2
	for y := 0; y < th; y++ {
		for x := 0; x < tw; x++ {
			c := color.NRGBAModel.Convert(src.At(b.Min.X+x*b.Dx()/tw, b.Min.Y+y*b.Dy()/th)).(color.NRGBA)
			dst.SetNRGBA(ox+x, oy+y, c)
		}
	}
	return dst
}

func (d *importDlg) options() convert.Options {
	pal, _ := convert.PaletteByName(impPalettes[d.pal])
	return convert.Options{
		Palette: pal, Dither: impDithers[d.dither],
		Scale:           convert.ScaleOptions{Fit: impFits[d.fit]},
		FixedBackground: d.fixedBg, Background: uint8(d.bg),
	}
}

// runImport (re)starts the conversion with the current options.
func (s *state) runImport() {
	d := s.gfx.imp
	if d == nil || d.img == nil {
		return
	}
	d.close()
	s.gfx.impPrefs = impPrefs{true, d.target, d.pal, d.dither, d.fit, d.fixedBg, d.bg, d.romHalf, d.sheetOff, d.sheetGap}
	t := impTargets[d.target]
	o := d.options()
	d.note = ""
	d.tp = s.tileImportParams()
	if t.kind == gfxed.KindScreen {
		rom, err := s.charROM()
		if err != nil || len(rom) < ide.CharROMSize {
			d.note = s.tr.T("gfx_import_no_rom")
			d.res, d.busy, d.hasAft = nil, false, false
			return
		}
		o.Charset = append([]byte(nil), rom[d.romHalf*gfx.CharsetBytes:(d.romHalf+1)*gfx.CharsetBytes]...)
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	d.busy = true
	gen, target, img, tp := d.gen, d.target, d.img, d.tp
	off, gap := d.sheetOff, d.sheetGap
	go func() {
		defer func() {
			if r := recover(); r != nil {
				cancel()
			}
		}()
		var res *importResult
		if impTargets[target].isSheet() {
			res = convertSheet(ctx, img, impTargets[target], o, off, gap)
		} else {
			res = convertPicture(ctx, img, impTargets[target], o, tp)
		}
		res.gen, res.target = gen, target
		if ctx.Err() != nil {
			return
		}
		d.mu.Lock()
		d.inbox = res
		d.mu.Unlock()
		s.wake()
	}()
}

// sheetGrid is the number of cells of a sheet of w x h pixels, cut from the
// offset with the gap between cells; at least one cell, at most
// gfx.MaxSprites.
func sheetGrid(w, h, off, gap int) (cols, rows int) {
	n := func(size, cell int) int {
		if size-off < cell {
			return 1
		}
		return (size - off + gap) / (cell + gap)
	}
	cols, rows = max(n(w, gfx.SpriteW), 1), max(n(h, gfx.SpriteH), 1)
	for cols*rows > gfx.MaxSprites {
		rows--
	}
	return cols, rows
}

// sheetCell copies the cell at column c, row r of the sheet; what lies
// outside the picture is transparent.
func sheetCell(img image.Image, c, r, off, gap int) *image.NRGBA {
	b := img.Bounds()
	x0 := b.Min.X + off + c*(gfx.SpriteW+gap)
	y0 := b.Min.Y + off + r*(gfx.SpriteH+gap)
	cell := image.NewNRGBA(image.Rect(0, 0, gfx.SpriteW, gfx.SpriteH))
	for y := 0; y < gfx.SpriteH; y++ {
		for x := 0; x < gfx.SpriteW; x++ {
			if px, py := x0+x, y0+y; px < b.Max.X && py < b.Max.Y {
				cell.SetNRGBA(x, y, color.NRGBAModel.Convert(img.At(px, py)).(color.NRGBA))
			}
		}
	}
	return cell
}

// convertSheet cuts the picture into sprites of 24x21 pixels, row by row, and
// converts each. The sprites of a set share the multicolour and background
// colours, so those of the first frame are used; trailing frames without a
// pixel are dropped. The preview is the grid of the converted frames.
func convertSheet(ctx context.Context, img image.Image, t impTarget, o convert.Options, off, gap int) *importResult {
	res := &importResult{}
	b := img.Bounds()
	cols, rows := sheetGrid(b.Dx(), b.Dy(), off, gap)
	prev := image.NewNRGBA(image.Rect(0, 0, cols*gfx.SpriteW, rows*gfx.SpriteH))
	var sum float64
	for i := 0; i < cols*rows; i++ {
		c, r := i%cols, i/cols
		cell := sheetCell(img, c, r, off, gap)
		var sr *convert.SpriteResult
		var err error
		if t.multi {
			sr, err = convert.ConvertMulticolourSprite(ctx, cell, o)
		} else {
			sr, err = convert.ConvertHiresSprite(ctx, cell, o)
		}
		if err != nil {
			res.err = err
			return res
		}
		res.sheet = append(res.sheet, &sr.Sprite)
		sum += sr.Error
		if sr.Preview != nil {
			for y := 0; y < gfx.SpriteH; y++ {
				for x := 0; x < gfx.SpriteW; x++ {
					prev.SetNRGBA(c*gfx.SpriteW+x, r*gfx.SpriteH+y, sr.Preview.NRGBAAt(x, y))
				}
			}
		}
	}
	// Trailing frames that are empty are not kept (one frame always is).
	for n := len(res.sheet); n > 1 && res.sheet[n-1].Data == ([63]byte{}); n-- {
		res.sheet = res.sheet[:n-1]
	}
	res.cols, res.rows = cols, rows
	res.errv = sum / float64(cols*rows)
	res.preview = prev
	return res
}

func convertPicture(ctx context.Context, img image.Image, t impTarget, o convert.Options, tp tileParams) *importResult {
	if t.kind == gfxed.KindTiles {
		return convertTiles(ctx, img, t, o, tp)
	}
	res := &importResult{}
	if t.kind == gfxed.KindFLI {
		// The colours of every line are chosen within the limits of the mode.
		kind := convert.FLIHires
		switch t.fli {
		case gfxed.TargetFLI:
			kind = convert.FLIMulti
		case gfxed.TargetIFLI:
			kind = convert.FLIInterlaced
		}
		r, err := convert.ConvertFLI(ctx, img, kind, o)
		if err != nil {
			res.err = err
			return res
		}
		res.fli, res.errv, res.preview = r, r.Error, r.Preview
		return res
	}
	if t.kind == gfxed.KindNUFLI {
		r, err := convert.ConvertNUFLI(ctx, img, o)
		if err != nil {
			res.err = err
			return res
		}
		res.nu, res.errv, res.preview = r, r.Error, r.Preview
		return res
	}
	switch t.kind {
	case gfxed.KindBitmap:
		var r *convert.BitmapResult
		var err error
		if t.multi {
			r, err = convert.ConvertMulticolourBitmap(ctx, img, o)
		} else {
			r, err = convert.ConvertHiresBitmap(ctx, img, o)
		}
		if err != nil {
			res.err = err
			return res
		}
		res.bm, res.errv, res.preview = &r.Bitmap, r.Error, r.Preview
	case gfxed.KindSprites:
		var r *convert.SpriteResult
		var err error
		if t.multi {
			r, err = convert.ConvertMulticolourSprite(ctx, img, o)
		} else {
			r, err = convert.ConvertHiresSprite(ctx, img, o)
		}
		if err != nil {
			res.err = err
			return res
		}
		res.sp, res.errv, res.preview = &r.Sprite, r.Error, r.Preview
	default:
		var r *convert.TextResult
		var err error
		if t.multi {
			r, err = convert.ConvertMulticolourText(ctx, img, o)
		} else {
			r, err = convert.ConvertText(ctx, img, o)
		}
		if err != nil {
			res.err = err
			return res
		}
		res.tx, res.errv, res.preview = &r.Text, r.Error, r.Preview
	}
	return res
}

// ---- apply ----

func (s *state) applyImport() {
	d := s.gfx.imp
	if d == nil || d.res == nil || d.busy || d.res.err != nil || d.res.gen != d.gen {
		return
	}
	res := d.res
	t := impTargets[res.target]
	d.close()
	s.gfx.imp = nil
	s.closeAsk()
	if t.kind == gfxed.KindTiles {
		s.applyTilesImport(res, d.path)
		return
	}
	cur := s.curGfx()
	if cur != nil && cur.ed.Kind == t.kind && s.sameTarget(cur.ed, t) {
		if err := cur.ed.Edit(func() error { return s.fillEditor(cur.ed, res, t) }); err != nil {
			s.status = s.tr.TF("gfx_import_failed", map[string]any{"Err": s.osErrText(err)})
			return
		}
		s.tabStatus(s.tr.TF("gfx_import_applied", map[string]any{"Error": formatErr(res.errv)}))
		return
	}
	ed, err := s.newImported(res, t)
	if err != nil {
		s.status = s.tr.TF("gfx_import_failed", map[string]any{"Err": s.osErrText(err)})
		return
	}
	ed.Name = strings.TrimSuffix(filepath.Base(d.path), filepath.Ext(d.path))
	gt := s.addGfx(ed)
	s.tabStatus(s.tr.TF("gfx_import_applied", map[string]any{"Error": formatErr(res.errv)}))
	if t.isSheet() {
		s.tabStatus(s.tr.TF("gfx_import_sheet_applied", map[string]any{"N": len(res.sheet), "Error": formatErr(res.errv)}))
	}
	// A new sprite set or bitmap is kept at once: the strip offers
	// assets/<picture>.<ext>, and the toast after the save inserts the
	// !binary line (a bitmap also shows it in VICE).
	switch t.kind {
	case gfxed.KindSprites:
		s.askSaveGfxAsWith(gt, nil, nil)
	case gfxed.KindBitmap:
		s.askSaveGfxAsWith(gt, nil, s.gfxShowActions)
	}
}

func formatErr(v float64) string {
	n := int(v*10 + 0.5)
	return itoaInt(n/10) + "." + itoaInt(n%10)
}

func itoaInt(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// sameTarget reports whether the editor can take the conversion in place:
// bitmaps by their colour mode; sprites and text screens always (the
// conversion sets the mode).
func (s *state) sameTarget(ed *gfxed.Editor, t impTarget) bool {
	if t.kind == gfxed.KindFLI || t.kind == gfxed.KindNUFLI || t.isSheet() {
		return false
	}
	if bm, ok := ed.Model().(*gfx.Bitmap); ok {
		return bm.Multi() == t.multi
	}
	return true
}

func (s *state) fillEditor(ed *gfxed.Editor, res *importResult, t impTarget) error {
	switch m := ed.Model().(type) {
	case *gfx.Bitmap:
		nb, err := gfx.NewBitmapFrom(t.multi, res.bm.Bitmap[:], res.bm.Screen[:], res.bm.Colour[:], m.Border(), res.bm.Background)
		if err != nil {
			return err
		}
		if t.multi {
			if err := m.SetBackground(nb.Background()); err != nil {
				return err
			}
		}
		w, h := nb.Size()
		vals := make([]int, 0, w*h)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				vals = append(vals, nb.At(x, y))
			}
		}
		return m.Write(0, 0, w, h, vals)
	case *gfx.SpriteSet:
		sp := m.Sprite(ed.CurrentSprite())
		if err := sp.SetMulti(t.multi); err != nil {
			return err
		}
		if err := sp.SetBytes(res.sp.Data[:]); err != nil {
			return err
		}
		if err := sp.SetColour(res.sp.Colour); err != nil {
			return err
		}
		bg, mc1, mc2 := m.Colours()
		if t.multi {
			mc1, mc2 = res.sp.MC1, res.sp.MC2
		}
		return m.SetColours(bg, mc1, mc2)
	case *gfx.TextScreen:
		mode := gfx.TextStandard
		if t.multi {
			mode = gfx.TextMulticolour
		}
		if err := m.SetMode(mode); err != nil {
			return err
		}
		if err := m.SetBackground(0, res.tx.Background); err != nil {
			return err
		}
		if t.multi {
			if err := m.SetBackground(1, res.tx.MC1); err != nil {
				return err
			}
			if err := m.SetBackground(2, res.tx.MC2); err != nil {
				return err
			}
		}
		vals := make([]int, gfx.Cells)
		for i := range vals {
			vals[i] = int(res.tx.Chars[i]) | int(res.tx.Colours[i]&15)<<8
		}
		return m.Write(0, 0, gfx.Cols, gfx.Rows, vals)
	}
	return errors.New("unknown kind")
}

// newImported makes an editor of a new asset from a conversion.
func (s *state) newImported(res *importResult, t impTarget) (*gfxed.Editor, error) {
	var model any
	switch t.kind {
	case gfxed.KindFLI:
		ed, bad, err := gfxed.NewFromFLIFrames(s.tr, t.fli, res.fli.Frames, res.fli.Background)
		if err == nil && len(bad) > 0 {
			ed.SetStatus(s.tr.TF("gfx_convert_marked", map[string]any{"N": len(bad)}))
		}
		return ed, err
	case gfxed.KindNUFLI:
		ed, err := gfxed.NewEditor(s.tr, res.nu.Model)
		if err == nil && res.nu.Unplaced > 0 {
			ed.SetStatus(s.tr.TF("gfx_convert_unplaced", map[string]any{"N": res.nu.Unplaced}))
		}
		return ed, err
	case gfxed.KindBitmap:
		bm, err := gfx.NewBitmapFrom(t.multi, res.bm.Bitmap[:], res.bm.Screen[:], res.bm.Colour[:], 14, res.bm.Background)
		if err != nil {
			return nil, err
		}
		model = bm
	case gfxed.KindSprites:
		ss := gfx.NewSpriteSet(max(len(res.sheet), 1))
		var err error
		if t.isSheet() {
			err = s.fillSheet(ss, res, t)
		} else {
			err = s.fillSprites(ss, res, t)
		}
		if err != nil {
			return nil, err
		}
		model = ss
	default:
		mode := gfx.TextStandard
		if t.multi {
			mode = gfx.TextMulticolour
		}
		ts, err := gfx.NewTextScreenFrom(mode, res.tx.Chars[:], res.tx.Colours[:], [5]byte{14, res.tx.Background, res.tx.MC1, res.tx.MC2, 0})
		if err != nil {
			return nil, err
		}
		model = ts
	}
	return gfxed.NewEditor(s.tr, model)
}

// fillSheet fills the sprites of a set from the frames of a sheet.
func (s *state) fillSheet(ss *gfx.SpriteSet, res *importResult, t impTarget) error {
	for i, fr := range res.sheet {
		sp := ss.Sprite(i)
		if err := sp.SetMulti(t.multi); err != nil {
			return err
		}
		if err := sp.SetBytes(fr.Data[:]); err != nil {
			return err
		}
		if err := sp.SetColour(fr.Colour); err != nil {
			return err
		}
	}
	first := res.sheet[0]
	if err := ss.SetColours(first.Background, first.MC1, first.MC2); err != nil {
		return err
	}
	ss.ClearHistory()
	return nil
}

func (s *state) fillSprites(ss *gfx.SpriteSet, res *importResult, t impTarget) error {
	sp := ss.Sprite(0)
	if err := sp.SetMulti(t.multi); err != nil {
		return err
	}
	if err := sp.SetBytes(res.sp.Data[:]); err != nil {
		return err
	}
	if err := sp.SetColour(res.sp.Colour); err != nil {
		return err
	}
	if err := ss.SetColours(res.sp.Background, res.sp.MC1, res.sp.MC2); err != nil {
		return err
	}
	ss.ClearHistory()
	return nil
}

// ---- drawing ----

type uiBtn struct {
	id       string
	label    string
	on       bool
	disabled bool
	primary  bool // the main action of the dialog
	w        int
	swatch   int    // 1+C64 colour
	why      string // why the button is off, shown as its tooltip
	act      func()
}

// btnRow draws buttons from (x, y); it returns the x after the last.
func (s *state) btnRow(gtx layout.Context, hits map[string]*btnState, ring *dlgRing, x, y, h int, items []uiBtn) int {
	x, _ = s.btnFlow(gtx, hits, ring, x, 1<<30, y, h, items)
	return x
}

// btnFlow draws buttons from (x, y) and goes on at x0 on the next line when
// one would end past maxX; it returns the x after the last and its line's y.
func (s *state) btnFlow(gtx layout.Context, hits map[string]*btnState, ring *dlgRing, x, maxX, y, h int, items []uiBtn) (int, int) {
	x0 := x
	for _, it := range items {
		w := s.btnW(gtx, btnSpec{label: it.label, size: kit.Small, textSp: 12}) + gtx.Dp(4)
		if it.w > 0 {
			w = gtx.Dp(unit.Dp(it.w))
		}
		if x > x0 && x+w > maxX {
			x, y = x0, y+h+gtx.Dp(3)
		}
		r := image.Rect(x, y, x+w, y+h)
		st := hits[it.id]
		if st == nil {
			st = new(btnState)
			hits[it.id] = st
		}
		lbl := it.label
		if lbl == "" {
			lbl = it.id
		}
		d := sem{role: roleButton, label: lbl, selected: it.on, disabled: it.disabled}
		pressed, focused := s.pressArea(gtx, st, r, it.disabled, d), false
		if ring != nil && !it.disabled {
			// A stop of the Tab ring: Enter or Space presses it.
			var fired bool
			focused, fired = ring.button(gtx)
			pressed = pressed || fired
		}
		if pressed && it.act != nil {
			it.act()
		}
		if it.swatch > 0 {
			// A C64 colour: exact, with the theme's border, and the focus
			// colour's ring when chosen.
			rad := gtx.Dp(3)
			kit.FillRRect(gtx.Ops, r, rad, tok().Border)
			kit.FillRRect(gtx.Ops, r.Inset(1), max(rad-1, 0), s.palette()[it.swatch-1])
			if it.on || focused {
				kit.Ring(gtx.Ops, r.Inset(-1), rad+1, float32(max(gtx.Dp(2), 2)), tok().Focus)
			} else if st.hover {
				kit.Ring(gtx.Ops, r, rad, 1, tok().TextSecondary)
			}
		} else {
			v := kit.Toggle
			if it.primary {
				v = kit.Primary
			}
			s.paintBtn(gtx, r, btnSpec{label: it.label, variant: v, size: kit.Small, on: it.on, off: it.disabled, textSp: 12, focused: focused}, st.hover, st.pressed)
			if it.disabled && it.why != "" {
				s.hoverTip(gtx, st, r, it.why, "", false)
			}
		}
		x += w + gtx.Dp(3)
	}
	return x, y
}

// impRow draws a row of the import dialog: its name in the label column
// and its buttons, wrapping. It returns the y of the next row.
func (s *state) impRow(gtx layout.Context, d *importDlg, y, rowH, labelW, maxX int, name string, items []uiBtn) int {
	s.label(gtx, name, image.Pt(gtx.Dp(12), y+(rowH-2-gtx.Sp(16))/2), tok().TextSecondary, 12)
	d.ring.newGroup() // a row of options is one group of the Tab ring
	_, y = s.btnFlow(gtx, d.hits, &d.ring, gtx.Dp(12)+labelW, maxX, y, rowH-2, items)
	return y + rowH
}

func (s *state) palette() *screen.Palette { return &screen.Pepto }

func (s *state) label(gtx layout.Context, text string, p image.Point, c color.NRGBA, size float32) image.Point {
	st := op.Offset(p).Push(gtx.Ops)
	l := material.Label(s.th, unit.Sp(size), text)
	l.Color, l.MaxLines = c, 1
	g := gtx
	g.Constraints.Min = image.Point{}
	d := l.Layout(g)
	st.Pop()
	return d.Size
}

func (s *state) layoutImport(gtx layout.Context) layout.Dimensions {
	d := s.gfx.imp
	size := gtx.Constraints.Max
	s.pollImport(d)
	paint.FillShape(gtx.Ops, tok().Base, clip.Rect{Max: size}.Op())
	rowH := gtx.Dp(26)
	tr := s.tr
	y := gtx.Dp(6)
	s.label(gtx, tr.T("gfx_import_title"), image.Pt(gtx.Dp(8), y), tok().Text, 14)
	if d.img == nil {
		return s.layoutImportList(gtx, d, size)
	}
	s.importKeys(gtx, d)
	defer d.ring.end(gtx)
	s.label(gtx, filepath.Base(d.path), image.Pt(gtx.Dp(180), y+2), tok().TextSecondary, 12)
	y += rowH + 2
	maxX := size.X - gtx.Dp(12)
	labelW := 0
	for _, id := range []string{"gfx_import_target", "gfx_import_palette", "gfx_import_dither", "gfx_import_fit", "gfx_import_bg", "gfx_import_sheet"} {
		labelW = max(labelW, s.textW(gtx, tr.T(id), 12))
	}
	labelW += gtx.Dp(16)

	// Target.
	rom, romErr := s.charROM()
	haveROM := romErr == nil && len(rom) >= ide.CharROMSize
	var items []uiBtn
	for i, tg := range impTargets {
		i, tg := i, tg
		items = append(items, uiBtn{id: "t" + itoaInt(i), label: impTargetLabel(tr, i), on: d.target == i,
			disabled: tg.kind == gfxed.KindScreen && !haveROM, why: tr.T("gfx_import_text_why"),
			act: func() { d.target = i; s.runImport() }})
	}
	y = s.impRow(gtx, d, y, rowH, labelW, maxX, tr.T("gfx_import_target"), items)

	// Palette, dither, fit.
	items = items[:0]
	for i, p := range impPalettes {
		i := i
		items = append(items, uiBtn{id: "p" + itoaInt(i), label: strings.ToUpper(p[:1]) + p[1:], on: d.pal == i, act: func() { d.pal = i; s.runImport() }})
	}
	y = s.impRow(gtx, d, y, rowH, labelW, maxX, tr.T("gfx_import_palette"), items)
	items = items[:0]
	for i := range impDithers {
		i := i
		items = append(items, uiBtn{id: "d" + itoaInt(i), label: impDitherLabel(tr, i), on: d.dither == i, act: func() { d.dither = i; s.runImport() }})
	}
	y = s.impRow(gtx, d, y, rowH, labelW, maxX, tr.T("gfx_import_dither"), items)
	items = items[:0]
	for i := range impFits {
		i := i
		items = append(items, uiBtn{id: "f" + itoaInt(i), label: impFitLabel(tr, i), on: d.fit == i, act: func() { d.fit = i; s.runImport() }})
	}
	if impTargets[d.target].kind == gfxed.KindScreen {
		items = append(items,
			uiBtn{id: "r0", label: tr.T("gfx_font_rom_upper"), on: d.romHalf == 0, act: func() { d.romHalf = 0; s.runImport() }},
			uiBtn{id: "r1", label: tr.T("gfx_font_rom_lower"), on: d.romHalf == 1, act: func() { d.romHalf = 1; s.runImport() }})
	}
	y = s.impRow(gtx, d, y, rowH, labelW, maxX, tr.T("gfx_import_fit"), items)

	// The cutting of a sprite sheet.
	if impTargets[d.target].isSheet() {
		step := func(id, label string, v *int) []uiBtn {
			add := func(delta int) func() {
				return func() { *v = max(0, min(maxSheetStep, *v+delta)); s.runImport() }
			}
			return []uiBtn{
				{id: id + "v", label: label, disabled: true, w: 110},
				{id: id + "m8", label: "-8", w: 30, act: add(-8)}, {id: id + "m1", label: "-1", w: 30, act: add(-1)},
				{id: id + "p1", label: "+1", w: 30, act: add(1)}, {id: id + "p8", label: "+8", w: 30, act: add(8)},
			}
		}
		items = append(step("so", tr.TF("gfx_sheet_offset", map[string]any{"N": d.sheetOff}), &d.sheetOff), step("sg", tr.TF("gfx_sheet_gap", map[string]any{"N": d.sheetGap}), &d.sheetGap)...)
		y = s.impRow(gtx, d, y, rowH, labelW, maxX, tr.T("gfx_import_sheet"), items)
	}

	// Background.
	items = []uiBtn{{id: "bgauto", label: tr.T("gfx_bg_auto"), on: !d.fixedBg, act: func() { d.fixedBg = false; s.runImport() }}}
	for c := 0; c < 16; c++ {
		c := c
		items = append(items, uiBtn{id: "bg" + itoaInt(c), swatch: c + 1, w: 20, on: d.fixedBg && d.bg == c,
			act: func() { d.fixedBg, d.bg = true, c; s.runImport() }})
	}
	y = s.impRow(gtx, d, y, rowH, labelW, maxX, tr.T("gfx_import_bg"), items) + gtx.Dp(4)

	// Apply and cancel, and the result.
	items = []uiBtn{
		{id: "apply", label: tr.T("gfx_import_apply"), primary: true, disabled: d.res == nil || d.busy || d.res.err != nil, act: s.applyImport},
		{id: "cancel", label: tr.T("gfx_import_cancel"), act: s.cancelImport},
	}
	d.ring.newGroup()
	x := s.btnRow(gtx, d.hits, &d.ring, gtx.Dp(12), y, rowH-2, items) + gtx.Dp(8)
	msg := ""
	switch {
	case d.note != "":
		msg = d.note
	case d.busy:
		msg = tr.T("gfx_import_converting")
	case d.res != nil && d.res.err != nil:
		msg = s.tr.TF("gfx_import_failed", map[string]any{"Err": s.osErrText(d.res.err)})
	case d.res != nil && len(d.res.sheet) > 0:
		msg = s.tr.TF("gfx_import_sheet_result", map[string]any{"N": len(d.res.sheet), "Cols": d.res.cols, "Rows": d.res.rows, "Error": formatErr(d.res.errv)})
	case d.res != nil && d.res.tiles != nil:
		r := d.res.tiles.rep
		msg = s.tr.TF("gfx_import_tiles_result", map[string]any{"Chars": r.Chars, "Tiles": r.Tiles, "W": r.MapW, "H": r.MapH, "Error": formatErr(d.res.errv)})
		if r.Over {
			msg += " " + s.tr.TF("gfx_tm_imp_warn", map[string]any{"N": r.Chars, "Limit": r.CharLimit})
		}
	case d.res != nil:
		msg = s.tr.TF("gfx_import_error", map[string]any{"Error": formatErr(d.res.errv), "Rating": s.importRating(d.res.errv)})
	}
	s.label(gtx, msg, image.Pt(x, y+4), tok().Text, 13)
	y += rowH + gtx.Dp(6)

	// Before and after, side by side.
	// Each picture has a caption, so it is clear which is the source.
	if d.hasBef {
		s.label(gtx, tr.T("gfx_import_original"), image.Pt(gtx.Dp(8), y), tok().TextSecondary, 12)
	}
	if d.hasAft && !d.busy {
		s.label(gtx, tr.T("gfx_import_result"), image.Pt(gtx.Dp(16)+(size.X-gtx.Dp(24))/2, y), tok().TextSecondary, 12)
	}
	y += gtx.Dp(18)
	avail := image.Pt((size.X-gtx.Dp(24))/2, size.Y-y-gtx.Dp(8))
	if d.hasBef {
		sc := max(1, min(avail.X/320, avail.Y/200))
		s.drawOp(gtx, d.before, image.Pt(gtx.Dp(8), y), sc)
	}
	if d.hasAft && !d.busy {
		sz := d.after.Size()
		sc := max(1, min(avail.X/sz.X, avail.Y/sz.Y))
		s.drawOp(gtx, d.after, image.Pt(gtx.Dp(16)+avail.X, y), sc)
	}
	return layout.Dimensions{Size: size}
}

// drawOp draws an image op at p, scaled by sc.
func (s *state) drawOp(gtx layout.Context, io paint.ImageOp, p image.Point, sc int) {
	defer op.Affine(f32.Affine2D{}.Scale(f32.Pt(0, 0), f32.Pt(float32(sc), float32(sc))).Offset(f32.Pt(float32(p.X), float32(p.Y)))).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: io.Size()}.Push(gtx.Ops).Pop()
	io.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

// importKeys is the keyboard of the picture page: Tab and Shift+Tab walk the
// buttons, Enter or Space press the one that has the ring, Escape closes the
// page as the list does (B28-P4). The buttons are in groups (a row each): Tab
// moves between the groups, the arrows inside one, and Enter applies when
// the ring is on no button (B29-N1).
func (s *state) importKeys(gtx layout.Context, d *importDlg) {
	if !d.ringInit {
		// The ring has the keyboard but no stop when the page opens:
		// Enter applies, the first Tab goes to the first group.
		d.ringInit = true
		d.ring.reset()
		d.ring.cur = -1
		gtx.Execute(key.FocusCmd{Tag: &d.ring.park})
	}
	fs := d.ring.filters()
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		if ke.Name == key.NameEscape {
			s.cancelImport()
			return
		}
		if (ke.Name == key.NameReturn || ke.Name == key.NameEnter) && d.ring.cur < 0 {
			// Enter outside a button is the default action: apply.
			if d.res != nil && !d.busy && d.res.err == nil {
				s.applyImport()
				return
			}
			continue
		}
		d.ring.handle(gtx, ke)
	}
}

func (s *state) layoutImportList(gtx layout.Context, d *importDlg, size image.Point) layout.Dimensions {
	tr := s.tr
	y := gtx.Dp(36)
	switch {
	case d.loading:
		s.label(gtx, tr.T("gfx_import_loading"), image.Pt(gtx.Dp(8), y), tok().Text, 13)
	case d.loadErr != nil:
		s.label(gtx, s.importErrText(d.loadErr), image.Pt(gtx.Dp(8), y), tok().Error, 13)
	case d.scanning:
		s.label(gtx, tr.T("gfx_import_scanning"), image.Pt(gtx.Dp(8), y), tok().TextSecondary, 13)
	default:
		s.label(gtx, tr.T("gfx_import_choose"), image.Pt(gtx.Dp(8), y), tok().TextSecondary, 13)
	}
	y += gtx.Dp(26)
	rowH := gtx.Dp(26)
	rows := max((size.Y-y)/rowH, 1)
	n := len(d.files)
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: &d.listTag},
			key.Filter{Focus: &d.listTag, Name: key.NameUpArrow},
			key.Filter{Focus: &d.listTag, Name: key.NameDownArrow},
			key.Filter{Focus: &d.listTag, Name: key.NameHome},
			key.Filter{Focus: &d.listTag, Name: key.NameEnd},
			key.Filter{Focus: &d.listTag, Name: key.NameReturn},
			key.Filter{Focus: &d.listTag, Name: key.NameEnter},
		)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press || n == 0 {
			continue
		}
		switch ke.Name {
		case key.NameUpArrow:
			d.listSel = max(d.listSel-1, 0)
		case key.NameDownArrow:
			d.listSel = min(d.listSel+1, n-1)
		case key.NameHome:
			d.listSel = 0
		case key.NameEnd:
			d.listSel = n - 1
		case key.NameReturn, key.NameEnter:
			if d.listSel < n {
				s.loadImage(d.files[d.listSel])
				return layout.Dimensions{Size: size}
			}
		}
	}
	d.listSel = min(max(d.listSel, 0), max(n-1, 0))
	if d.listSelShown != d.listSel {
		d.listSelShown = d.listSel
		if d.listSel < d.listTop {
			d.listTop = d.listSel
		} else if d.listSel >= d.listTop+rows {
			d.listTop = d.listSel - rows + 1
		}
	}
	d.listTop = min(max(d.listTop, 0), max(n-rows, 0))
	focused := gtx.Focused(&d.listTag)
	cl := clip.Rect{Min: image.Pt(0, y), Max: image.Pt(size.X, size.Y)}.Push(gtx.Ops)
	event.Op(gtx.Ops, &d.listTag)
	cl.Pop()
	for i := d.listTop; i < n; i++ {
		f := d.files[i]
		if y+rowH > size.Y {
			break
		}
		w := len([]rune(f))*7 + 16
		s.btnRow(gtx, d.hits, nil, gtx.Dp(8), y, rowH-2, []uiBtn{{id: "f:" + f, label: f, w: w, on: focused && i == d.listSel, act: func() { s.loadImage(f) }}})
		if focused && i == d.listSel {
			kit.Ring(gtx.Ops, image.Rect(gtx.Dp(8), y, gtx.Dp(8)+gtx.Dp(unit.Dp(w)), y+rowH-2).Inset(-1), gtx.Dp(4), float32(max(gtx.Dp(2), 2)), tok().Focus)
		}
		y += rowH
	}
	// Escape closes the dialog.
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			s.cancelImport()
		}
	}
	s.btnRow(gtx, d.hits, nil, size.X-gtx.Dp(110), gtx.Dp(4), rowH-2, []uiBtn{{id: "cancel0", label: tr.T("gfx_import_cancel"), act: s.cancelImport}})
	return layout.Dimensions{Size: size}
}

func (s *state) cancelImport() {
	if d := s.gfx.imp; d != nil {
		d.close()
	}
	s.gfx.imp = nil
	s.closeAsk()
}

// The labels chosen at run time; the message IDs are literals so that the
// check of the message files finds them.

func impTargetLabel(tr interface{ T(string) string }, i int) string {
	switch i {
	case 0:
		return tr.T("gfx_imp_bitmap")
	case 1:
		return tr.T("gfx_imp_bitmap_mc")
	case 2:
		return tr.T("gfx_imp_sprite")
	case 3:
		return tr.T("gfx_imp_sprite_mc")
	case 4:
		return tr.T("gfx_imp_text")
	case 5:
		return tr.T("gfx_imp_text_mc")
	case 6:
		return tr.T("gfx_imp_afli")
	case 7:
		return tr.T("gfx_imp_fli")
	case 8:
		return tr.T("gfx_imp_ifli")
	case 9:
		return tr.T("gfx_imp_nufli")
	case 10:
		return tr.T("gfx_imp_tiles")
	case 12:
		return tr.T("gfx_imp_sheet")
	case 13:
		return tr.T("gfx_imp_sheet_mc")
	}
	return tr.T("gfx_imp_tiles_mc")
}

func impDitherLabel(tr interface{ T(string) string }, i int) string {
	switch i {
	case 0:
		return tr.T("gfx_dither_none")
	case 1:
		return tr.T("gfx_dither_fs")
	case 2:
		return tr.T("gfx_dither_bayer2")
	case 3:
		return tr.T("gfx_dither_bayer4")
	}
	return tr.T("gfx_dither_bayer8")
}

func impFitLabel(tr interface{ T(string) string }, i int) string {
	switch i {
	case 0:
		return tr.T("gfx_fit_contain")
	case 1:
		return tr.T("gfx_fit_cover")
	}
	return tr.T("gfx_fit_stretch")
}

// importRating is the plain word for a mean colour distance:
// the distance runs from 0 (identical) to about 441 (black against white);
// under 20 a picture looks the same, over 60 it is far from the original.
func (s *state) importRating(err float64) string {
	switch {
	case err < 20:
		return s.tr.T("gfx_import_rate_good")
	case err < 60:
		return s.tr.T("gfx_import_rate_fair")
	}
	return s.tr.T("gfx_import_rate_poor")
}
