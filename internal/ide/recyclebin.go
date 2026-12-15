package ide

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"
	"unicode/utf16"
)

// ErrNotInTrash is returned by an undo when the item is no longer in the
// trash (it was restored, emptied or never found there).
var ErrNotInTrash = errors.New("not found in the trash")

// ErrInUse is returned when the trash move failed because the item is locked
// or refused (a file VICE or a virus scanner holds open). It is not "no
// trash": deleting for good would fail the same way, so nothing is offered.
var ErrInUse = errors.New("the item is in use or access was denied")

// ErrTrashFailed is returned for a shell code this program does not know. It
// carries only the code; the UI writes the sentence in its own language.
var ErrTrashFailed = errors.New("moving to the trash failed")

// Result codes of SHFileOperationW (the DE_* values and Win32 errors it
// returns) that matter here.
const (
	shOpCancelled   = 0x75
	shAccessDenied  = 0x78
	shPathTooDeep   = 0x79
	shInvalidFiles  = 0x7C
	shNameTooLong   = 0x81
	shUnknownError  = 0x402
	win32AccessDeny = 5
	win32Sharing    = 32
	win32Lock       = 33
)

// shellTrashError maps the result of SHFileOperationW to an error. ErrNoTrash
// is only for "the shell would not or could not recycle this" (too long a
// path): the caller then asks the user before deleting for good. An answer
// of No to the shell's own "delete permanently?" warning (or a cancel) is
// ErrCancelled: the user already decided, so nothing more is asked. A locked
// or refused item is ErrInUse, and any other code wraps ErrTrashFailed.
func shellTrashError(code uint32, aborted bool) error {
	if code == 0 {
		if aborted {
			return ErrCancelled
		}
		return nil
	}
	switch code {
	case shOpCancelled:
		return ErrCancelled
	case shPathTooDeep, shInvalidFiles, shNameTooLong, shUnknownError:
		return ErrNoTrash
	case shAccessDenied, win32AccessDeny, win32Sharing, win32Lock:
		return ErrInUse
	}
	return fmt.Errorf("%w (shell code 0x%x)", ErrTrashFailed, code)
}

// maxRecycleCandidates bounds how many $I files one search opens.
const maxRecycleCandidates = 64

// recentRecycleFiles returns the names of the $I entries of dir modified at
// or after notBefore, newest first, at most max. A $I file is written when the
// item is deleted, so only the last few seconds matter and a bin with
// thousands of old entries costs no file reads.
func recentRecycleFiles(ents []fs.DirEntry, notBefore time.Time, max int) []string {
	type item struct {
		name string
		mod  time.Time
	}
	var got []item
	for _, e := range ents {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "$I") {
			continue
		}
		fi, err := e.Info()
		if err != nil || fi.ModTime().Before(notBefore) {
			continue
		}
		got = append(got, item{e.Name(), fi.ModTime()})
	}
	for i := 1; i < len(got); i++ { // insertion sort: the list is short
		for j := i; j > 0 && got[j].mod.After(got[j-1].mod); j-- {
			got[j], got[j-1] = got[j-1], got[j]
		}
	}
	if len(got) > max {
		got = got[:max]
	}
	names := make([]string, len(got))
	for i, g := range got {
		names[i] = g.name
	}
	return names
}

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

// pickRecycleByName is the fallback of pickRecycleEntry for a path whose drive
// is not the one the shell recorded (a subst drive): an entry counts when its
// file name and the name of its folder equal those of orig and it was deleted
// at or after notBefore. It never guesses: with two or more such entries it
// finds none.
func pickRecycleByName(entries []recycleEntry, orig string, notBefore time.Time) (recycleEntry, bool) {
	base, dir := recycleBase(orig)
	var got recycleEntry
	n := 0
	for _, e := range entries {
		b, d := recycleBase(e.Path)
		if e.Deleted.Before(notBefore) || b != base || d != dir {
			continue
		}
		got = e
		n++
	}
	return got, n == 1
}

// recycleBase is the lower-case file name of p and the name of its folder.
func recycleBase(p string) (base, dir string) {
	parts := strings.Split(strings.TrimRight(strings.ReplaceAll(p, "/", `\`), `\`), `\`)
	base = strings.ToLower(parts[len(parts)-1])
	if len(parts) > 1 {
		dir = strings.ToLower(parts[len(parts)-2])
	}
	return base, dir
}

func recycleKey(p string) string {
	p = strings.ReplaceAll(p, "/", `\`)
	for len(p) > 3 && strings.HasSuffix(p, `\`) {
		p = p[:len(p)-1]
	}
	return strings.ToLower(p)
}
