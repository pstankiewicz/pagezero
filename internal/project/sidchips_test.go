package project

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// sidTarget is the one target every project needs; keys of the top level go
// in front of it.
const sidTarget = "\n[[targets]]\nname = \"main\"\nsources = [\"src/main.asm\"]\n"

func TestSIDChipsParse(t *testing.T) {
	root := t.TempDir()
	p, err := Parse([]byte("sid_chips = [0xD420, 0xDE00]\n"+sidTarget), root)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.SIDChipAddrs(); !slices.Equal(got, []uint16{0xD420, 0xDE00}) {
		t.Errorf("%x", got)
	}
	// None is fine and gives none.
	p, err = Parse([]byte("name = \"x\"\n"+sidTarget), root)
	if err != nil || len(p.SIDChipAddrs()) != 0 {
		t.Errorf("%v %v", p, err)
	}
	for name, src := range map[string]string{
		"low":      "sid_chips = [0xD400]\n",
		"step":     "sid_chips = [0xD430]\n",
		"high":     "sid_chips = [0xE000]\n",
		"negative": "sid_chips = [-32]\n",
		"huge":     "sid_chips = [70000]\n",
		"dup":      "sid_chips = [0xD420, 0xD420]\n",
		"many":     "sid_chips = [0xD420, 0xD440, 0xD460, 0xD480]\n",
	} {
		_, err := Parse([]byte(src+sidTarget), root)
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !strings.HasPrefix(ve.Issues[0].Key, "prj_sid_chip") {
			t.Errorf("%s: %+v", name, ve.Issues)
		}
	}
	// A project cannot pass options to VICE.
	if _, err := Parse([]byte("sid_args = \"-sidextra 3\"\n"+sidTarget), root); err == nil {
		t.Error("an unknown key was accepted")
	}
}

func TestParseSIDChips(t *testing.T) {
	got, err := ParseSIDChips("$D420, 0xd440;de00\td460")
	if err != nil || !slices.Equal(got, []uint16{0xD420, 0xD440, 0xDE00, 0xD460}) {
		t.Errorf("%x %v", got, err)
	}
	if got, err := ParseSIDChips("  "); err != nil || len(got) != 0 {
		t.Errorf("%v %v", got, err)
	}
	for _, bad := range []string{"xyz", "$", "0", "12345", "d4 20 zz", strings.Repeat("d420 ", 60)} {
		if _, err := ParseSIDChips(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestSetSIDChips(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, FileName)
	write := func(s string) {
		if err := os.WriteFile(file, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func() string {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	write("# my project\nname = \"demo\"\nmachine = \"c64\"\n" + sidTarget + "\n[[music]]\nfile = \"a.sid\"\n")
	if err := SetSIDChips(root, []uint16{0xD420, 0xD440}); err != nil {
		t.Fatal(err)
	}
	want := "# my project\nname = \"demo\"\nmachine = \"c64\"\nsid_chips = [0xD420, 0xD440]\n" + sidTarget + "\n[[music]]\nfile = \"a.sid\"\n"
	if got := read(); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	// Replaced in place, the rest untouched.
	if err := SetSIDChips(root, []uint16{0xDE00}); err != nil {
		t.Fatal(err)
	}
	if got := read(); !strings.Contains(got, "sid_chips = [0xDE00]\n\n[[targets]]") || strings.Count(got, "sid_chips") != 1 {
		t.Errorf("%s", got)
	}
	// Removed.
	if err := SetSIDChips(root, nil); err != nil {
		t.Fatal(err)
	}
	if got := read(); got != "# my project\nname = \"demo\"\nmachine = \"c64\"\n"+sidTarget+"\n[[music]]\nfile = \"a.sid\"\n" {
		t.Errorf("%s", got)
	}
	// A bad address is refused and the file stays as it was.
	before := read()
	if err := SetSIDChips(root, []uint16{0xD430}); err == nil {
		t.Error("a bad address was written")
	}
	if err := SetSIDChips(root, []uint16{0xD420, 0xD440, 0xD460, 0xD480}); err == nil {
		t.Error("four chips were written")
	}
	if read() != before {
		t.Error("the file changed")
	}
	// CRLF, an empty file, a file with only tables.
	write("name = \"demo\"\r\nmachine = \"c64\"\r\n" + strings.ReplaceAll(sidTarget, "\n", "\r\n"))
	if err := SetSIDChips(root, []uint16{0xD420}); err != nil || !strings.HasPrefix(read(), "name = \"demo\"\r\nmachine = \"c64\"\r\nsid_chips = [0xD420]\r\n\r\n[[targets]]") {
		t.Errorf("%v %q", err, read())
	}
	write(sidTarget[1:])
	if err := SetSIDChips(root, []uint16{0xD420}); err != nil || !strings.HasPrefix(read(), "sid_chips = [0xD420]\n[[targets]]") {
		t.Errorf("%v %q", err, read())
	}
}
