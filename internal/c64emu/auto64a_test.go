package c64emu

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/preload"
)

// R64A-B4: an autostart from the mounted drive leaves the zero page as
// LOAD"name",8,1 does: device 8 in $BA, the name at $BB/$BC, the end address
// in $AE/$AF.
func TestAutostartLeavesLoadState(t *testing.T) {
	m := newSynth(t, Config{})
	if err := m.Drive().MountFolder(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	prg := []byte{0x00, 0xC0, 0xA5, 0xBA, 0x8D, 0x40, 0xC1, 0x4C, 0x07, 0xC0}
	if err := m.AutostartNamed([]byte("GAME"), prg, StartAuto, 0); err != nil {
		t.Fatal(err)
	}
	m.autoInject()
	if m.ram[0xBA] != 8 || m.ram[0xB9] != 1 || m.ram[0x90] != 0x40 {
		t.Errorf("$BA %d $B9 %d ST %02x", m.ram[0xBA], m.ram[0xB9], m.ram[0x90])
	}
	if end := uint16(m.ram[0xAE]) | uint16(m.ram[0xAF])<<8; end != 0xC008 {
		t.Errorf("end $%04x", end)
	}
	if m.ram[0xB7] != 4 || !bytes.Equal(m.fileName(), []byte("GAME")) {
		t.Errorf("name %q (%d)", m.fileName(), m.ram[0xB7])
	}
}

// With no drive the zero page is left alone (a LOAD from 8 would have
// failed).
func TestAutostartWithoutDriveLeavesDevice(t *testing.T) {
	m := newSynth(t, Config{})
	if err := m.Autostart([]byte{0x00, 0xC0, 0x60}, StartAuto, 0); err != nil {
		t.Fatal(err)
	}
	m.autoInject()
	if m.ram[0xBA] == 8 {
		t.Error("device 8 without a drive")
	}
}

// The same with the real ROMs: the autostarted program reads 8 from $BA and
// loads its next part from that device through the KERNAL.
func TestRealAutostartDeviceForNextPart(t *testing.T) {
	m := newReal(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "part2.prg"), []byte{0x00, 0xC2, 0x55}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.Drive().MountFolder(dir); err != nil {
		t.Fatal(err)
	}
	// $C000 LDA $BA; STA $C140; LDA #1; LDX $BA; LDY #1; JSR SETLFS
	//       LDA #5; LDX #<$C030; LDY #>$C030; JSR SETNAM; LDA #0; JSR LOAD
	//       JMP *
	code := []byte{0xA5, 0xBA, 0x8D, 0x40, 0xC1, 0xA9, 0x01, 0xA6, 0xBA, 0xA0, 0x01, 0x20, 0xBA, 0xFF,
		0xA9, 0x05, 0xA2, 0x30, 0xA0, 0xC0, 0x20, 0xBD, 0xFF, 0xA9, 0x00, 0x20, 0xD5, 0xFF, 0x4C, 0x1C, 0xC0}
	prg := make([]byte, 2+0x35)
	prg[0], prg[1] = 0x00, 0xC0
	copy(prg[2:], code)
	copy(prg[2+0x30:], "PART2")
	if err := m.AutostartNamed([]byte("MAIN"), prg, StartAuto, 0); err != nil {
		t.Fatal(err)
	}
	runUntil(t, m, 400, "the next part", func() bool { return m.Registers().PC == 0xC01C })
	if m.ram[0xC140] != 8 {
		t.Errorf("$BA was %d after the autostart", m.ram[0xC140])
	}
	if m.ram[0xC200] != 0x55 {
		t.Errorf("the next part was not loaded from the same device (%s)", m.Drive().Status())
	}
}

// The preload of an autostart is in RAM, under the ROMs too, when the
// program is loaded.
func TestAutostartPreload(t *testing.T) {
	m := newSynth(t, Config{})
	if err := m.Autostart([]byte{0x00, 0xC0, 0x60}, StartAuto, 0); err != nil {
		t.Fatal(err)
	}
	m.AutostartPreload([]preload.Block{
		{Name: "a", Addr: 0xC200, Data: []byte{1, 2, 3}},
		{Name: "b", Addr: 0xA000, Data: []byte{9}},
	})
	m.autoInject()
	if !bytes.Equal(m.ram[0xC200:0xC203], []byte{1, 2, 3}) || m.ram[0xA000] != 9 {
		t.Errorf("RAM %v %d", m.ram[0xC200:0xC203], m.ram[0xA000])
	}
	// no autostart pending: nothing happens
	m.AutostartPreload([]preload.Block{{Addr: 0xC300, Data: []byte{7}}})
	if m.ram[0xC300] == 7 {
		t.Error("written without an autostart")
	}
}
