package assetdiff

import (
	"bytes"
	"image"
	"image/color"

	"pagezero/internal/c64/petscii"
	"pagezero/internal/c64/pixfont"
	"pagezero/internal/c64/screen"
	"pagezero/internal/gfx"
	"pagezero/internal/gfx/gfxfile"
)

// ItemKind is what a changed Item is.
type ItemKind uint8

// The items a change list holds. A and B of an Item are numbers for the
// message: a character code, a sprite or tile index, or the column and row
// of a cell.
const (
	ItemChar    ItemKind = iota + 1 // A: the character code
	ItemSprite                      // A: the sprite index
	ItemCell                        // A, B: column and row of an 8x8 cell
	ItemTile                        // A: the tile index
	ItemMapCell                     // A, B: column and row of a map cell
	ItemScreen                      // A, B: column and row of a screen cell
	ItemColours                     // the colours or the mode of the whole asset
)

// Item is one changed thing, in the order the user steps through them.
type Item struct {
	Kind ItemKind
	A, B int
	// R is where it is in the pictures (the same place in both); empty for
	// an item that is not in the picture shown.
	R image.Rectangle
	// Colour says only colour RAM or screen RAM changed (a bitmap cell whose
	// pixels are the same).
	Colour bool
}

// Counts is how much changed. Exact, also when the list of items is capped.
type Counts struct {
	Chars       int // characters (a charset, or the characters of a tile project)
	Sprites     int
	Pixels      int // pixels of the changed sprites that differ
	Cells       int // 8x8 cells of a bitmap or an FLI picture
	ColourCells int // of Cells: the ones where only colour RAM or screen RAM changed
	Tiles       int
	MapCells    int
	ScreenCells int
	// Colours says the colours, the border or the mode changed.
	Colours bool
	// Bytes is the number of bytes of the program of a SID file that differ
	// (when it has the same size).
	Bytes int
}

// Total is the number of changed things counted by the fields that count.
func (c Counts) Total() int {
	return c.Chars + c.Sprites + c.Cells + c.Tiles + c.MapCells + c.ScreenCells + c.Bytes
}

// Note is something to tell about a result.
type Note uint8

// The notes.
const (
	NoteNone Note = iota
	// NoteScreens: a Petmate project with several screens; ChangedScreens
	// names the ones that differ and the pictures show screen Shown.
	NoteScreens
	// NoteCropped: a big map; the pictures show its top left part.
	NoteCropped
)

// Result is the comparison of two versions of a file.
type Result struct {
	Kind Kind
	// Added: there is no old version; Removed: there is no new version.
	Added, Removed bool
	// Old and New are the pictures (nil for a missing version, and for SID).
	Old, New *image.NRGBA
	// Size is the size of the picture of the changes view: the larger of the
	// two.
	Size image.Point
	// Mask has alpha 255 on the pixels that changed (sprites only).
	Mask   *image.Alpha
	Items  []Item
	Counts Counts
	Note   Note
	// Screens is the number of screens of a Petmate project.
	Screens int
	// ChangedScreens are the screens (counted from 0) of a Petmate project
	// that differ; Shown is the one the pictures show.
	ChangedScreens []int
	Shown          int
	SID            *SIDDiff
	// Same says nothing differs in what the window shows.
	Same bool
}

// Bytes is the memory the pictures of the result hold.
func (r *Result) Bytes() int {
	n := 0
	for _, im := range []*image.NRGBA{r.Old, r.New} {
		if im != nil {
			n += len(im.Pix)
		}
	}
	if r.Mask != nil {
		n += len(r.Mask.Pix)
	}
	return n + len(r.Items)*48
}

// Compare compares two versions; either may be nil (a file that was added or
// deleted), not both.
func Compare(old, cur *Asset) (*Result, error) {
	switch {
	case old == nil && cur == nil:
		return nil, &Error{Reason: ReasonUnsupported}
	case old != nil && cur != nil && old.Kind != cur.Kind:
		return nil, &Error{Reason: ReasonMixed, Side: "new"}
	}
	ref := cur
	if ref == nil {
		ref = old
	}
	r := &Result{Kind: ref.Kind, Added: old == nil, Removed: cur == nil, Screens: ref.Screens}
	if old != nil && cur != nil && old.Screens != cur.Screens {
		r.Screens = max(old.Screens, cur.Screens)
	}
	var err error
	switch ref.Kind {
	case KindSprites:
		err = compareSprites(r, old, cur)
	case KindCharset:
		err = compareCharset(r, old, cur)
	case KindBitmap:
		err = compareBitmap(r, old, cur)
	case KindFLI, KindNUFLI:
		err = comparePixels(r, old, cur)
	case KindTiles:
		err = compareTiles(r, old, cur)
	case KindScreen:
		err = compareScreens(r, old, cur)
	case KindSID:
		compareSID(r, old, cur)
	}
	if err != nil {
		return nil, err
	}
	r.Same = !r.Added && !r.Removed && r.Counts == (Counts{}) && len(r.Items) == 0 && (r.SID == nil || !r.SID.Changed())
	return r, nil
}

var pal = screen.Pepto

func (r *Result) add(it Item) {
	if len(r.Items) < MaxItems {
		r.Items = append(r.Items, it)
	}
}

func mixed() error { return &Error{Reason: ReasonMixed, Side: "new"} }

// image helpers

func newImage(w, h int) *image.NRGBA { return image.NewNRGBA(image.Rect(0, 0, w, h)) }

// put draws a block of colour indexes (negative: transparent).
func putPix(img *image.NRGBA, ox, oy, w, h int, at func(i int) int) {
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if c := at(y*w + x); c >= 0 && c < 16 {
				img.SetNRGBA(ox+x, oy+y, color.NRGBA(pal[c]))
			}
		}
	}
}

func union(a, b *image.NRGBA) image.Point {
	var p image.Point
	for _, im := range []*image.NRGBA{a, b} {
		if im != nil {
			p.X, p.Y = max(p.X, im.Rect.Dx()), max(p.Y, im.Rect.Dy())
		}
	}
	return p
}

// ---- sprites ----

const sheetCols = 8

func spriteSet(a *Asset) *gfx.SpriteSet {
	if a == nil {
		return nil
	}
	s, _ := a.Model.(*gfx.SpriteSet)
	return s
}

// spriteSheet draws the sprites in rows of eight; the sheet has room for n.
func spriteSheet(s *gfx.SpriteSet, n int) *image.NRGBA {
	rows := (n + sheetCols - 1) / sheetCols
	img := newImage(sheetCols*gfx.SpriteW, max(rows, 1)*gfx.SpriteH)
	for i := 0; i < s.Len(); i++ {
		pix := s.Sprite(i).Render()
		putPix(img, (i%sheetCols)*gfx.SpriteW, (i/sheetCols)*gfx.SpriteH, gfx.SpriteW, gfx.SpriteH, func(k int) int { return int(pix[k]) })
	}
	return img
}

func spriteSame(a, b *gfx.Sprite) bool {
	return bytes.Equal(a.Bytes(), b.Bytes()) && a.Multi() == b.Multi() && a.ExpandX() == b.ExpandX() &&
		a.ExpandY() == b.ExpandY() && a.Colour() == b.Colour() && a.IsOverlay() == b.IsOverlay()
}

func compareSprites(r *Result, old, cur *Asset) error {
	so, sn := spriteSet(old), spriteSet(cur)
	n := max(lenOf(so), lenOf(sn))
	if so != nil {
		r.Old = spriteSheet(so, n)
	}
	if sn != nil {
		r.New = spriteSheet(sn, n)
	}
	r.Size = union(r.Old, r.New)
	if so == nil || sn == nil {
		return nil
	}
	r.Mask = image.NewAlpha(image.Rect(0, 0, r.Size.X, r.Size.Y))
	for i := 0; i < n; i++ {
		ox, oy := (i%sheetCols)*gfx.SpriteW, (i/sheetCols)*gfx.SpriteH
		var po, pn []int8
		if i < so.Len() {
			po = so.Sprite(i).Render()
		}
		if i < sn.Len() {
			pn = sn.Sprite(i).Render()
		}
		diff := po == nil || pn == nil || !spriteSame(so.Sprite(i), sn.Sprite(i))
		px := 0
		for k := 0; k < gfx.SpriteW*gfx.SpriteH; k++ {
			a, b := int8(-1), int8(-1)
			if po != nil {
				a = po[k]
			}
			if pn != nil {
				b = pn[k]
			}
			if a != b {
				r.Mask.SetAlpha(ox+k%gfx.SpriteW, oy+k/gfx.SpriteW, color.Alpha{A: 255})
				px++
			}
		}
		if !diff && px == 0 {
			continue
		}
		r.Counts.Sprites++
		r.Counts.Pixels += px
		r.add(Item{Kind: ItemSprite, A: i, R: image.Rect(ox, oy, ox+gfx.SpriteW, oy+gfx.SpriteH)})
	}
	if spriteColours(so) != spriteColours(sn) {
		r.Counts.Colours = true
		r.add(Item{Kind: ItemColours})
	}
	return nil
}

func spriteColours(s *gfx.SpriteSet) [3]uint8 {
	bg, mc1, mc2 := s.Colours()
	return [3]uint8{bg, mc1, mc2}
}

func lenOf(s *gfx.SpriteSet) int {
	if s == nil {
		return 0
	}
	return s.Len()
}

// ---- charsets ----

func charset(a *Asset) *gfx.Charset {
	if a == nil {
		return nil
	}
	c, _ := a.Model.(*gfx.Charset)
	return c
}

func compareCharset(r *Result, old, cur *Asset) error {
	co, cn := charset(old), charset(cur)
	if co != nil {
		r.Old, _ = gfxfile.Image(co, gfxfile.PNGOptions{})
	}
	if cn != nil {
		r.New, _ = gfxfile.Image(cn, gfxfile.PNGOptions{})
	}
	r.Size = union(r.Old, r.New)
	if co == nil || cn == nil {
		return nil
	}
	for i := 0; i < 256; i++ {
		if co.Glyph(i) != cn.Glyph(i) {
			r.Counts.Chars++
			x, y := (i%16)*8, (i/16)*8
			r.add(Item{Kind: ItemChar, A: i, R: image.Rect(x, y, x+8, y+8)})
		}
	}
	if co.Multi() != cn.Multi() || !sameColours(co, cn) {
		r.Counts.Colours = true
		r.add(Item{Kind: ItemColours})
	}
	return nil
}

func sameColours(a, b *gfx.Charset) bool {
	a1, a2, a3, a4 := a.Colours()
	b1, b2, b3, b4 := b.Colours()
	return a1 == b1 && a2 == b2 && a3 == b3 && a4 == b4
}

// ---- bitmaps ----

func bitmap(a *Asset) *gfx.Bitmap {
	if a == nil {
		return nil
	}
	b, _ := a.Model.(*gfx.Bitmap)
	return b
}

func compareBitmap(r *Result, old, cur *Asset) error {
	bo, bn := bitmap(old), bitmap(cur)
	if bo != nil {
		r.Old, _ = gfxfile.Image(bo, gfxfile.PNGOptions{})
	}
	if bn != nil {
		r.New, _ = gfxfile.Image(bn, gfxfile.PNGOptions{})
	}
	r.Size = union(r.Old, r.New)
	if bo == nil || bn == nil {
		return nil
	}
	if bo.Multi() != bn.Multi() {
		return mixed()
	}
	do, dn := bo.Bytes(gfx.PartData), bn.Bytes(gfx.PartData)
	so, sn := bo.Bytes(gfx.PartScreen), bn.Bytes(gfx.PartScreen)
	co, cn := bo.Bytes(gfx.PartColour), bn.Bytes(gfx.PartColour)
	for cell := 0; cell < gfx.Cells; cell++ {
		data := !bytes.Equal(at8(do, cell), at8(dn, cell))
		col := at1(so, cell) != at1(sn, cell) || (bo.Multi() && at1(co, cell)&15 != at1(cn, cell)&15)
		if !data && !col {
			continue
		}
		r.Counts.Cells++
		if !data {
			r.Counts.ColourCells++
		}
		cx, cy := cell%gfx.Cols, cell/gfx.Cols
		r.add(Item{Kind: ItemCell, A: cx, B: cy, R: image.Rect(cx*8, cy*8, cx*8+8, cy*8+8), Colour: !data})
	}
	if bo.Border() != bn.Border() || bo.Background() != bn.Background() {
		r.Counts.Colours = true
		r.add(Item{Kind: ItemColours})
	}
	return nil
}

func at8(b []byte, cell int) []byte {
	if cell*8+8 > len(b) {
		return nil
	}
	return b[cell*8 : cell*8+8]
}

func at1(b []byte, i int) byte {
	if i >= len(b) {
		return 0
	}
	return b[i]
}

// ---- FLI and NUFLI: compared by what they show ----

// frames renders every frame of the picture as colour indexes (320x200).
func frames(a *Asset) [][]uint8 {
	switch m := a.Model.(type) {
	case *gfx.FLI:
		out := make([][]uint8, m.Frames())
		for i := range out {
			out[i] = m.Render(i)
		}
		return out
	case *gfx.NUFLI:
		return [][]uint8{m.Render()}
	}
	return nil
}

func comparePixels(r *Result, old, cur *Asset) error {
	for _, v := range []struct {
		a   *Asset
		dst **image.NRGBA
	}{{old, &r.Old}, {cur, &r.New}} {
		if v.a != nil {
			*v.dst, _ = gfxfile.Image(v.a.Model, gfxfile.PNGOptions{})
		}
	}
	r.Size = union(r.Old, r.New)
	if old == nil || cur == nil {
		return nil
	}
	fo, fn := frames(old), frames(cur)
	if len(fo) != len(fn) {
		return mixed()
	}
	for cy := 0; cy < 25; cy++ {
		for cx := 0; cx < 40; cx++ {
			if cellDiffers(fo, fn, cx, cy) {
				r.Counts.Cells++
				r.add(Item{Kind: ItemCell, A: cx, B: cy, R: image.Rect(cx*8, cy*8, cx*8+8, cy*8+8)})
			}
		}
	}
	return nil
}

func cellDiffers(a, b [][]uint8, cx, cy int) bool {
	for f := range a {
		if len(a[f]) < 320*200 || len(b[f]) < 320*200 {
			return false
		}
		for y := cy * 8; y < cy*8+8; y++ {
			if !bytes.Equal(a[f][y*320+cx*8:y*320+cx*8+8], b[f][y*320+cx*8:y*320+cx*8+8]) {
				return true
			}
		}
	}
	return false
}

// ---- tile and map projects ----

func tilemap(a *Asset) *gfx.TileMap {
	if a == nil {
		return nil
	}
	t, _ := a.Model.(*gfx.TileMap)
	return t
}

// tileGeom is the size in pixels of a map cell.
func tileGeom(t *gfx.TileMap) (cw, ch int) {
	if t.TileSystem() {
		tw, th := t.TileSize()
		return 8 * max(tw, 1), 8 * max(th, 1)
	}
	return 8, 8
}

// mapPicture draws the top left part of the map that fits in MaxPixels.
func mapPicture(t *gfx.TileMap) (img *image.NRGBA, cropped bool) {
	mw, mh := t.MapSize()
	cw, ch := tileGeom(t)
	w, h := min(mw, MaxPixels/cw), min(mh, MaxPixels/ch)
	cropped = w < mw || h < mh
	if w <= 0 || h <= 0 {
		return newImage(8, 8), cropped
	}
	pix, pw, ph := t.RenderMap(0, 0, w, h)
	img = newImage(max(pw, 1), max(ph, 1))
	putPix(img, 0, 0, pw, ph, func(i int) int { return int(pix[i]) })
	return img, cropped
}

func compareTiles(r *Result, old, cur *Asset) error {
	to, tn := tilemap(old), tilemap(cur)
	var c1, c2 bool
	if to != nil {
		r.Old, c1 = mapPicture(to)
	}
	if tn != nil {
		r.New, c2 = mapPicture(tn)
	}
	if c1 || c2 {
		r.Note = NoteCropped
	}
	r.Size = union(r.Old, r.New)
	if to == nil || tn == nil {
		return nil
	}
	// Characters.
	for i := 0; i < max(to.Chars(), tn.Chars()); i++ {
		if i >= to.Chars() || i >= tn.Chars() || to.Glyph(i) != tn.Glyph(i) || to.CharAttr(i) != tn.CharAttr(i) {
			r.Counts.Chars++
			r.add(Item{Kind: ItemChar, A: i})
		}
	}
	// Tiles.
	if to.TileSystem() || tn.TileSystem() {
		tw, th := tn.TileSize()
		if !tn.TileSystem() {
			tw, th = to.TileSize()
		}
		for i := 0; i < max(to.Tiles(), tn.Tiles()); i++ {
			if tileDiffers(to, tn, i, tw, th) {
				r.Counts.Tiles++
				r.add(Item{Kind: ItemTile, A: i})
			}
		}
	}
	// Map cells.
	ow, oh := to.MapSize()
	nw, nh := tn.MapSize()
	cw, ch := tileGeom(tn)
	for y := 0; y < max(oh, nh); y++ {
		for x := 0; x < max(ow, nw); x++ {
			if to.MapCell(x, y) == tn.MapCell(x, y) {
				continue
			}
			r.Counts.MapCells++
			it := Item{Kind: ItemMapCell, A: x, B: y}
			if (x+1)*cw <= MaxPixels && (y+1)*ch <= MaxPixels {
				it.R = image.Rect(x*cw, y*ch, (x+1)*cw, (y+1)*ch)
			}
			r.add(it)
		}
	}
	if to.Mode() != tn.Mode() || to.Colours() != tn.Colours() {
		r.Counts.Colours = true
		r.add(Item{Kind: ItemColours})
	}
	return nil
}

func tileDiffers(a, b *gfx.TileMap, i, tw, th int) bool {
	if i >= a.Tiles() || i >= b.Tiles() {
		return true
	}
	for y := 0; y < th; y++ {
		for x := 0; x < tw; x++ {
			if a.TileCell(i, x, y) != b.TileCell(i, x, y) {
				return true
			}
		}
	}
	return false
}

// ---- text screens (Petmate) ----

func petScreens(a *Asset) []PetScreen {
	if a == nil {
		return nil
	}
	return a.Petmate
}

// screenPicture draws a screen with the built-in pixel font of the editor
// (no ROM data): every cell in its colour on the background.
func screenPicture(ps PetScreen) *image.NRGBA {
	s := ps.Screen
	img := newImage(gfx.Cols*8, gfx.Rows*8)
	bg := s.Background(0)
	for cy := 0; cy < gfx.Rows; cy++ {
		for cx := 0; cx < gfx.Cols; cx++ {
			c, _ := s.Cell(cx, cy)
			r, rev := petscii.ScreenCode(c.Code, ps.Lower)
			g, ok := pixfont.Glyph(r)
			if !ok {
				g = pixfont.Bitmap{}
			}
			if rev {
				g = g.Reverse()
			}
			putPix(img, cx*8, cy*8, 8, 8, func(i int) int {
				if g[i/8]>>(7-i%8)&1 == 1 {
					return int(c.Colour)
				}
				return int(bg)
			})
		}
	}
	return img
}

func compareScreens(r *Result, old, cur *Asset) error {
	po, pn := petScreens(old), petScreens(cur)
	n := max(len(po), len(pn))
	at := func(p []PetScreen, i int) *gfx.TextScreen {
		if i < len(p) {
			return p[i].Screen
		}
		return nil
	}
	r.Shown = -1
	for i := 0; i < n && old != nil && cur != nil; i++ {
		a, b := at(po, i), at(pn, i)
		if a == nil || b == nil {
			if (a == nil) != (b == nil) {
				r.ChangedScreens = append(r.ChangedScreens, i)
			}
			continue
		}
		var items []Item
		cells := 0
		for cy := 0; cy < gfx.Rows; cy++ {
			for cx := 0; cx < gfx.Cols; cx++ {
				x, _ := a.Cell(cx, cy)
				y, _ := b.Cell(cx, cy)
				if x != y {
					cells++
					items = append(items, Item{Kind: ItemScreen, A: cx, B: cy, R: image.Rect(cx*8, cy*8, cx*8+8, cy*8+8)})
				}
			}
		}
		colours := a.Border() != b.Border() || a.Mode() != b.Mode()
		for k := 0; k < 4; k++ {
			colours = colours || a.Background(k) != b.Background(k)
		}
		if cells == 0 && !colours {
			continue
		}
		r.ChangedScreens = append(r.ChangedScreens, i)
		r.Counts.ScreenCells += cells
		if colours {
			r.Counts.Colours = true
		}
		if r.Shown < 0 {
			r.Shown = i
			for _, it := range items {
				r.add(it)
			}
			if colours {
				r.add(Item{Kind: ItemColours})
			}
		}
	}
	if r.Shown < 0 {
		r.Shown = 0
	}
	if n > 1 && len(r.ChangedScreens) > 0 {
		r.Note = NoteScreens
	}
	shown := func(p []PetScreen) *image.NRGBA {
		if r.Shown < len(p) && p[r.Shown].Screen != nil {
			return screenPicture(p[r.Shown])
		}
		return nil
	}
	if old != nil {
		r.Old = shown(po)
	}
	if cur != nil {
		r.New = shown(pn)
	}
	r.Size = union(r.Old, r.New)
	return nil
}
