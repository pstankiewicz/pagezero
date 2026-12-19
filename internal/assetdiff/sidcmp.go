package assetdiff

import (
	"bytes"
	"fmt"

	"pagezero/internal/sid"
)

// Field names of a SID header, for the window to translate.
const (
	FieldTitle    = "title"
	FieldAuthor   = "author"
	FieldReleased = "released"
	FieldFormat   = "format"
	FieldLoad     = "load"
	FieldInit     = "init"
	FieldPlay     = "play"
	FieldSongs    = "songs"
	FieldSpeed    = "speed"
	FieldModel    = "model"
	FieldSize     = "size"
)

// SIDField is one line of the header, old and new side by side. A missing
// version has "".
type SIDField struct {
	Name         string
	Old, New     string
	Changed      bool
	OldOK, NewOK bool
}

// SIDDiff is the comparison of two SID files: the fields of the header and
// the size and the contents of the program.
type SIDDiff struct {
	Fields []SIDField
	// DataSize is the size of the program of each version in bytes (-1 for
	// a missing one); DataBytes is how many bytes differ when the sizes are
	// the same.
	OldData, NewData int
	DataBytes        int
}

// Changed says anything differs.
func (d *SIDDiff) Changed() bool {
	if d.OldData != d.NewData || d.DataBytes > 0 {
		return true
	}
	for _, f := range d.Fields {
		if f.Changed {
			return true
		}
	}
	return false
}

func hex4(v uint16) string { return fmt.Sprintf("$%04X", v) }

func modelText(t *sid.Tune) string {
	var s string
	switch t.Models[0] {
	case sid.Model6581Only:
		s = "6581"
	case sid.Model8580Only:
		s = "8580"
	case sid.ModelAnySID:
		s = "6581/8580"
	default:
		s = "?"
	}
	if n := t.SIDCount(); n > 1 {
		s += fmt.Sprintf(" x%d", n)
	}
	return s
}

func fields(t *sid.Tune) map[string]string {
	if t == nil {
		return nil
	}
	return map[string]string{
		FieldTitle: t.Title, FieldAuthor: t.Author, FieldReleased: t.Released,
		FieldFormat: fmt.Sprintf("%s v%d", t.Format, t.Version),
		FieldLoad:   hex4(t.LoadAddr), FieldInit: hex4(t.InitAddr), FieldPlay: hex4(t.PlayAddr),
		FieldSongs: fmt.Sprintf("%d", t.Songs),
		FieldSpeed: fmt.Sprintf("$%08X", t.SpeedBits),
		FieldModel: modelText(t),
	}
}

var sidOrder = []string{FieldTitle, FieldAuthor, FieldReleased, FieldFormat, FieldLoad, FieldInit, FieldPlay, FieldSongs, FieldSpeed, FieldModel}

func compareSID(r *Result, old, cur *Asset) {
	var to, tn *sid.Tune
	if old != nil {
		to = old.SID
	}
	if cur != nil {
		tn = cur.SID
	}
	fo, fn := fields(to), fields(tn)
	d := &SIDDiff{OldData: -1, NewData: -1}
	for _, name := range sidOrder {
		f := SIDField{Name: name, Old: fo[name], New: fn[name], OldOK: to != nil, NewOK: tn != nil}
		f.Changed = to != nil && tn != nil && f.Old != f.New
		d.Fields = append(d.Fields, f)
	}
	if to != nil {
		d.OldData = len(to.Data)
	}
	if tn != nil {
		d.NewData = len(tn.Data)
	}
	if to != nil && tn != nil && len(to.Data) == len(tn.Data) && !bytes.Equal(to.Data, tn.Data) {
		for i := range to.Data {
			if to.Data[i] != tn.Data[i] {
				d.DataBytes++
			}
		}
	}
	r.Counts.Bytes = d.DataBytes
	r.SID = d
}
