package ide

import (
	"encoding/binary"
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
