package hvsc

import (
	"crypto/md5" //nolint:gosec // Songlengths.md5 is keyed by MD5; not used for security
	"time"

	"pagezero/internal/sid"
)

// Hashes returns the two MD5 hashes Songlengths.md5 has been keyed by: of the
// whole file (the current database), and the "classic" one of the player
// libraries (the C64 data, the init and play addresses, the number of songs,
// one speed byte per song and, for an NTSC-only tune, a byte 2), which an older
// database used. file is the bytes of the .sid file and t its parse.
func Hashes(file []byte, t *sid.Tune) (whole, classic [16]byte) {
	whole = md5.Sum(file)
	if t == nil {
		return whole, whole
	}
	h := md5.New()
	h.Write(t.Data)
	h.Write([]byte{byte(t.InitAddr), byte(t.InitAddr >> 8), byte(t.PlayAddr), byte(t.PlayAddr >> 8), byte(t.Songs), byte(t.Songs >> 8)})
	speeds := make([]byte, 0, t.Songs)
	for s := 1; s <= t.Songs; s++ {
		if t.SongSpeed(s) == sid.SpeedCIA {
			speeds = append(speeds, 60)
		} else {
			speeds = append(speeds, 0)
		}
	}
	h.Write(speeds)
	if t.Clock == sid.ClockOnlyNTSC {
		h.Write([]byte{2})
	}
	copy(classic[:], h.Sum(nil))
	return whole, classic
}

// LookupTune finds the song lengths of a tune, trying the hash of the whole
// file first and then the classic hash.
func (l *Lengths) LookupTune(file []byte, t *sid.Tune) ([]time.Duration, bool) {
	if l == nil || l.Len() == 0 {
		return nil, false
	}
	whole, classic := Hashes(file, t)
	if d, ok := l.Lookup(whole); ok {
		return d, true
	}
	return l.Lookup(classic)
}
