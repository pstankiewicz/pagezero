package sfx

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// FormatID is the first line of an effects file, as a key.
const FormatID = "pagezero-sfx 1"

// Extension is the file name extension of an effects file.
const Extension = ".sfx"

// The file is TOML. An example with every key (omitted keys take the value
// shown, except name, which is required):
//
//	format = "pagezero-sfx 1"
//
//	[[effect]]
//	name = "laser"            # lower case letters, digits and "_"
//	voice = 3                 # 1 to 3
//	note = 60                 # 0 to 95: C-0 is 0, A-4 (440 Hz) is 57
//	length = 16               # frames in all, 1 to 255, release included
//	gate = 4                  # frames the gate is on, 1 to length
//	waveform = "pulse"        # tri, saw, pulse, noise, sync, ring joined with "+"
//	wave_steps = [ { frame = 2, waveform = "noise" } ]   # changes later in the effect
//	adsr = [0, 6, 0, 4]       # attack, decay, sustain, release, each 0 to 15
//	pulse = { width = 2048, speed = 0, min = 256, max = 3840 }
//	filter = { mode = "lp", resonance = 0, cutoff = 1024, speed = 0 }   # no filter without this key
//	arpeggio = { speed = 1, steps = [0, 4, 7] }
//	slide = 0                 # frequency units per frame, -4096 to 4095
//	volume = 15               # 0 leaves the volume register alone (with a filter: 15)
type rawBank struct {
	Format string      `toml:"format"`
	Effect []rawEffect `toml:"effect"`
}

type rawEffect struct {
	Name      string        `toml:"name"`
	Voice     *int          `toml:"voice"`
	Note      *int          `toml:"note"`
	Length    *int          `toml:"length"`
	Gate      *int          `toml:"gate"`
	Waveform  string        `toml:"waveform"`
	WaveSteps []rawWaveStep `toml:"wave_steps"`
	ADSR      []int         `toml:"adsr"`
	Pulse     *rawPulse     `toml:"pulse"`
	Filter    *rawFilter    `toml:"filter"`
	Arpeggio  *rawArp       `toml:"arpeggio"`
	Slide     int           `toml:"slide"`
	Volume    *int          `toml:"volume"`
}

type rawWaveStep struct {
	Frame    int    `toml:"frame"`
	Waveform string `toml:"waveform"`
}

type rawPulse struct {
	Width *int `toml:"width"`
	Speed int  `toml:"speed"`
	Min   *int `toml:"min"`
	Max   *int `toml:"max"`
}

type rawFilter struct {
	Mode      string `toml:"mode"`
	Resonance int    `toml:"resonance"`
	Cutoff    *int   `toml:"cutoff"`
	Speed     int    `toml:"speed"`
}

type rawArp struct {
	Speed *int  `toml:"speed"`
	Steps []int `toml:"steps"`
}

// ParseError holds every problem found in a file.
type ParseError struct{ Problems []Problem }

func (e *ParseError) Error() string {
	var b strings.Builder
	for i, p := range e.Problems {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(p.Error())
	}
	return b.String()
}

func fileProblem(key, arg, format string, a ...any) Problem {
	return Problem{Key: key, Arg: arg, Message: fmt.Sprintf(format, a...)}
}

// Parse reads an effects file. Unknown keys, a wrong format line, values out
// of range, duplicate or invalid names and too many effects are errors; the
// result is a *ParseError listing all of them. Line endings may be LF or
// CRLF.
func Parse(data []byte) (*Bank, error) {
	if len(data) > MaxFileSize {
		return nil, &ParseError{[]Problem{fileProblem("sfx_err_big", fmt.Sprint(MaxFileSize), "the file is larger than %d bytes", MaxFileSize)}}
	}
	var raw rawBank
	md, err := toml.NewDecoder(bytes.NewReader(data)).Decode(&raw)
	if err != nil {
		var pe toml.ParseError
		arg := err.Error()
		if errors.As(err, &pe) {
			arg = fmt.Sprintf("line %d: %s", pe.Position.Line, pe.Message)
		}
		return nil, &ParseError{[]Problem{fileProblem("sfx_err_syntax", arg, "%s", arg)}}
	}
	var probs []Problem
	var unknown []string
	for _, k := range md.Undecoded() {
		unknown = append(unknown, k.String())
	}
	sort.Strings(unknown)
	for _, k := range unknown {
		probs = append(probs, fileProblem("sfx_err_unknown_key", k, "unknown key %s", k))
	}
	if raw.Format != FormatID {
		probs = append(probs, fileProblem("sfx_err_format", raw.Format, "the format line must be %q", FormatID))
	}
	if len(raw.Effect) > MaxEffects {
		probs = append(probs, fileProblem("sfx_err_many", fmt.Sprint(MaxEffects), "too many effects (limit %d)", MaxEffects))
		raw.Effect = raw.Effect[:MaxEffects]
	}
	bank := &Bank{}
	seen := map[string]bool{}
	for _, r := range raw.Effect {
		e, ps := r.effect()
		probs = append(probs, ps...)
		if seen[e.Name] {
			probs = append(probs, Problem{Effect: e.Name, Field: "name", Key: "sfx_err_dup", Arg: e.Name, Message: fmt.Sprintf("duplicate effect name %q", e.Name)})
		}
		seen[e.Name] = true
		probs = append(probs, e.Validate()...)
		bank.Effects = append(bank.Effects, e)
	}
	if len(probs) > 0 {
		return nil, &ParseError{probs}
	}
	return bank, nil
}

func (r rawEffect) effect() (Effect, []Problem) {
	e := New(r.Name)
	var probs []Problem
	if r.Voice != nil {
		e.Voice = *r.Voice
	}
	if r.Note != nil {
		e.Note = *r.Note
	}
	if r.Length != nil {
		e.Length = *r.Length
	}
	e.Gate = min(e.Gate, max(e.Length, 1))
	if r.Gate != nil {
		e.Gate = *r.Gate
	}
	wave := func(field, s string) byte {
		b, ok := ParseWave(s)
		if !ok {
			probs = append(probs, Problem{Effect: r.Name, Field: field, Key: "sfx_err_wave", Arg: s, Message: fmt.Sprintf("unknown waveform %q", s)})
		}
		return b
	}
	if r.Waveform != "" {
		e.Wave = []WaveStep{{0, wave("waveform", r.Waveform)}}
	}
	for _, w := range r.WaveSteps {
		e.Wave = append(e.Wave, WaveStep{w.Frame, wave("wave_steps", w.Waveform)})
	}
	if len(r.ADSR) != 0 {
		if len(r.ADSR) != 4 {
			probs = append(probs, Problem{Effect: r.Name, Field: "adsr", Key: "sfx_err_range", Arg: "adsr: 4 values", Message: "adsr needs four values"})
		} else {
			e.A, e.D, e.S, e.R = r.ADSR[0], r.ADSR[1], r.ADSR[2], r.ADSR[3]
		}
	}
	if p := r.Pulse; p != nil {
		if p.Width != nil {
			e.Pulse.Width = *p.Width
		}
		e.Pulse.Speed = p.Speed
		if p.Min != nil {
			e.Pulse.Min = *p.Min
		}
		if p.Max != nil {
			e.Pulse.Max = *p.Max
		}
	}
	if f := r.Filter; f != nil {
		e.Filter.On = true
		switch strings.ToLower(f.Mode) {
		case "", "lp":
			e.Filter.Mode = LP
		case "bp":
			e.Filter.Mode = BP
		case "hp":
			e.Filter.Mode = HP
		case "lp+hp", "notch":
			e.Filter.Mode = LP | HP
		case "lp+bp":
			e.Filter.Mode = LP | BP
		case "bp+hp":
			e.Filter.Mode = BP | HP
		default:
			probs = append(probs, Problem{Effect: r.Name, Field: "filter.mode", Key: "sfx_err_range", Arg: "filter.mode: lp, bp, hp, lp+bp, bp+hp, lp+hp", Message: fmt.Sprintf("unknown filter mode %q", f.Mode)})
		}
		e.Filter.Resonance = f.Resonance
		if f.Cutoff != nil {
			e.Filter.Cutoff = *f.Cutoff
		}
		e.Filter.Speed = f.Speed
	}
	if a := r.Arpeggio; a != nil {
		e.Arp = append([]int(nil), a.Steps...)
		if a.Speed != nil {
			e.ArpSpeed = *a.Speed
		}
	}
	e.Slide = r.Slide
	if r.Volume != nil {
		e.Volume = *r.Volume
	}
	return e, probs
}

func filterModeName(m int) string {
	switch m {
	case BP:
		return "bp"
	case HP:
		return "hp"
	case LP | HP:
		return "lp+hp"
	case LP | BP:
		return "lp+bp"
	case BP | HP:
		return "bp+hp"
	}
	return "lp"
}

// Format writes the bank in the canonical form, with LF line endings. Every
// key is written, so the file shows all the values.
func Format(b *Bank) string {
	var s strings.Builder
	fmt.Fprintf(&s, "format = %q\n", FormatID)
	for _, e := range b.Effects {
		s.WriteString("\n[[effect]]\n")
		fmt.Fprintf(&s, "name = %q\n", e.Name)
		fmt.Fprintf(&s, "voice = %d\nnote = %d\nlength = %d\ngate = %d\n", e.Voice, e.Note, e.Length, e.Gate)
		if len(e.Wave) > 0 {
			fmt.Fprintf(&s, "waveform = %q\n", WaveName(e.Wave[0].Bits))
		}
		if len(e.Wave) > 1 {
			s.WriteString("wave_steps = [")
			for i, w := range e.Wave[1:] {
				if i > 0 {
					s.WriteString(",")
				}
				fmt.Fprintf(&s, " { frame = %d, waveform = %q }", w.Frame, WaveName(w.Bits))
			}
			s.WriteString(" ]\n")
		}
		fmt.Fprintf(&s, "adsr = [%d, %d, %d, %d]\n", e.A, e.D, e.S, e.R)
		fmt.Fprintf(&s, "pulse = { width = %d, speed = %d, min = %d, max = %d }\n", e.Pulse.Width, e.Pulse.Speed, e.Pulse.Min, e.Pulse.Max)
		if e.Filter.On {
			fmt.Fprintf(&s, "filter = { mode = %q, resonance = %d, cutoff = %d, speed = %d }\n",
				filterModeName(e.Filter.Mode), e.Filter.Resonance, e.Filter.Cutoff, e.Filter.Speed)
		}
		if len(e.Arp) > 0 {
			s.WriteString("arpeggio = { speed = " + fmt.Sprint(e.ArpSpeed) + ", steps = [")
			for i, a := range e.Arp {
				if i > 0 {
					s.WriteString(", ")
				}
				fmt.Fprint(&s, a)
			}
			s.WriteString("] }\n")
		}
		fmt.Fprintf(&s, "slide = %d\nvolume = %d\n", e.Slide, e.Volume)
	}
	return s.String()
}
