package c64emu

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"pagezero/internal/disk"
)

func TestMatchAndSplitName(t *testing.T) {
	for _, tc := range []struct {
		pat, name string
		caseless  bool
		want      bool
	}{
		{"*", "ANY", false, true},
		{"A*", "ABC", false, true},
		{"A*", "BAC", false, false},
		{"A?C", "ABC", false, true},
		{"A?C", "ABCD", false, false},
		{"ABCD", "ABC", false, false},
		{"ABC", "ABC", false, true},
		{"ABC", "\xc1BC", false, false},
		{"ABC", "\xc1BC", true, true},
		{"", "", false, true},
	} {
		if got := match([]byte(tc.pat), []byte(tc.name), tc.caseless); got != tc.want {
			t.Errorf("match(%q, %q, %v) = %v", tc.pat, tc.name, tc.caseless, got)
		}
	}
	for _, tc := range []struct {
		in, out string
		replace bool
	}{
		{"0:GAME", "GAME", false},
		{":GAME,P,R", "GAME", false},
		{"@0:GAME", "GAME", true},
		{"GAME", "GAME", false},
		{"ABCDEFGHIJKLMNOPQRST", "ABCDEFGHIJKLMNOP", false},
	} {
		got, rep := splitName([]byte(tc.in))
		if string(got) != tc.out || rep != tc.replace {
			t.Errorf("splitName(%q) = %q %v", tc.in, got, rep)
		}
	}
}

// callLoad runs the trapped LOAD as the KERNAL would get there: name in
// memory at $0340, device 8, a return address on the stack.
func callLoad(m *Machine, name string, sa byte, verify bool, addr uint16) {
	copy(m.ram[0x0340:], name)
	m.ram[0xB7] = byte(len(name))
	m.ram[0xBB], m.ram[0xBC] = 0x40, 0x03
	m.ram[0xBA], m.ram[0xB9] = 8, sa
	m.ram[0xC3], m.ram[0xC4] = byte(addr), byte(addr>>8)
	c := m.cpu
	c.SP = 0xF0
	m.ram[0x1F1], m.ram[0x1F2] = 0x33, 0x12 // return to $1234
	c.A = 0
	if verify {
		c.A = 1
	}
	m.kernalLoad()
}

func carry(m *Machine) bool { return m.cpu.P&1 != 0 }

func TestDriveFolderLoad(t *testing.T) {
	m := newSynth(t, Config{})
	dir := t.TempDir()
	write := func(name string, b []byte) {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("game.prg", []byte{0x00, 0xC0, 1, 2, 3})
	write("notes.txt", []byte("x"))
	write("data.seq", []byte{0x00, 0x20, 9})
	if err := os.Mkdir(filepath.Join(dir, "sub.prg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := m.Drive().MountFolder(dir); err != nil {
		t.Fatal(err)
	}
	callLoad(m, "GAME", 1, false, 0x0801)
	if carry(m) || m.ram[0xC000] != 1 || m.ram[0xC002] != 3 {
		t.Fatal("LOAD ,8,1")
	}
	if m.cpu.X != 0x03 || m.cpu.Y != 0xC0 || m.ram[0xAE] != 0x03 || m.ram[0xAF] != 0xC0 || m.ram[0x90] != 0x40 {
		t.Fatalf("end X=%02X Y=%02X ST=%02X", m.cpu.X, m.cpu.Y, m.ram[0x90])
	}
	if m.cpu.PC != 0x1234 || m.cpu.SP != 0xF2 {
		t.Fatalf("return PC=%04X SP=%02X", m.cpu.PC, m.cpu.SP)
	}
	// SA 0 loads at X/Y; the name matches either case and wildcards.
	callLoad(m, "G?M*", 0, false, 0x0900)
	if carry(m) || m.ram[0x0900] != 1 {
		t.Fatal("LOAD ,8 at X/Y")
	}
	// Verify.
	callLoad(m, "GAME", 1, true, 0)
	if carry(m) || m.ram[0x90] != 0x40 {
		t.Fatalf("verify ok: ST %02X", m.ram[0x90])
	}
	m.ram[0xC001] = 0xFF
	callLoad(m, "GAME", 1, true, 0)
	if m.ram[0x90]&0x10 == 0 || m.ram[0xC001] != 0xFF {
		t.Fatal("verify error")
	}
	// Not found; the text file and the folder are not files of the drive.
	for _, n := range []string{"NOTES", "SUB", "NONE"} {
		callLoad(m, n, 1, false, 0)
		if !carry(m) || m.cpu.A != errFileNotFound {
			t.Fatalf("%s: carry %v A %d", n, carry(m), m.cpu.A)
		}
	}
	if m.Drive().Status() != "62,FILE NOT FOUND,00,00" {
		t.Fatal(m.Drive().Status())
	}
	callLoad(m, "", 1, false, 0)
	if !carry(m) || m.cpu.A != errMissingName {
		t.Fatal("missing name")
	}
	// SEQ files load too.
	callLoad(m, "DATA", 1, false, 0)
	if carry(m) || m.ram[0x2000] != 9 {
		t.Fatal("SEQ")
	}
}

// listing parses a directory program into its lines.
func listing(t *testing.T, prg []byte) (nums []int, texts []string) {
	t.Helper()
	load := int(prg[0]) | int(prg[1])<<8
	mem := prg[2:]
	p := 0
	for i := 0; i < 100; i++ {
		link := int(mem[p]) | int(mem[p+1])<<8
		if link == 0 {
			return
		}
		nums = append(nums, int(mem[p+2])|int(mem[p+3])<<8)
		e := bytes.IndexByte(mem[p+4:], 0)
		texts = append(texts, string(mem[p+4:p+4+e]))
		if link-load != p+4+e+1 {
			t.Fatalf("line %d: link $%04X does not point after it", i, link)
		}
		p = link - load
	}
	t.Fatal("no end")
	return
}

func TestDriveDirectoryFolder(t *testing.T) {
	m := newSynth(t, Config{})
	dir := filepath.Join(t.TempDir(), "proj")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.prg"), make([]byte, 600), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bb.prg"), make([]byte, 10), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.Drive().MountFolder(dir); err != nil {
		t.Fatal(err)
	}
	b, ok := m.drive.load([]byte("$"))
	if !ok {
		t.Fatal("no directory")
	}
	nums, texts := listing(t, b)
	if len(nums) != 4 || nums[0] != 0 || nums[1] != 3 || nums[2] != 1 || nums[3] != 664 {
		t.Fatalf("lines %v %q", nums, texts)
	}
	if texts[0] != "\x12\"PROJ            \" PZ 2A" {
		t.Fatalf("header %q", texts[0])
	}
	if texts[1] != "   \"A\"                PRG " {
		t.Fatalf("entry %q", texts[1])
	}
	if texts[3][:12] != "BLOCKS FREE." {
		t.Fatalf("free %q", texts[3])
	}
	b, _ = m.drive.load([]byte("$0:B*"))
	if nums, _ = listing(t, b); len(nums) != 3 {
		t.Fatalf("pattern: %v", nums)
	}
	// LOAD"$",8 through the trap lands at X/Y and is a valid program.
	callLoad(m, "$", 0, false, 0x0801)
	if carry(m) || m.ram[0x0801] == 0 {
		t.Fatal("LOAD $")
	}
}

func TestDriveFolderSave(t *testing.T) {
	m := newSynth(t, Config{})
	dir := t.TempDir()
	if err := m.Drive().MountFolder(dir); err != nil {
		t.Fatal(err)
	}
	save := func(name string, data []byte) {
		copy(m.ram[0x0340:], name)
		m.ram[0xB7] = byte(len(name))
		m.ram[0xBB], m.ram[0xBC] = 0x40, 0x03
		m.ram[0xBA] = 8
		copy(m.ram[0x3000:], data)
		end := 0x3000 + len(data)
		m.ram[0xC1], m.ram[0xC2] = 0x00, 0x30
		m.ram[0xAE], m.ram[0xAF] = byte(end), byte(end>>8)
		m.cpu.SP = 0xF0
		m.kernalSave()
	}
	save("PROG", []byte{1, 2, 3})
	got, err := os.ReadFile(filepath.Join(dir, "prog.prg"))
	if err != nil || !bytes.Equal(got, []byte{0x00, 0x30, 1, 2, 3}) || carry(m) {
		t.Fatalf("% x %v", got, err)
	}
	save("PROG", []byte{4})
	if m.Drive().Status() != "63,FILE EXISTS,00,00" {
		t.Fatal(m.Drive().Status())
	}
	save("@0:PROG", []byte{4})
	got, _ = os.ReadFile(filepath.Join(dir, "prog.prg"))
	if !bytes.Equal(got, []byte{0x00, 0x30, 4}) {
		t.Fatalf("replace: % x", got)
	}
	// A name cannot leave the folder.
	save("../ESCAPE", []byte{5})
	save("A/B", []byte{5})
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escape.prg")); err == nil {
		t.Fatal("escaped the folder")
	}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if e.IsDir() {
			t.Fatalf("made a folder %s", e.Name())
		}
	}
	save("A*", []byte{5})
	if m.Drive().Status() != "33,SYNTAX ERROR,00,00" {
		t.Fatal(m.Drive().Status())
	}
}

func TestDriveImage(t *testing.T) {
	m := newSynth(t, Config{})
	im, err := disk.Create(disk.D64, disk.Options{Name: "games", ID: "ab"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := im.AddFile([]byte("HELLO"), disk.PRG, []byte{0x00, 0xC0, 0x42}); err != nil {
		t.Fatal(err)
	}
	if err := m.Drive().MountImage(im.Bytes()); err != nil {
		t.Fatal(err)
	}
	callLoad(m, "HEL*", 1, false, 0)
	if carry(m) || m.ram[0xC000] != 0x42 {
		t.Fatal("LOAD from image")
	}
	// Exact case on an image.
	callLoad(m, "\xc8ELLO", 1, false, 0)
	if !carry(m) {
		t.Fatal("case-folded on an image")
	}
	b, _ := m.drive.load([]byte("$"))
	nums, texts := listing(t, b)
	if len(nums) != 3 || nums[1] != 1 || nums[2] != 663 || texts[0] != "\x12\"GAMES           \" AB 2A" {
		t.Fatalf("%v %q", nums, texts)
	}
	m.drive.save([]byte("NEW"), []byte{0x00, 0x10, 7})
	data, dirty := m.Drive().ImageBytes()
	if !dirty {
		t.Fatal("not dirty")
	}
	im2, err := disk.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	ents, _ := im2.Entries()
	if len(ents) != 2 || string(ents[1].Name) != "NEW" {
		t.Fatalf("%+v", ents)
	}
	if err := m.Drive().MountImage([]byte("short")); err == nil {
		t.Fatal("bad image accepted")
	}
	m.Drive().Unmount()
	if m.Drive().Mounted() {
		t.Fatal("still mounted")
	}
}

// With nothing mounted, or another device, the KERNAL keeps the call.
func TestTrapOnlyForMountedDevice(t *testing.T) {
	m := newSynth(t, Config{})
	m.traps.drive = true
	m.ram[0xBA] = 8
	if m.trap(trapLoadPC) {
		t.Fatal("trapped with nothing mounted")
	}
	if err := m.Drive().MountFolder(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	m.ram[0xBA] = 9
	if m.trap(trapLoadPC) {
		t.Fatal("trapped device 9")
	}
	if err := m.Drive().MountFolder(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("missing folder mounted")
	}
}

// saveCall runs the trapped SAVE as the KERNAL would get there.
func saveCall(m *Machine, name string, data []byte) {
	copy(m.ram[0x0340:], name)
	m.ram[0xB7] = byte(len(name))
	m.ram[0xBB], m.ram[0xBC] = 0x40, 0x03
	m.ram[0xBA] = 8
	copy(m.ram[0x3000:], data)
	end := 0x3000 + len(data)
	m.ram[0xC1], m.ram[0xC2] = 0x00, 0x30
	m.ram[0xAE], m.ram[0xAF] = byte(end), byte(end>>8)
	m.cpu.SP = 0xF0
	m.kernalSave()
}

// E56-B2: a link in the folder is never followed by SAVE, with or without @.
func TestDriveSaveNeverFollowsLinks(t *testing.T) {
	outside := t.TempDir()
	victim := filepath.Join(outside, "victim.txt")
	if err := os.WriteFile(victim, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Symlink(victim, filepath.Join(dir, "PROG.prg")); err != nil {
		t.Skip("no symbolic links:", err)
	}
	m := newSynth(t, Config{})
	if err := m.Drive().MountFolder(dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"PROG", "@0:PROG", "@0:prog"} {
		saveCall(m, name, []byte{1, 2, 3})
		if !carry(m) {
			t.Errorf("SAVE %q did not fail", name)
		}
		if got, _ := os.ReadFile(victim); string(got) != "keep" {
			t.Fatalf("SAVE %q wrote through the link: %q", name, got)
		}
		if st := m.Drive().Status(); st != "63,FILE EXISTS,00,00" {
			t.Errorf("%q: %s", name, st)
		}
	}
	// A link to a folder of the same name is no file either.
	if err := os.Symlink(outside, filepath.Join(dir, "DIR.prg")); err == nil {
		saveCall(m, "@0:DIR", []byte{1})
		if !carry(m) {
			t.Error("saved over a link to a folder")
		}
	}
	// The temporary file is gone.
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".pz-save") {
			t.Errorf("left %s", e.Name())
		}
	}
}

// E56-B2: the mounted folder swapped for a link to elsewhere is refused.
func TestDriveSaveRefusesSwappedFolder(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "proj")
	elsewhere := filepath.Join(base, "elsewhere")
	for _, d := range []string{dir, elsewhere} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	m := newSynth(t, Config{})
	if err := m.Drive().MountFolder(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, dir); err != nil {
		t.Skip("no symbolic links:", err)
	}
	saveCall(m, "X", []byte{1})
	if !carry(m) {
		t.Fatal("saved through a swapped folder")
	}
	if ents, _ := os.ReadDir(elsewhere); len(ents) != 0 {
		t.Fatalf("wrote %d files outside", len(ents))
	}
}

// E56-P8: SAVE replaces the file LOAD finds, whatever the case of the name.
func TestDriveSaveCaseFolding(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.prg"), []byte{0, 8, 1}, 0o644); err != nil {
		t.Fatal(err)
	}
	m := newSynth(t, Config{})
	if err := m.Drive().MountFolder(dir); err != nil {
		t.Fatal(err)
	}
	saveCall(m, "MAIN", []byte{9})
	if !carry(m) || m.Drive().Status() != "63,FILE EXISTS,00,00" {
		t.Fatalf("exists: %v %s", carry(m), m.Drive().Status())
	}
	saveCall(m, "@0:MAIN", []byte{9})
	if carry(m) {
		t.Fatal("replace failed")
	}
	got, _ := os.ReadFile(filepath.Join(dir, "main.prg"))
	if !bytes.Equal(got, []byte{0, 0x30, 9}) {
		t.Fatalf("% x", got)
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 1 {
		t.Fatalf("%d files in the folder", len(ents))
	}
}

// E56-P10: a failed SAVE returns a KERNAL error and sets ST.
func TestDriveSaveFailureSetsError(t *testing.T) {
	m := newSynth(t, Config{})
	if err := m.Drive().MountFolder(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	saveCall(m, "A", []byte{1})
	if carry(m) || m.ram[0x90] != 0 {
		t.Fatal("first SAVE")
	}
	saveCall(m, "A", []byte{1})
	if !carry(m) || m.cpu.A != errFileOpen || m.ram[0x90] != 0x80 {
		t.Fatalf("exists: carry %v A %d ST %02x", carry(m), m.cpu.A, m.ram[0x90])
	}
	saveCall(m, "A*", []byte{1})
	if !carry(m) || m.cpu.A != errMissingName {
		t.Fatalf("syntax: A %d", m.cpu.A)
	}
}

// E56-B5: a SAVE to a mounted image reaches the image file.
func TestDriveImageWriteBack(t *testing.T) {
	im, err := disk.Create(disk.D64, disk.Options{Name: "games", ID: "ab"})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "g.d64")
	if err := os.WriteFile(path, im.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	m := newSynth(t, Config{})
	var results []error
	m.Drive().OnImageWrite = func(p string, err error) {
		if p != path {
			t.Errorf("path %q", p)
		}
		results = append(results, err)
	}
	data, _ := os.ReadFile(path)
	if err := m.Drive().MountImageFile(path, data); err != nil {
		t.Fatal(err)
	}
	saveCall(m, "SCORES", []byte{1, 2, 3})
	if carry(m) || len(results) != 1 || results[0] != nil {
		t.Fatalf("carry %v results %v", carry(m), results)
	}
	onDisk, _ := os.ReadFile(path)
	im2, err := disk.Open(onDisk)
	if err != nil {
		t.Fatal(err)
	}
	ents, _ := im2.Entries()
	if len(ents) != 1 || string(ents[0].Name) != "SCORES" {
		t.Fatalf("%+v", ents)
	}
	// Replace works and still reaches the file.
	saveCall(m, "@0:SCORES", []byte{7})
	onDisk, _ = os.ReadFile(path)
	im3, _ := disk.Open(onDisk)
	ents, _ = im3.Entries()
	if carry(m) || len(ents) != 1 {
		t.Fatalf("replace: %v %+v", carry(m), ents)
	}
	if got, _ := im3.ReadFile(ents[0].Index); !bytes.Equal(got, []byte{0, 0x30, 7}) {
		t.Fatalf("% x", got)
	}

	// The file vanishes: the SAVE fails, memory and disk stay the same.
	os.Remove(path)
	saveCall(m, "LOST", []byte{1})
	if !carry(m) || !errors.Is(results[len(results)-1], ErrImageGone) {
		t.Fatalf("vanished: carry %v %v", carry(m), results)
	}
	if ents, _ := m.drive.img.Entries(); len(ents) != 1 {
		t.Fatalf("memory changed: %d entries", len(ents))
	}
}

func TestDriveImageReadOnlyFile(t *testing.T) {
	if os.Getuid() == 0 || runtime.GOOS == "windows" {
		t.Skip("permissions are not enforced")
	}
	im, _ := disk.Create(disk.D64, disk.Options{Name: "x", ID: "ab"})
	path := filepath.Join(t.TempDir(), "r.d64")
	if err := os.WriteFile(path, im.Bytes(), 0o444); err != nil {
		t.Fatal(err)
	}
	m := newSynth(t, Config{})
	var last error
	m.Drive().OnImageWrite = func(_ string, err error) { last = err }
	if err := m.Drive().MountImageFile(path, im.Bytes()); err != nil {
		t.Fatal(err)
	}
	saveCall(m, "A", []byte{1})
	if !carry(m) || !errors.Is(last, ErrImageReadOnly) || m.Drive().Status() != "26,WRITE PROTECT ON,00,00" {
		t.Fatalf("%v %v %s", carry(m), last, m.Drive().Status())
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, im.Bytes()) {
		t.Fatal("read-only image changed")
	}
}

// A replace that does not fit keeps the old file.
func TestDriveImageReplaceKeepsOldWhenFull(t *testing.T) {
	im, _ := disk.Create(disk.D64, disk.Options{Name: "x", ID: "ab"})
	if _, err := im.AddFile([]byte("OLD"), disk.PRG, []byte{0, 8, 1}); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"F1", "F2"} { // fill most of the disk
		if _, err := im.AddFile([]byte(n), disk.PRG, make([]byte, 60000)); err != nil {
			t.Fatal(err)
		}
	}
	m := newSynth(t, Config{})
	if err := m.Drive().MountImage(im.Bytes()); err != nil {
		t.Fatal(err)
	}
	saveCall(m, "@0:OLD", make([]byte, 60000))
	if !carry(m) {
		t.Fatal("did not fail")
	}
	b, ok := m.drive.load([]byte("OLD"))
	if !ok || !bytes.Equal(b, []byte{0, 8, 1}) {
		t.Fatalf("old file lost: %v % x", ok, b)
	}
}
