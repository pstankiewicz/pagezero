package gfxfile

import (
	"encoding/json"
	"math"

	"pagezero/internal/gfx"
)

// PetmateScreen is one screen of a Petmate project.
type PetmateScreen struct {
	Name          string
	Width, Height int
	Background    uint8
	Border        uint8
	Charset       string // "upper" or "lower" (Petmate's names); other names are kept as read
	Chars         []byte // screen codes, row by row
	Colours       []byte // colours 0-15, row by row
}

const (
	maxPetmateScreens = 256
	maxPetmateCells   = 1 << 16
)

// ToTextScreen converts a 40x25 screen to a standard text screen.
func (p PetmateScreen) ToTextScreen() (*gfx.TextScreen, error) {
	if p.Width != gfx.Cols || p.Height != gfx.Rows {
		return nil, bad("Petmate", "screen is %dx%d, a text screen is 40x25", p.Width, p.Height)
	}
	return gfx.NewTextScreenFrom(gfx.TextStandard, p.Chars, p.Colours,
		[5]byte{p.Border, p.Background, 0, 0, 0})
}

// PetmateFromText makes a Petmate screen from a text screen.
func PetmateFromText(s *gfx.TextScreen, name, charset string) PetmateScreen {
	return PetmateScreen{Name: name, Width: gfx.Cols, Height: gfx.Rows,
		Background: s.Background(0), Border: s.Border(), Charset: charset,
		Chars: s.Bytes(gfx.PartScreen), Colours: s.Bytes(gfx.PartColour)}
}

type pmCell struct {
	Code  int `json:"code"`
	Color int `json:"color"`
}

type pmFrame struct {
	Width           int        `json:"width"`
	Height          int        `json:"height"`
	BackgroundColor int        `json:"backgroundColor"`
	BorderColor     int        `json:"borderColor"`
	Charset         string     `json:"charset"`
	Name            string     `json:"name"`
	Framebuf        [][]pmCell `json:"framebuf"`
}

type pmFile struct {
	Version   int       `json:"version"`
	Screens   []int     `json:"screens"`
	Framebufs []pmFrame `json:"framebufs"`
}

// WritePetmate writes a minimal Petmate project (version 2): screens with
// characters, colours, border, background and charset name. The structure
// (framebufs with rows of {code, color}) is written from memory of the
// Petmate format; no Petmate was available to check it against, and
// Petmate's other fields (custom fonts, border width) are not written.
func WritePetmate(screens []PetmateScreen) ([]byte, error) {
	f := pmFile{Version: 2}
	for i, s := range screens {
		if s.Width < 1 || s.Height < 1 || s.Width*s.Height > maxPetmateCells ||
			len(s.Chars) != s.Width*s.Height || len(s.Colours) != s.Width*s.Height ||
			s.Background > 15 || s.Border > 15 {
			return nil, bad("Petmate", "screen %d is not valid", i)
		}
		fr := pmFrame{Width: s.Width, Height: s.Height, BackgroundColor: int(s.Background),
			BorderColor: int(s.Border), Charset: s.Charset, Name: s.Name}
		for y := 0; y < s.Height; y++ {
			row := make([]pmCell, s.Width)
			for x := range row {
				row[x] = pmCell{Code: int(s.Chars[y*s.Width+x]), Color: int(s.Colours[y*s.Width+x] & 15)}
				if s.Colours[y*s.Width+x] > 15 {
					return nil, bad("Petmate", "colour above 15 in screen %d", i)
				}
			}
			fr.Framebuf = append(fr.Framebuf, row)
		}
		f.Screens = append(f.Screens, i)
		f.Framebufs = append(f.Framebufs, fr)
	}
	return json.MarshalIndent(f, "", "  ")
}

// WritePetmateInto writes screens into the raw JSON of the project they were
// read from: only the fields the editor models (size, colours, charset, name
// and framebuf of each screen) are replaced; every other field of the
// document and of each screen (custom fonts, border width, zoom, version and
// the like) is kept as it was. Screens beyond the ones in raw are added. A
// raw that is not a JSON object with a framebufs array is ignored and the
// minimal project is written (see WritePetmate).
func WritePetmateInto(raw []byte, screens []PetmateScreen) ([]byte, error) {
	fresh, err := WritePetmate(screens)
	if err != nil {
		return nil, err
	}
	var doc map[string]json.RawMessage
	var frames []json.RawMessage
	if json.Unmarshal(raw, &doc) != nil || doc == nil ||
		json.Unmarshal(doc["framebufs"], &frames) != nil {
		return fresh, nil
	}
	var nf pmFile
	if err := json.Unmarshal(fresh, &nf); err != nil {
		return nil, err
	}
	out := make([]json.RawMessage, 0, len(nf.Framebufs))
	for i, fr := range nf.Framebufs {
		var m map[string]json.RawMessage
		if i >= len(frames) || json.Unmarshal(frames[i], &m) != nil || m == nil {
			m = map[string]json.RawMessage{}
		}
		for k, v := range map[string]any{
			"width": fr.Width, "height": fr.Height, "backgroundColor": fr.BackgroundColor,
			"borderColor": fr.BorderColor, "charset": fr.Charset, "name": fr.Name,
			"framebuf": fr.Framebuf,
		} {
			b, err := json.Marshal(v)
			if err != nil {
				return nil, err
			}
			m[k] = b
		}
		b, err := json.Marshal(m)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	var err2 error
	if doc["framebufs"], err2 = json.Marshal(out); err2 != nil {
		return nil, err2
	}
	if len(out) != len(frames) || doc["screens"] == nil {
		if doc["screens"], err2 = json.Marshal(nf.Screens); err2 != nil {
			return nil, err2
		}
	}
	if doc["version"] == nil {
		doc["version"] = json.RawMessage("2")
	}
	return json.MarshalIndent(doc, "", "  ")
}

// ReadPetmate reads a Petmate project tolerantly: unknown fields are
// ignored, width and height are taken from the data when missing, colours and
// codes may be written as JSON numbers with a fraction. Values that are out of
// range (a code above 255, a colour above 15) and screens that are too large
// are errors.
func ReadPetmate(b []byte) ([]PetmateScreen, error) {
	if len(b) > MaxInput {
		return nil, bad("Petmate", "file too large")
	}
	var raw struct {
		Framebufs []json.RawMessage `json:"framebufs"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, bad("Petmate", "not JSON: %v", err)
	}
	if len(raw.Framebufs) == 0 {
		return nil, bad("Petmate", "no screens")
	}
	if len(raw.Framebufs) > maxPetmateScreens {
		return nil, bad("Petmate", "too many screens")
	}
	var out []PetmateScreen
	for i, rm := range raw.Framebufs {
		var fr struct {
			Width, Height   *float64
			BackgroundColor float64
			BorderColor     float64
			Charset         string
			Name            string
			Framebuf        [][]struct {
				Code  float64 `json:"code"`
				Color float64 `json:"color"`
			}
		}
		if err := json.Unmarshal(rm, &fr); err != nil {
			return nil, bad("Petmate", "screen %d: %v", i, err)
		}
		h := len(fr.Framebuf)
		if h == 0 {
			return nil, bad("Petmate", "screen %d has no rows", i)
		}
		w := len(fr.Framebuf[0])
		if w == 0 || w*h > maxPetmateCells || w > maxPetmateCells {
			return nil, bad("Petmate", "screen %d has an unsupported size", i)
		}
		if (fr.Width != nil && int(*fr.Width) != w) || (fr.Height != nil && int(*fr.Height) != h) {
			return nil, bad("Petmate", "screen %d: size does not match the data", i)
		}
		s := PetmateScreen{Name: fr.Name, Width: w, Height: h, Charset: fr.Charset,
			Chars: make([]byte, 0, w*h), Colours: make([]byte, 0, w*h)}
		if !small(fr.BackgroundColor, 15) || !small(fr.BorderColor, 15) {
			return nil, bad("Petmate", "screen %d: colour out of range", i)
		}
		s.Background, s.Border = uint8(fr.BackgroundColor), uint8(fr.BorderColor)
		for y, row := range fr.Framebuf {
			if len(row) != w {
				return nil, bad("Petmate", "screen %d: row %d is %d cells, expected %d", i, y, len(row), w)
			}
			for _, c := range row {
				if !small(c.Code, 255) || !small(c.Color, 15) {
					return nil, bad("Petmate", "screen %d: cell value out of range", i)
				}
				s.Chars = append(s.Chars, byte(c.Code))
				s.Colours = append(s.Colours, byte(c.Color))
			}
		}
		out = append(out, s)
	}
	return out, nil
}

func small(v float64, top float64) bool {
	return !math.IsNaN(v) && v >= 0 && v <= top
}
