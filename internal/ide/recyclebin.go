package ide

import (
	"encoding/binary"
	"errors"
	"strings"
	"time"
	"unicode/utf16"
)

// ErrNotInTrash is returned by an undo when the item is no longer in the
// trash (it was restored, emptied or never found there).
var ErrNotInTrash = errors.New("not found in the trash")

// The Windows Recycle Bin keeps each deleted item as a pair in
// <volume>\$Recycle.Bin\<SID>: "$R<id><ext>" is the item and "$I<id><ext>"
// says where it came from. The parsing and matching are plain logic, so they
// live here and are tested on every OS.

const (
	maxRecycleInfo   = 64 << 10 // an $I file is a few hundred bytes
	recycleV1Size    = 24 + 520 // header and a fixed 260-character path
	recycleHeaderLen = 24
	// filetimeEpoch is the number of 100 ns ticks from 1601-01-01 to the
	// Unix epoch.
	filetimeEpoch = 116444736000000000
)

// recycleEntry is one parsed $I file.
type recycleEntry struct {
	ID      string // the path of the $I file (the item is the "$R" file beside it)
	Path    string // the original path
	Deleted time.Time
}

// parseRecycleInfo reads the content of an $I file (version 1 of Windows
// Vista to 8, version 2 of Windows 10 and later). It never trusts a length.
func parseRecycleInfo(b []byte) (path string, deleted time.Time, err error) {
	if len(b) < recycleHeaderLen || len(b) > maxRecycleInfo {
		return "", time.Time{}, errors.New("bad recycle info size")
	}
	var raw []byte
	switch binary.LittleEndian.Uint64(b) {
	case 1:
		if len(b) < recycleV1Size {
			return "", time.Time{}, errors.New("short recycle info")
		}
		raw = b[recycleHeaderLen:recycleV1Size]
	case 2:
		if len(b) < recycleHeaderLen+4 {
			return "", time.Time{}, errors.New("short recycle info")
		}
		n := int(binary.LittleEndian.Uint32(b[recycleHeaderLen:]))
		raw = b[recycleHeaderLen+4:]
		if n < 0 || n > len(raw)/2 {
			return "", time.Time{}, errors.New("bad recycle info length")
		}
		raw = raw[:n*2]
	default:
		return "", time.Time{}, errors.New("unknown recycle info version")
	}
	u := make([]uint16, 0, len(raw)/2)
	for i := 0; i+1 < len(raw); i += 2 {
		c := binary.LittleEndian.Uint16(raw[i:])
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	if len(u) == 0 {
		return "", time.Time{}, errors.New("empty recycle info path")
	}
	ft := int64(binary.LittleEndian.Uint64(b[16:]))
	deleted = time.Unix(0, (ft-filetimeEpoch)*100).UTC()
	return string(utf16.Decode(u)), deleted, nil
}

// pickRecycleEntry returns the newest entry for orig deleted at or after
// notBefore. Paths compare as Windows does: slashes alike, case ignored.
func pickRecycleEntry(entries []recycleEntry, orig string, notBefore time.Time) (recycleEntry, bool) {
	want := recycleKey(orig)
	var best recycleEntry
	found := false
	for _, e := range entries {
		if recycleKey(e.Path) != want || e.Deleted.Before(notBefore) {
			continue
		}
		if !found || e.Deleted.After(best.Deleted) {
			best, found = e, true
		}
	}
	return best, found
}

func recycleKey(p string) string {
	p = strings.ReplaceAll(p, "/", `\`)
	for len(p) > 3 && strings.HasSuffix(p, `\`) {
		p = p[:len(p)-1]
	}
	return strings.ToLower(p)
}
