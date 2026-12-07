package tools

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// The C64 colours by number, and their names as the colour pickers of the
// scene write them.
var colourNames = [16]string{
	"black", "white", "red", "cyan", "purple", "green", "blue", "yellow",
	"orange", "brown", "lred", "dgrey", "grey", "lgreen", "lblue", "lgrey",
}

// ColourName is the name of colour 0 to 15.
func ColourName(c int) string {
	if c < 0 || c > 15 {
		return ""
	}
	return colourNames[c]
}

// lumaOrder lists the colours from the darkest to the brightest by their
// luminance in the VIC-II (Pepto's measurements): a ramp between two colours
// walks along it.
var lumaOrder = [16]int{0, 6, 9, 11, 2, 4, 8, 12, 14, 5, 10, 15, 3, 7, 13, 1}

// Presets are the classic raster bar colour runs: dark to bright and back
// is made by the Mirror option.
var Presets = []struct {
	Name    string
	Colours []int
}{
	{"grey", []int{0, 11, 12, 15, 1}},
	{"blue", []int{0, 6, 14, 3, 1}},
	{"red", []int{0, 9, 2, 8, 10, 7, 1}},
	{"green", []int{0, 11, 5, 13, 1}},
	{"purple", []int{0, 6, 4, 14, 15, 1}},
}

// GradientSpec is a raster bar colour table to build.
type GradientSpec struct {
	// Stops is the list the user typed: colour numbers and names, and "a-b"
	// for the ramp from colour a to colour b by luminance.
	Stops string
	// Hold is how many entries (raster lines) each colour lasts (default 1).
	Hold int
	// Mirror appends the run in reverse (without repeating the turning
	// colours), so a bar goes dark, bright, dark.
	Mirror bool
	// Length, when above 0, cuts the table or fills it to that many entries
	// with the Fill colour.
	Length int
	Fill   int
}

// Errors of Gradient.
var (
	ErrNoColours = errors.New("no colours")
	ErrGradLong  = errors.New("the table is too long")
)

// ParseColour reads a colour: 0 to 15, $0 to $F, or a name.
func ParseColour(s string) (int, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return 0, errors.New("empty colour")
	}
	for i, n := range colourNames {
		if s == n {
			return i, nil
		}
	}
	switch s {
	case "gray", "darkgrey", "darkgray":
		return 11, nil
	case "lightgrey", "lightgray":
		return 15, nil
	case "lightred", "pink":
		return 10, nil
	case "lightgreen":
		return 13, nil
	case "lightblue":
		return 14, nil
	case "midgrey", "midgray":
		return 12, nil
	}
	var v int64
	var err error
	if s[0] == '$' {
		v, err = strconv.ParseInt(s[1:], 16, 32)
	} else {
		v, err = strconv.ParseInt(s, 10, 32)
	}
	if err != nil || v < 0 || v > 15 {
		return 0, fmt.Errorf("%q is not a colour (0 to 15)", s)
	}
	return int(v), nil
}

// Ramp lists the colours from a to b along the luminance order, both
// included, in the direction from a to b.
func Ramp(a, b int) []int {
	ia, ib := -1, -1
	for i, c := range lumaOrder {
		if c == a {
			ia = i
		}
		if c == b {
			ib = i
		}
	}
	if ia < 0 || ib < 0 {
		return nil
	}
	var out []int
	if ia <= ib {
		for i := ia; i <= ib; i++ {
			out = append(out, lumaOrder[i])
		}
	} else {
		for i := ia; i >= ib; i-- {
			out = append(out, lumaOrder[i])
		}
	}
	return out
}

// splitStops cuts the stop list at commas, spaces and semicolons.
func splitStops(s string) []string {
	var out []string
	start := -1
	for i := 0; i <= len(s); i++ {
		sep := i == len(s) || s[i] == ',' || s[i] == ' ' || s[i] == ';' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r'
		switch {
		case !sep && start < 0:
			start = i
		case sep && start >= 0:
			out = append(out, s[start:i])
			start = -1
		}
	}
	return out
}

// Gradient builds the colour table of the spec: the colours of the stops,
// ramps expanded, each held Hold entries, mirrored and cut or filled.
func Gradient(g GradientSpec) ([]int, error) {
	if len(g.Stops) > MaxExprLen {
		return nil, ErrExprLong
	}
	var run []int
	for _, tok := range splitStops(g.Stops) {
		if a, b, ok := strings.Cut(tok, "-"); ok && a != "" && b != "" {
			ca, err := ParseColour(a)
			if err != nil {
				return nil, err
			}
			cb, err := ParseColour(b)
			if err != nil {
				return nil, err
			}
			run = append(run, Ramp(ca, cb)...)
		} else {
			if p := presetByName(tok); p != nil {
				run = append(run, p...)
				continue
			}
			c, err := ParseColour(tok)
			if err != nil {
				return nil, err
			}
			run = append(run, c)
		}
		if len(run) > MaxValues {
			return nil, ErrGradLong
		}
	}
	if len(run) == 0 {
		return nil, ErrNoColours
	}
	if g.Mirror && len(run) > 1 {
		for i := len(run) - 2; i >= 0; i-- {
			run = append(run, run[i])
		}
	}
	hold := max(g.Hold, 1)
	if len(run)*hold > MaxValues {
		return nil, ErrGradLong
	}
	out := make([]int, 0, len(run)*hold)
	for _, c := range run {
		for range hold {
			out = append(out, c)
		}
	}
	if g.Length > 0 {
		if g.Length > MaxValues {
			return nil, ErrGradLong
		}
		for len(out) < g.Length {
			out = append(out, g.Fill&15)
		}
		out = out[:g.Length]
	}
	return out, nil
}

func presetByName(s string) []int {
	for _, p := range Presets {
		if strings.EqualFold(p.Name, s) {
			return p.Colours
		}
	}
	return nil
}
