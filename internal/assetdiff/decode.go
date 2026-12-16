// Package assetdiff compares two versions of a graphics or music file for
// the visual diff of the Git panel. It reads the files with the readers of
// the graphics editors (package gfxfile) and of the SID player (package
// sid), finds what changed and renders both versions with the renderers of
// the editors. It has no user interface: the window draws the pictures and
// the marks with its own theme.
//
// Everything is linear in the size of the files, and the sizes are capped:
// a file is at most gfxfile.MaxInput bytes, a picture at most MaxPixels
// pixels, and a list of marks at most MaxItems entries (the counts stay
// exact).
package assetdiff

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"pagezero/internal/gfx"
	"pagezero/internal/gfx/gfxfile"
	"pagezero/internal/sid"
)

// Limits.
const (
	// MaxPixels bounds the width and the height of a picture.
	MaxPixels = 1024
	// MaxItems bounds the changed items kept for stepping.
	MaxItems = 20000
)

// Kind is the type of asset.
type Kind uint8

// The kinds of asset the visual diff reads.
const (
	KindNone Kind = iota
	KindSprites
	KindCharset
	KindBitmap
	KindFLI
	KindNUFLI
	KindTiles  // a CharPad project
	KindScreen // a Petmate screen
	KindSID
)

// Reason says why a file is not shown visually.
type Reason uint8

// The reasons.
const (
	// ReasonUnsupported: the extension is not one of an asset PageZero reads.
	ReasonUnsupported Reason = iota + 1
	// ReasonAmbiguous: a raw .bin file that could be several kinds.
	ReasonAmbiguous
	// ReasonUnreadable: the reader refused the file.
	ReasonUnreadable
	// ReasonTooBig: the file is over the limit.
	ReasonTooBig
	// ReasonMixed: the two versions are not the same kind of asset.
	ReasonMixed
)

// Error is a file that cannot be shown visually. Side is "old" or "new".
type Error struct {
	Reason Reason
	Side   string
	Detail string // what the reader said, capped
}

func (e *Error) Error() string {
	return fmt.Sprintf("assetdiff: %s version: reason %d: %s", e.Side, e.Reason, e.Detail)
}

// ReasonOf returns the reason of an *Error, or 0.
func ReasonOf(err error) Reason {
	var e *Error
	if errors.As(err, &e) {
		return e.Reason
	}
	return 0
}

// Asset is a decoded file.
type Asset struct {
	Kind Kind
	// Model is the gfx model (*gfx.SpriteSet, *gfx.Charset, *gfx.Bitmap,
	// *gfx.FLI, *gfx.NUFLI, *gfx.TileMap or *gfx.TextScreen).
	Model any
	// Screens is the number of screens of a Petmate project (Model is the
	// first).
	Screens int
	// Petmate holds every screen of a Petmate project that is a 40x25 text
	// screen (nil for one that is not), for the comparison of all of them.
	Petmate []PetScreen
	SID     *sid.Tune
	// Size is the size of the file.
	Size int
}

// PetScreen is a screen of a Petmate project and the character set it uses.
type PetScreen struct {
	Screen *gfx.TextScreen
	Lower  bool
}

// KindOfPath says which kind of asset the extension names. A .bin file is
// told by its size in the same way the graphics editor does, and only when
// the size means one kind.
func KindOfPath(path string, size int) (Kind, Reason) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".spd":
		return KindSprites, 0
	case ".64c":
		return KindCharset, 0
	case ".koa", ".kla", ".koala", ".art", ".hpi", ".ocp":
		return KindBitmap, 0
	case ".petmate":
		return KindScreen, 0
	case ".ctm":
		return KindTiles, 0
	case ".fli", ".bml", ".fd2", ".afl", ".gun", ".ifl", ".fun", ".fp2", ".hfc", ".hfd":
		return KindFLI, 0
	case ".nuf", ".nup":
		return KindNUFLI, 0
	case ".sid":
		return KindSID, 0
	case ".bin":
		return rawKind(size)
	}
	return KindNone, ReasonUnsupported
}

// IsAssetPath reports whether the extension may be an asset the visual diff
// reads.
func IsAssetPath(path string) bool {
	if strings.EqualFold(filepath.Ext(path), ".bin") {
		return true
	}
	k, _ := KindOfPath(path, 0)
	return k != KindNone
}

// rawKind tells what a raw .bin file of size bytes is, when only one kind
// fits.
func rawKind(size int) (Kind, Reason) {
	var kinds []Kind
	if size == gfx.CharsetBytes || (size > 0 && size < gfx.CharsetBytes && size%8 == 0 && size%gfx.SpriteBlock != 0 && size%gfx.SpriteBytes != 0) {
		kinds = append(kinds, KindCharset)
	}
	if size > 0 && size <= gfx.MaxSprites*gfx.SpriteBlock && (size%gfx.SpriteBlock == 0 || size%gfx.SpriteBytes == 0) {
		kinds = append(kinds, KindSprites)
	}
	if size == gfx.BitmapBytes+gfx.Cells || size == gfx.BitmapBytes+2*gfx.Cells {
		kinds = append(kinds, KindBitmap)
	}
	if size == gfx.Cells || size == 2*gfx.Cells {
		return KindNone, ReasonAmbiguous // a text screen: three modes
	}
	switch len(kinds) {
	case 1:
		return kinds[0], 0
	case 0:
		return KindNone, ReasonUnsupported
	}
	return KindNone, ReasonAmbiguous
}

// Decode reads the contents of a file named path.
func Decode(path string, data []byte) (*Asset, error) {
	if len(data) > gfxfile.MaxInput {
		return nil, &Error{Reason: ReasonTooBig, Detail: fmt.Sprintf("%d bytes", len(data))}
	}
	k, why := KindOfPath(path, len(data))
	if k == KindNone {
		return nil, &Error{Reason: why}
	}
	a := &Asset{Kind: k, Size: len(data), Screens: 1}
	var err error
	switch k {
	case KindSprites:
		if strings.EqualFold(filepath.Ext(path), ".spd") {
			a.Model, err = gfxfile.ReadSPD(data)
		} else {
			a.Model, err = gfxfile.ReadSpritesBin(data)
		}
	case KindCharset:
		if strings.EqualFold(filepath.Ext(path), ".64c") {
			a.Model, _, err = gfxfile.Read64C(data, false)
		} else {
			a.Model, err = gfxfile.ReadCharsetBin(data, false)
		}
	case KindBitmap:
		switch strings.ToLower(filepath.Ext(path)) {
		case ".koa", ".kla", ".koala":
			a.Model, _, err = gfxfile.ReadKoala(data)
		case ".art", ".hpi":
			a.Model, _, err = gfxfile.ReadArtStudio(data)
		case ".ocp":
			a.Model, _, err = gfxfile.ReadOCP(data)
		default:
			a.Model, err = gfxfile.ReadBitmapBin(data, len(data) == gfx.BitmapBytes+2*gfx.Cells)
		}
	case KindFLI:
		f, ok := gfxfile.DetectFLI(path, data)
		if !ok {
			return nil, &Error{Reason: ReasonUnreadable, Detail: "not a file of an FLI editor"}
		}
		a.Model, err = gfxfile.ReadFLIFile(data, f)
	case KindNUFLI:
		a.Model, err = gfxfile.ReadNUFLI(data)
	case KindTiles:
		a.Model, err = gfxfile.ReadCTM(data)
	case KindScreen:
		var screens []gfxfile.PetmateScreen
		screens, err = gfxfile.ReadPetmate(data)
		if err == nil {
			if len(screens) == 0 {
				err = errors.New("no screen in the project")
				break
			}
			a.Screens = len(screens)
			a.Model, err = screens[0].ToTextScreen()
			for _, ps := range screens {
				t, e := ps.ToTextScreen()
				if e != nil {
					t = nil
				}
				a.Petmate = append(a.Petmate, PetScreen{Screen: t, Lower: ps.Charset == "lower"})
			}
		}
	case KindSID:
		a.SID, err = sid.Parse(data)
	}
	if err != nil {
		return nil, &Error{Reason: ReasonUnreadable, Detail: capText(err.Error())}
	}
	return a, nil
}

// capText keeps a reader's message short and on one line.
func capText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 160 {
		s = strings.ToValidUTF8(s[:160], "") + "..."
	}
	return s
}
