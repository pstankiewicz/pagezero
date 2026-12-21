package gfxed

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/fsutil"
	"pagezero/internal/gfx"
	"pagezero/internal/gfx/gfxfile"
)

// Kind is the type of asset an editor works on.
type Kind int

// The asset kinds.
const (
	KindCharset Kind = iota
	KindScreen
	KindSprites
	KindBitmap
	KindTiles // a CharPad tile/map project
	KindFLI   // FLI, AFLI or IFLI
	KindNUFLI // NUFLI
)

// Format is a file format.
type Format int

// The file formats the editors open and save. FormatNone is an asset that
// has no file (new, or inside the source code).
const (
	FormatNone Format = iota
	FormatBin
	Format64C
	FormatKoala
	FormatArt
	FormatOCP
	FormatPetmate
	FormatSPD
	FormatCTM   // CharPad tile/map project
	FormatFLI   // the formats of gfxfile.FLIFormat, told apart by FileInfo.FLI
	FormatNUFLI // .nuf
)

// FormatOfPath returns the format a file name says, or FormatNone.
func FormatOfPath(path string) Format {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".bin":
		return FormatBin
	case ".64c":
		return Format64C
	case ".koa", ".kla", ".koala":
		return FormatKoala
	case ".art", ".hpi":
		return FormatArt
	case ".ocp":
		return FormatOCP
	case ".petmate":
		return FormatPetmate
	case ".spd":
		return FormatSPD
	case ".ctm":
		return FormatCTM
	case ".fli", ".bml", ".fd2", ".afl", ".gun", ".ifl", ".fun", ".fp2", ".hfc", ".hfd":
		return FormatFLI
	case ".nuf", ".nup":
		return FormatNUFLI
	}
	return FormatNone
}

// IsGraphicsFile reports whether the path has an extension the editors open.
func IsGraphicsFile(path string) bool { return FormatOfPath(path) != FormatNone }

// FileInfo is what an editor keeps of the file it was read from, so that the
// file can be written back in the same format.
type FileInfo struct {
	Path   string
	Format Format
	Load   uint16 // load address of .64c, Koala, Art Studio and OCP files
	// BinColour: a raw screen file had colour bytes after the screen codes.
	BinColour bool
	// BinChars is the number of characters of a raw charset file shorter than
	// 256 (0 for a whole set); only these are written back.
	BinChars int
	// BinSprites63: a raw sprite file held blocks of 63 bytes; they are
	// written back so, not as blocks of 64.
	BinSprites63 bool
	// PetmateRaw is the JSON of the project as read; a save changes only the
	// fields the editor models and keeps the rest.
	PetmateRaw []byte
	// Petmate keeps the screens of the project; Screen is the one edited.
	Petmate []gfxfile.PetmateScreen
	Screen  int
	Name    string // Petmate: name of the edited screen
	// FLI is the format of an FLI file (Format FormatFLI).
	FLI gfxfile.FLIFormat
}

// Choice is one way to read an ambiguous file.
type Choice struct {
	ID    string // message ID of the label
	Kind  Kind
	Multi bool
	Mode  gfx.TextMode
}

// AmbiguousError is returned by Open when a raw file can be read in several
// ways; the caller asks the user and opens it again with the choice.
type AmbiguousError struct {
	Path    string
	Choices []Choice
}

func (e *AmbiguousError) Error() string {
	return fmt.Sprintf("%s: the kind of graphics is not clear", e.Path)
}

// NotGraphicsError is the refusal of a file whose name is not one of a
// graphics format.
type NotGraphicsError struct{ Name string }

func (e *NotGraphicsError) Error() string { return e.Name + ": not a graphics file" }

// NotFLIError is the refusal of a file that is not one of the FLI formats.
type NotFLIError struct{ Name string }

func (e *NotFLIError) Error() string {
	return e.Name + ": not a file of an FLI editor this program reads"
}

// BinSizeError is the refusal of a raw file whose size fits no kind of
// graphics.
type BinSizeError struct {
	Name string
	Size int
}

func (e *BinSizeError) Error() string {
	return fmt.Sprintf("%s: %d bytes are not a charset, screen, sprites or bitmap", e.Name, e.Size)
}

// Choices lists the ways a raw .bin file of size bytes can be read.
func Choices(size int) []Choice {
	var cs []Choice
	// A short charset is offered when the size is not also one of sprites
	// (a multiple of 63 or 64 bytes): those open as sprites, as before.
	if size == gfx.CharsetBytes || (size > 0 && size < gfx.CharsetBytes && size%8 == 0 && size%gfx.SpriteBlock != 0 && size%gfx.SpriteBytes != 0) {
		cs = append(cs,
			Choice{ID: "gfx_choice_charset", Kind: KindCharset},
			Choice{ID: "gfx_choice_charset_mc", Kind: KindCharset, Multi: true})
	}
	if size == gfx.Cells || size == 2*gfx.Cells {
		cs = append(cs,
			Choice{ID: "gfx_choice_screen", Kind: KindScreen, Mode: gfx.TextStandard},
			Choice{ID: "gfx_choice_screen_mc", Kind: KindScreen, Mode: gfx.TextMulticolour},
			Choice{ID: "gfx_choice_screen_ecm", Kind: KindScreen, Mode: gfx.TextECM})
	}
	if size > 0 && size <= gfx.MaxSprites*gfx.SpriteBlock && (size%gfx.SpriteBlock == 0 || size%gfx.SpriteBytes == 0) {
		cs = append(cs, Choice{ID: "gfx_choice_sprites", Kind: KindSprites})
	}
	switch size {
	case gfx.BitmapBytes + gfx.Cells:
		cs = append(cs, Choice{ID: "gfx_choice_bitmap", Kind: KindBitmap})
	case gfx.BitmapBytes + 2*gfx.Cells:
		cs = append(cs, Choice{ID: "gfx_choice_bitmap_mc", Kind: KindBitmap, Multi: true})
	}
	return cs
}

// readLimited reads a whole file, refusing one larger than the readers take.
func readLimited(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	if st.Size() > gfxfile.MaxInput {
		return nil, fmt.Errorf("%s is larger than %d MiB", path, gfxfile.MaxInput>>20)
	}
	return io.ReadAll(io.LimitReader(f, gfxfile.MaxInput+1))
}

// Open reads a graphics file into an editor. A raw .bin file whose kind is
// not clear from its size gives an *AmbiguousError unless choice is given.
func Open(tr Translator, path string, choice *Choice) (*Editor, error) {
	data, err := readLimited(path)
	if err != nil {
		return nil, err
	}
	ed, err := FromBytes(tr, path, data, choice)
	if err != nil {
		return nil, err
	}
	return ed, nil
}

// FromBytes is Open for the contents of a file already read.
func FromBytes(tr Translator, path string, data []byte, choice *Choice) (*Editor, error) {
	fi := FileInfo{Path: path, Format: FormatOfPath(path)}
	var model any
	var err error
	switch fi.Format {
	case FormatNone:
		return nil, &NotGraphicsError{Name: filepath.Base(path)}
	case FormatBin:
		model, err = readBin(&fi, data, choice)
	case Format64C:
		var load uint16
		model, load, err = readCharset64C(data)
		fi.Load = load
	case FormatKoala:
		var m *gfx.Bitmap
		m, fi.Load, err = gfxfile.ReadKoala(data)
		model = m
	case FormatArt:
		var m *gfx.Bitmap
		m, fi.Load, err = gfxfile.ReadArtStudio(data)
		model = m
	case FormatOCP:
		var m *gfx.Bitmap
		m, fi.Load, err = gfxfile.ReadOCP(data)
		model = m
	case FormatSPD:
		model, err = gfxfile.ReadSPD(data)
	case FormatCTM:
		model, err = gfxfile.ReadCTM(data)
	case FormatNUFLI:
		model, err = gfxfile.ReadNUFLI(data)
	case FormatFLI:
		fl, ok := gfxfile.DetectFLI(path, data)
		if !ok {
			return nil, &NotFLIError{Name: filepath.Base(path)}
		}
		fi.FLI = fl
		model, err = gfxfile.ReadFLIFile(data, fl)
	case FormatPetmate:
		var screens []gfxfile.PetmateScreen
		screens, err = gfxfile.ReadPetmate(data)
		if err == nil {
			fi.Petmate = screens
			fi.PetmateRaw = data
			model, err = petmateScreen(&fi, 0)
		}
	}
	if err != nil {
		return nil, err
	}
	ed, err := NewEditor(tr, model)
	if err != nil {
		return nil, err
	}
	ed.File = fi
	ed.Name = filepath.Base(path)
	ed.MarkSaved()
	return ed, nil
}

func readCharset64C(data []byte) (any, uint16, error) {
	cs, load, err := gfxfile.Read64C(data, false)
	return cs, load, err
}

func petmateScreen(fi *FileInfo, i int) (any, error) {
	if i < 0 || i >= len(fi.Petmate) {
		return nil, errors.New("the Petmate project has no such screen")
	}
	fi.Screen = i
	ts, err := fi.Petmate[i].ToTextScreen()
	if err != nil {
		return nil, err
	}
	fi.Name = fi.Petmate[i].Name
	return ts, nil
}

func readBin(fi *FileInfo, data []byte, choice *Choice) (any, error) {
	cs := Choices(len(data))
	if choice == nil {
		switch len(cs) {
		case 0:
			return nil, &BinSizeError{Name: filepath.Base(fi.Path), Size: len(data)}
		case 1:
			choice = &cs[0]
		default:
			return nil, &AmbiguousError{Path: fi.Path, Choices: cs}
		}
	}
	return BuildBin(fi, data, *choice)
}

// BuildBin reads the raw bytes of a .bin file as the chosen kind.
func BuildBin(fi *FileInfo, data []byte, c Choice) (any, error) {
	switch c.Kind {
	case KindCharset:
		fi.BinChars = 0
		if len(data) < gfx.CharsetBytes {
			fi.BinChars = len(data) / 8
		}
		return gfxfile.ReadCharsetBin(data, c.Multi)
	case KindScreen:
		fi.BinColour = len(data) == 2*gfx.Cells
		return gfxfile.ReadScreenBin(data, c.Mode)
	case KindSprites:
		fi.BinSprites63 = gfxfile.IsSprites63(len(data))
		return gfxfile.ReadSpritesBin(data)
	case KindBitmap:
		return gfxfile.ReadBitmapBin(data, c.Multi)
	}
	return nil, errors.New("unknown kind")
}

// Encode returns the file contents of the asset in the format of path (or
// its own format when path is empty).
func (e *Editor) Encode(path string) ([]byte, Format, error) {
	f := e.File.Format
	if path != "" {
		f = FormatOfPath(path)
	}
	load := e.File.Load
	switch f {
	case FormatBin:
		switch m := e.model().(type) {
		case *gfx.Charset:
			b := gfxfile.WriteCharsetBin(m)
			if n := e.File.BinChars; n > 0 && e.File.Format == FormatBin && n*8 < len(b) {
				b = b[:n*8]
			}
			return b, f, nil
		case *gfx.TextScreen:
			return gfxfile.WriteScreenBin(m, e.File.BinColour || e.File.Format != FormatBin), f, nil
		case *gfx.SpriteSet:
			if e.File.BinSprites63 && e.File.Format == FormatBin {
				return gfxfile.WriteSpritesBin63(m), f, nil
			}
			return gfxfile.WriteSpritesBin(m), f, nil
		case *gfx.Bitmap:
			return gfxfile.WriteBitmapBin(m), f, nil
		}
	case Format64C:
		if m, ok := e.model().(*gfx.Charset); ok {
			if load == 0 && e.File.Format != Format64C {
				load = 0x3800
			}
			return gfxfile.Write64C(m, load), f, nil
		}
	case FormatKoala:
		if m, ok := e.model().(*gfx.Bitmap); ok && m.Multi() {
			b, err := gfxfile.WriteKoala(m, orDefault(load, e.File.Format == FormatKoala, gfxfile.KoalaLoadAddr))
			return b, f, err
		}
	case FormatArt:
		if m, ok := e.model().(*gfx.Bitmap); ok && !m.Multi() {
			b, err := gfxfile.WriteArtStudio(m, orDefault(load, e.File.Format == FormatArt, gfxfile.ArtLoadAddr))
			return b, f, err
		}
	case FormatOCP:
		if m, ok := e.model().(*gfx.Bitmap); ok && m.Multi() {
			b, err := gfxfile.WriteOCP(m, orDefault(load, e.File.Format == FormatOCP, gfxfile.OCPLoadAddr))
			return b, f, err
		}
	case FormatSPD:
		if m, ok := e.model().(*gfx.SpriteSet); ok {
			b, err := gfxfile.WriteSPD(m)
			return b, f, err
		}
	case FormatCTM:
		if m, ok := e.model().(*gfx.TileMap); ok {
			b, err := gfxfile.WriteCTM(m)
			return b, f, err
		}
	case FormatNUFLI:
		if m, ok := e.model().(*gfx.NUFLI); ok {
			return gfxfile.WriteNUFLI(m), f, nil
		}
	case FormatFLI:
		if m, ok := e.model().(*gfx.FLI); ok {
			ff, err := e.fliFormatFor(m, path)
			if err != nil {
				return nil, f, err
			}
			b, err := gfxfile.WriteFLIFile(m, ff)
			return b, f, err
		}
	case FormatPetmate:
		if m, ok := e.model().(*gfx.TextScreen); ok {
			screens := append([]gfxfile.PetmateScreen(nil), e.File.Petmate...)
			name := e.File.Name
			if name == "" {
				name = "screen"
			}
			ps := gfxfile.PetmateFromText(m, name, "upper")
			if e.File.Screen < len(screens) {
				ps.Charset = screens[e.File.Screen].Charset
				screens[e.File.Screen] = ps
			} else {
				screens = append(screens, ps)
			}
			var b []byte
			var err error
			if e.File.Format == FormatPetmate && e.File.PetmateRaw != nil {
				b, err = gfxfile.WritePetmateInto(e.File.PetmateRaw, screens)
			} else {
				b, err = gfxfile.WritePetmate(screens)
			}
			return b, f, err
		}
	}
	return nil, f, errors.New("this kind of graphics cannot be saved in that format")
}

// orDefault returns load when the file had its own address, else def.
func orDefault(load uint16, had bool, def uint16) uint16 {
	if had {
		return load
	}
	return def
}

// SavePath writes the asset to path (the file it was read from when path is
// empty) atomically and remembers the file.
func (e *Editor) SavePath(path string) error {
	if path == "" {
		path = e.File.Path
	}
	if path == "" {
		return errors.New("no file name")
	}
	b, f, err := e.Encode(path)
	if err != nil {
		return err
	}
	if err := WriteFileAtomic(path, b); err != nil {
		return err
	}
	if f == FormatFLI {
		if m, ok := e.model().(*gfx.FLI); ok {
			ff, err := e.fliFormatFor(m, path)
			if err == nil {
				e.File.FLI = ff
			}
		}
	}
	if e.File.Format == FormatNone || path != e.File.Path {
		e.File.Format = f
	}
	e.File.Path = path
	e.Name = filepath.Base(path)
	e.MarkSaved()
	return nil
}

// WriteFileAtomic writes a file through a temporary file in the same folder
// and a rename, so a failed write never leaves a truncated file; the file
// keeps its permissions. A symbolic link at path is followed: the link stays
// and its target is replaced.
func WriteFileAtomic(path string, data []byte) error {
	return fsutil.WriteAtomic(path, 0o644, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

// fliFormatFor picks the FLI file format to save m in: the one it came from
// when the extension is the same kind of file, else the one the extension of
// path names (.fli is FLI Graph when the picture has a background per line).
func (e *Editor) fliFormatFor(m *gfx.FLI, path string) (gfxfile.FLIFormat, error) {
	if e.File.Format == FormatFLI && (path == "" || path == e.File.Path) {
		return e.File.FLI, nil
	}
	var f gfxfile.FLIFormat
	switch strings.ToLower(filepath.Ext(path)) {
	case ".fli":
		f = gfxfile.FLIDesigner
		if m.HasLineBackgrounds() {
			f = gfxfile.FLIGraph
		}
	case ".bml":
		f = gfxfile.FLIGraph
	case ".fd2":
		f = gfxfile.FLIDesignerShort
	case ".afl":
		f = gfxfile.AFLIEditor
	case ".gun", ".ifl":
		f = gfxfile.Gunpaint
	case ".hfc", ".hfd":
		f = gfxfile.HiresFLI
	case ".fun", ".fp2":
		f = gfxfile.Funpaint
	default:
		return 0, errors.New("not an FLI file name")
	}
	if f.Mode() != m.Mode() {
		return 0, fmt.Errorf("%s holds %v pictures, this one is %v", f, f.Mode(), m.Mode())
	}
	return f, nil
}
