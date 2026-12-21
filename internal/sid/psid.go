package sid

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"pagezero/internal/fsutil"
)

// Limits on what is read from a .sid file. A real file is a header of up to
// 124 bytes and at most 64 KiB of data; the cap leaves room for odd files and
// stops a hostile one from being read whole.
const (
	MaxFileSize = 256 << 10
	// MaxData is the most the C64 can hold: 64 KiB of address space.
	MaxData = 0x10000
	// MaxSongs is the number of subtunes a PSID header can name.
	MaxSongs = 256
)

// Header sizes: the PSID v1 header and the v2, v3 and v4 header.
const (
	headerSizeV1 = 0x76
	headerSizeV2 = 0x7C
)

// Format is the file format.
type Format uint8

// File formats.
const (
	// FormatPSID tunes are written for a player that provides the machine
	// (PlaySID): the player calls init once and play on every interrupt.
	FormatPSID Format = iota
	// FormatRSID tunes need a real C64 environment: they set up their own
	// interrupts, and run with the machine in its power-on state.
	FormatRSID
)

func (f Format) String() string {
	if f == FormatRSID {
		return "RSID"
	}
	return "PSID"
}

// ClockSpeed is the video standard a tune was written for.
type ClockSpeed uint8

// Clock flags of a tune.
const (
	ClockUnknown ClockSpeed = iota
	ClockOnlyPAL
	ClockOnlyNTSC
	ClockAnyVideo // PAL and NTSC
)

// ModelFlag is the SID model a tune asks for.
type ModelFlag uint8

// Model flags of a tune.
const (
	ModelUnknown ModelFlag = iota
	Model6581Only
	Model8580Only
	ModelAnySID // 6581 and 8580
)

// Speed says what calls the play routine of a song.
type Speed uint8

const (
	// SpeedVBI: once per video frame (50 or 60 Hz), from the raster
	// interrupt.
	SpeedVBI Speed = iota
	// SpeedCIA: from the CIA 1 timer A interrupt, at the rate the tune sets
	// (60 Hz by default).
	SpeedCIA
)

// Tune is a parsed .sid file.
type Tune struct {
	Format  Format
	Version int // header version, 1 to 5

	// Addresses. LoadAddr is where Data goes. InitAddr is never 0 (the
	// header's 0 means "the load address" and is already replaced). PlayAddr
	// 0 means the tune installs its own interrupt handler in init.
	LoadAddr uint16
	InitAddr uint16
	PlayAddr uint16

	Songs     int // number of subtunes, 1 to 256
	StartSong int // 1-based, in range

	// SpeedBits is the header's speed word: bit n is the speed of song n+1
	// (see SongSpeed).
	SpeedBits uint32

	Title, Author, Released string

	// MUS: the data is a Compute!'s Sidplayer file (PSID flag bit 0): the
	// engine installs its own music player, see mus.go.
	MUS bool
	// PlaySID: the tune asks for the PlaySID environment (PSID flag bit 1):
	// the SID registers stay writable while the I/O area is banked out.
	PlaySID bool
	// Version 5 header fields. PanLayout and PanMode are the panning layout
	// (0 standard, 1 L/C/R, 2 center first, 3 fully centered) and mode (0
	// direct, 1 reverse, 2 group, 3 spread); both 0 for older versions.
	// SongLengths is the table embedded in the file (one entry per song), nil if
	// there is none. FMOPL says the tune needs an FM OPL chip (not emulated).
	PanLayout, PanMode byte
	SongLengths        []time.Duration
	FMOPL              bool

	// Data2 is the second MUS file of a stereo MUS tune (see ParseMUS).
	Data2 []byte
	// Comment holds the text lines of a MUS file (its credits).
	Comment []string
	// mus holds the voice streams of a MUS tune, one set per SID.
	mus []musVoices

	// BASIC: an RSID tune that is a BASIC program started with RUN (RSID
	// flag bit 1); it needs the BASIC ROM, see basic.go.
	BASIC bool

	Clock  ClockSpeed
	Models [3]ModelFlag // for the SID at $D400 and the extra ones

	// ExtraSIDs holds the addresses of the second and third SID (0xD420 to
	// 0xDFF0), as many as the header names.
	ExtraSIDs []uint16

	// StartPage and PageLength describe the free pages the tune can be
	// relocated to (0, 0: unknown; $FF, 0: none).
	StartPage, PageLength byte

	// Data is the program, to be placed at LoadAddr. It does not include the
	// load address bytes that the file may have in front of it.
	Data []byte

	// Warnings lists what was odd but accepted, in plain English.
	Warnings []string
	// WarningMsgs are the same warnings as messages a user interface can
	// translate (see MessageText), one for each entry of Warnings.
	WarningMsgs []Message
}

// SIDCount is the number of SID chips the tune uses (1 to 15: the first chip and up to 14 more).
func (t *Tune) SIDCount() int { return 1 + len(t.ExtraSIDs) }

// EndAddr is the address after the last byte of Data.
func (t *Tune) EndAddr() uint32 { return uint32(t.LoadAddr) + uint32(len(t.Data)) }

// Pages returns the first and last memory page (high byte of the address)
// that the tune's data occupies.
func (t *Tune) Pages() (first, last byte) {
	first = byte(t.LoadAddr >> 8)
	end := t.EndAddr() - 1
	return first, byte(end >> 8)
}

// SongSpeed returns the speed of a song (1-based). The header has 32 speed
// bits. For a PSID version 1 file or one with the PlaySID flag the bits repeat
// (song 33 uses bit 0); otherwise the songs after the 32nd use the last bit
// (the HVSC SID file format document, "speed"). RSID tunes set their own
// timers; their speed bits are ignored by the player.
func (t *Tune) SongSpeed(song int) Speed {
	if song < 1 {
		song = 1
	}
	bit := song - 1
	if bit > 31 {
		if t.Version == 1 || t.PlaySID {
			bit %= 32
		} else {
			bit = 31
		}
	}
	if t.SpeedBits>>uint(bit)&1 == 1 {
		return SpeedCIA
	}
	return SpeedVBI
}

// Errors of the parser. They are wrapped with details; test with errors.Is.
var (
	// ErrNotSID: the file is not a PSID or RSID file at all.
	ErrNotSID = errors.New("sid: not a PSID or RSID file")
	// ErrMalformed: it is one, but the header or data is invalid.
	ErrMalformed = errors.New("sid: malformed file")
	// ErrUnsupported: valid, but of a kind that cannot be played here.
	ErrUnsupported = errors.New("sid: unsupported file")
)

// malformed makes an error that matches ErrMalformed. id names the message the
// user interface shows in its language (see MessageText); format and args are
// the English text, and args are what the translated text puts in. Addresses
// are passed as hex strings (hex4).
func malformed(id, format string, args ...any) error {
	return &FormatError{Msg: Message{ID: id, Args: args, Text: fmt.Sprintf(format, args...)}}
}

// hex4 is an address or word as four hex digits.
func hex4(v int) string { return fmt.Sprintf("%04X", v) }

func be16(b []byte) uint16 { return uint16(b[0])<<8 | uint16(b[1]) }

// Parse reads a PSID or RSID file (versions 1 to 5). It is strict about the
// structure: the magic, the version, the offsets, the song counts and that
// the data fits in the C64's memory; it only warns about values that a
// player can work around (see Tune.Warnings).
func Parse(b []byte) (*Tune, error) {
	if len(b) > MaxFileSize {
		return nil, malformed("file_limit", "file of %d bytes is over the limit of %d", len(b), MaxFileSize)
	}
	if len(b) < 4 || (string(b[:4]) != "PSID" && string(b[:4]) != "RSID") {
		return nil, ErrNotSID
	}
	t := &Tune{}
	if string(b[:4]) == "RSID" {
		t.Format = FormatRSID
	}
	if len(b) < headerSizeV1 {
		return nil, malformed("short_header", "header of %d bytes is shorter than %d", len(b), headerSizeV1)
	}
	t.Version = int(be16(b[4:]))
	if t.Version < 1 || t.Version > 5 {
		return nil, malformed("version", "version %d (1 to 5 are known)", t.Version)
	}
	if t.Format == FormatRSID && t.Version < 2 {
		return nil, malformed("rsid_version", "an RSID file must be version 2 or later, this is version %d", t.Version)
	}
	minHeader := headerSizeV1
	if t.Version >= 2 {
		minHeader = headerSizeV2
	}
	if len(b) < minHeader {
		return nil, malformed("short_header_v", "header of %d bytes is shorter than the %d of a version %d file", len(b), minHeader, t.Version)
	}
	dataOffset := int(be16(b[6:]))
	if dataOffset < minHeader || dataOffset >= len(b) {
		return nil, malformed("data_offset", "data offset %d (header %d bytes, file %d bytes)", dataOffset, minHeader, len(b))
	}
	if dataOffset != minHeader {
		t.warnf("w_offset", "data offset %d, expected %d", dataOffset, minHeader)
	}
	load := be16(b[8:])
	t.InitAddr = be16(b[0x0A:])
	t.PlayAddr = be16(b[0x0C:])
	t.Songs = int(be16(b[0x0E:]))
	t.StartSong = int(be16(b[0x10:]))
	t.SpeedBits = uint32(b[0x12])<<24 | uint32(b[0x13])<<16 | uint32(b[0x14])<<8 | uint32(b[0x15])
	if t.Version >= 5 {
		t.Title, t.Author, t.Released = v5Strings(b[0x16:0x76])
	} else {
		t.Title = latin1String(b[0x16:0x36])
		t.Author = latin1String(b[0x36:0x56])
		t.Released = latin1String(b[0x56:0x76])
	}

	if t.Songs < 1 || t.Songs > MaxSongs {
		return nil, malformed("songs", "%d songs (1 to %d are valid)", t.Songs, MaxSongs)
	}
	if t.StartSong < 1 || t.StartSong > t.Songs {
		t.warnf("w_start", "start song %d is outside 1..%d, using 1", t.StartSong, t.Songs)
		t.StartSong = 1
	}

	embedded := false
	if t.Version >= 2 {
		flags := be16(b[0x76:])
		if flags&1 != 0 {
			if t.Format == FormatRSID {
				return nil, malformed("rsid_mus", "an RSID file cannot hold Compute!'s Sidplayer (MUS) data")
			}
			t.MUS = true
		}
		if flags&2 != 0 {
			if t.Format == FormatRSID {
				t.BASIC = true
			} else {
				t.PlaySID = true
			}
		}
		t.Clock = ClockSpeed(flags >> 2 & 3)
		t.Models[0] = ModelFlag(flags >> 4 & 3)
		if t.Version < 5 {
			t.Models[1] = ModelFlag(flags >> 6 & 3)
			t.Models[2] = ModelFlag(flags >> 8 & 3)
		} else {
			// Version 5: every chip has the model of the first, and bits 6-9
			// are the panning.
			t.PanLayout = byte(flags >> 6 & 3)
			t.PanMode = byte(flags >> 8 & 3)
			t.FMOPL = flags&0x800 != 0
			embedded = flags&0x400 != 0
			if flags&0xF000 != 0 {
				t.warnf("w_flags", "reserved flag bits $%s set", hex4(int(flags&0xF000)))
			}
		}
		t.StartPage = b[0x78]
		t.PageLength = b[0x79]
		if t.StartPage != 0 && t.StartPage != 0xFF && int(t.StartPage)+int(t.PageLength) > 0x100 {
			t.warnf("w_pages", "free pages $%s+%d run past $FFFF; ignored", hex4(int(t.StartPage))[2:], t.PageLength)
			t.StartPage, t.PageLength = 0, 0
		}
		switch {
		case t.Version >= 5:
			if err := t.parseMultiSIDv5(b[0x7A], b[0x7B], t.FMOPL); err != nil {
				return nil, err
			}
		case t.Version >= 3:
			t.addExtraSID(b[0x7A], 2)
			if t.Version >= 4 {
				t.addExtraSID(b[0x7B], 3)
			}
		}
	}

	// The program: the header's load address, or the first two data bytes
	// (little endian) when the header says 0.
	data := b[dataOffset:]
	if embedded {
		// The song length table is the last 4 bytes of each song of the file
		// and not part of the program.
		need := 4 * t.Songs
		if len(data) <= need {
			return nil, malformed("short_lengths", "the file is too short for %d embedded song lengths", t.Songs)
		}
		lens, err := embeddedLengths(data[len(data)-need:], t.Songs)
		if err != nil {
			t.warnf("w_lengths", "%v; the table is ignored", err)
		} else {
			t.SongLengths = lens
		}
		data = data[:len(data)-need]
	}
	if load == 0 {
		if len(data) < 2 {
			return nil, malformed("no_load", "the data has no room for its load address")
		}
		load = uint16(data[0]) | uint16(data[1])<<8
		data = data[2:]
	}
	if len(data) == 0 {
		return nil, malformed("no_data", "the file has no program data")
	}
	if len(data) > MaxData {
		return nil, malformed("data_size", "%d bytes of data (at most %d)", len(data), MaxData)
	}
	if int(load)+len(data) > MaxData {
		return nil, malformed("data_end", "data of %d bytes at $%s runs past $FFFF", len(data), hex4(int(load)))
	}
	t.LoadAddr = load
	t.Data = append([]byte(nil), data...)
	if t.MUS {
		if err := t.musFromPSID(); err != nil {
			return nil, err
		}
	}

	if t.InitAddr == 0 {
		t.InitAddr = t.LoadAddr
	}
	if t.Format == FormatRSID {
		if t.LoadAddr < 0x07E8 {
			return nil, malformed("rsid_load", "an RSID tune must load at $07E8 or higher, this one at $%s", hex4(int(t.LoadAddr)))
		}
		if t.InitAddr < 0x07E8 {
			return nil, malformed("rsid_init", "an RSID tune must start at $07E8 or higher, this one at $%s", hex4(int(t.InitAddr)))
		}
		if t.PlayAddr != 0 {
			t.warnf("w_rsid_play", "RSID play address $%s ignored (RSID tunes set up their own interrupts)", hex4(int(t.PlayAddr)))
			t.PlayAddr = 0
		}
	}
	return t, nil
}

func (t *Tune) warnf(id, format string, args ...any) {
	if len(t.Warnings) < 16 {
		m := Message{ID: id, Args: args, Text: fmt.Sprintf(format, args...)}
		t.Warnings = append(t.Warnings, m.Text)
		t.WarningMsgs = append(t.WarningMsgs, m)
	}
}

// addExtraSID adds the SID at $D000 + 16*v when v is a valid page of the
// I/O area: $42 to $7F or $E0 to $FE, even. Anything else but 0 is ignored
// with a warning, as the PSID specification asks.
func (t *Tune) addExtraSID(v byte, which int) {
	if v == 0 {
		return
	}
	if v&1 != 0 || !(v >= 0x42 && v <= 0x7F || v >= 0xE0 && v <= 0xFE) {
		t.warnf("w_sid_byte", "SID %d address byte $%02X is not valid; ignored", which, v)
		return
	}
	addr := 0xD000 + uint16(v)*16
	for _, a := range t.ExtraSIDs {
		if a == addr {
			t.warnf("w_sid_repeat", "SID %d address $%s repeats another SID; ignored", which, hex4(int(addr)))
			return
		}
	}
	t.ExtraSIDs = append(t.ExtraSIDs, addr)
}

// latin1String turns a NUL-padded ISO 8859-1 field into UTF-8, dropping
// control characters.
func latin1String(b []byte) string {
	n := 0
	for n < len(b) && b[n] != 0 {
		n++
	}
	var sb strings.Builder
	for _, c := range b[:n] {
		switch {
		case c < 0x20 || c == 0x7F || (c >= 0x80 && c < 0xA0):
			// control character: dropped
		default:
			sb.WriteRune(rune(c))
		}
	}
	return strings.TrimSpace(sb.String())
}

// ParseFile reads and parses a .sid file. It reads at most MaxFileSize bytes.
func ParseFile(path string) (*Tune, error) {
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	if err != nil {
		return nil, err
	}
	return Parse(b)
}
