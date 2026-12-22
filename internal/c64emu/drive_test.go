package c64emu

import (
	"bytes"
	"os"
	"path/filepath"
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
