package ide

import (
	"encoding/binary"
	"errors"
	"io/fs"
	"testing"
	"time"
	"unicode/utf16"
)

func recycleInfo(version uint64, path string, t time.Time) []byte {
	u := append(utf16.Encode([]rune(path)), 0)
	var b []byte
	b = binary.LittleEndian.AppendUint64(b, version)
	b = binary.LittleEndian.AppendUint64(b, 1234)
	b = binary.LittleEndian.AppendUint64(b, uint64(t.UnixNano()/100+filetimeEpoch))
	if version == 2 {
		b = binary.LittleEndian.AppendUint32(b, uint32(len(u)))
	}
	for _, c := range u {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	if version == 1 {
		for len(b) < recycleV1Size {
			b = append(b, 0)
		}
	}
	return b
}

func TestParseRecycleInfo(t *testing.T) {
	when := time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC)
	for _, v := range []uint64{1, 2} {
		for _, p := range []string{`C:\Users\a b\proj\ä.asm`, `\\srv\share\x\y.prg`} {
			got, d, err := parseRecycleInfo(recycleInfo(v, p, when))
			if err != nil || got != p || !d.Equal(when) {
				t.Errorf("v%d %q: %q %v %v", v, p, got, d, err)
			}
		}
	}
}

func TestParseRecycleInfoRejectsBadData(t *testing.T) {
	when := time.Now()
	good := recycleInfo(2, `C:\a`, when)
	bad := map[string][]byte{
		"empty":     nil,
		"short":     good[:20],
		"version":   recycleInfo(3, `C:\a`, when),
		"huge len":  append(append([]byte{}, good[:24]...), 0xff, 0xff, 0xff, 0x7f),
		"no path":   recycleInfo(2, ``, when),
		"too large": make([]byte, maxRecycleInfo+1),
		"v1 short":  recycleInfo(1, `C:\a`, when)[:100],
	}
	for name, b := range bad {
		if _, _, err := parseRecycleInfo(b); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestPickRecycleEntry(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	es := []recycleEntry{
		{"A.asm", `C:\P\a.asm`, t0.Add(-time.Hour)},
		{"B.asm", `c:/p/A.ASM`, t0.Add(time.Second)},
		{"C.asm", `C:\P\a.asm`, t0.Add(5 * time.Second)},
		{"D.asm", `C:\P\other.asm`, t0.Add(9 * time.Second)},
		{"E.asm", `\\srv\sh\a.asm`, t0.Add(9 * time.Second)},
	}
	got, ok := pickRecycleEntry(es, `C:\P\a.asm`, t0)
	if !ok || got.ID != "C.asm" {
		t.Fatalf("got %+v %v, want the newest match", got, ok)
	}
	if _, ok := pickRecycleEntry(es, `C:\P\a.asm`, t0.Add(time.Minute)); ok {
		t.Error("an entry from before the delete matched")
	}
	if got, ok := pickRecycleEntry(es, `\\SRV\sh\a.asm`, t0); !ok || got.ID != "E.asm" {
		t.Errorf("UNC: %+v %v", got, ok)
	}
	if _, ok := pickRecycleEntry(es, `C:\P\missing`, t0); ok {
		t.Error("matched a missing path")
	}
}

func TestShellTrashError(t *testing.T) {
	cases := []struct {
		code    uint32
		aborted bool
		want    error
	}{
		{0, false, nil},
		{shOpCancelled, false, ErrCancelled},
		{0, true, ErrCancelled}, // the user said No to the shell's warning,
		{shNameTooLong, false, ErrNoTrash},
		{shPathTooDeep, false, ErrNoTrash},
		{win32Sharing, false, ErrInUse},
		{win32Lock, false, ErrInUse},
		{win32AccessDeny, false, ErrInUse},
		{shAccessDenied, false, ErrInUse},
	}
	for _, c := range cases {
		if got := shellTrashError(c.code, c.aborted); !errors.Is(got, c.want) || (c.want == nil) != (got == nil) {
			t.Errorf("code 0x%x aborted=%v: got %v, want %v", c.code, c.aborted, got, c.want)
		}
	}
	// An unknown code is neither "no trash" (no delete-for-good prompt) nor in use.
	got := shellTrashError(0x1234, false)
	if got == nil || errors.Is(got, ErrNoTrash) || errors.Is(got, ErrInUse) || !errors.Is(got, ErrTrashFailed) {
		t.Errorf("unknown code: %v", got)
	}
}

type fakeEnt struct {
	name string
	dir  bool
	mod  time.Time
}

func (f fakeEnt) Name() string               { return f.name }
func (f fakeEnt) IsDir() bool                { return f.dir }
func (f fakeEnt) Type() fs.FileMode          { return 0 }
func (f fakeEnt) Info() (fs.FileInfo, error) { return fakeInfo(f), nil }

type fakeInfo fakeEnt

func (f fakeInfo) Name() string       { return f.name }
func (f fakeInfo) Size() int64        { return 0 }
func (f fakeInfo) Mode() fs.FileMode  { return 0 }
func (f fakeInfo) ModTime() time.Time { return f.mod }
func (f fakeInfo) IsDir() bool        { return f.dir }
func (f fakeInfo) Sys() any           { return nil }

func TestRecentRecycleFiles(t *testing.T) {
	now := time.Now()
	ents := []fs.DirEntry{
		fakeEnt{name: "$IOLD.txt", mod: now.Add(-time.Hour)},
		fakeEnt{name: "$RNEW.txt", mod: now},
		fakeEnt{name: "$IA.txt", mod: now.Add(-2 * time.Second)},
		fakeEnt{name: "$IB.txt", mod: now.Add(-1 * time.Second)},
		fakeEnt{name: "$IDIR", dir: true, mod: now},
		fakeEnt{name: "desktop.ini", mod: now},
	}
	got := recentRecycleFiles(ents, now.Add(-5*time.Second), 10)
	if len(got) != 2 || got[0] != "$IB.txt" || got[1] != "$IA.txt" {
		t.Fatalf("got %v", got)
	}
	if got := recentRecycleFiles(ents, now.Add(-5*time.Second), 1); len(got) != 1 || got[0] != "$IB.txt" {
		t.Fatalf("limit: %v", got)
	}
}

func TestPickRecycleByName(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	mk := func(p string, off time.Duration) recycleEntry {
		return recycleEntry{ID: p, Path: p, Deleted: t0.Add(off)}
	}
	subst := `S:\proj\Main.ASM`
	one := []recycleEntry{mk(`C:\work\proj\main.asm`, time.Second), mk(`C:\work\other\main.asm`, time.Second), mk(`C:\work\proj\old.asm`, time.Second)}
	if e, ok := pickRecycleByName(one, subst, t0); !ok || e.Path != `C:\work\proj\main.asm` {
		t.Fatalf("single match: %+v %v", e, ok)
	}
	two := append(one, mk(`D:\x\proj\main.asm`, 2*time.Second))
	if _, ok := pickRecycleByName(two, subst, t0); ok {
		t.Fatal("two candidates must find none")
	}
	old := []recycleEntry{mk(`C:\work\proj\main.asm`, -time.Hour)}
	if _, ok := pickRecycleByName(old, subst, t0); ok {
		t.Fatal("an old entry matched")
	}
}
