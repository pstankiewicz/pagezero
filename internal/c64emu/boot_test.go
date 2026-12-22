package c64emu

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// These tests boot the real KERNAL and BASIC of the local VICE installation.
// They skip when no VICE (x64sc) is on the PATH; PageZero never ships ROMs.

func realROMs(t testing.TB) *ROMSet {
	t.Helper()
	exe, err := exec.LookPath("x64sc")
	if err != nil {
		t.Skip("no VICE installation (x64sc) on the PATH")
	}
	set, err := LoadROMs(ROMSource{ViceExe: exe})
	if err != nil {
		t.Skip("the ROMs of the VICE installation were not found:", err)
	}
	return set
}

func newReal(t testing.TB) *Machine {
	t.Helper()
	m, err := New(Config{ROMs: realROMs(t)})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// screenText returns the text screen at $0400 as ASCII lines (screen codes
// 1-26 are letters, 32-63 as they are).
func screenText(m *Machine) []string {
	var lines []string
	for row := 0; row < 25; row++ {
		var sb strings.Builder
		for col := 0; col < 40; col++ {
			c := m.ram[0x0400+row*40+col] & 0x7F
			switch {
			case c >= 1 && c <= 26:
				sb.WriteByte('A' + c - 1)
			case c >= 32 && c <= 63:
				sb.WriteByte(c)
			case c == 0:
				sb.WriteByte('@')
			default:
				sb.WriteByte('.')
			}
		}
		lines = append(lines, strings.TrimRight(sb.String(), " "))
	}
	return lines
}

func screenHas(m *Machine, s string) bool {
	for _, l := range screenText(m) {
		if strings.Contains(l, s) {
			return true
		}
	}
	return false
}

// runUntil runs frames until cond holds, at most max frames.
func runUntil(t *testing.T, m *Machine, max int, what string, cond func() bool) {
	t.Helper()
	for i := 0; i < max; i++ {
		if r := m.RunFrame(); r != StopNone {
			t.Fatalf("%s: run stopped: %v at PC $%04X", what, r, m.Registers().PC)
		}
		if cond() {
			return
		}
	}
	t.Fatalf("%s: not after %d frames; screen:\n%s", what, max, strings.Join(screenText(m), "\n"))
}

func bootReady(t *testing.T, m *Machine) {
	t.Helper()
	runUntil(t, m, 300, "boot to READY", func() bool { return screenHas(m, "READY.") })
}

func TestRealBootToReady(t *testing.T) {
	m := newReal(t)
	bootReady(t, m)
	if !screenHas(m, "BYTES FREE") {
		t.Fatalf("no banner:\n%s", strings.Join(screenText(m), "\n"))
	}
	if !m.DriveTrapsOn() {
		t.Fatalf("drive traps off: %s", m.TrapNote())
	}
	t.Logf("READY after %d frames", m.Frame())
}

func TestRealTypeAndRun(t *testing.T) {
	m := newReal(t)
	bootReady(t, m)
	m.Type("10 PRINT 6*7\n")
	m.Type("RUN\n")
	runUntil(t, m, 200, "RUN output", func() bool { return screenHas(m, " 42") })
}

// TestRealKeyboardMatrix types through the matrix (the KERNAL's scan), not
// the keyboard buffer.
func TestRealKeyboardMatrix(t *testing.T) {
	m := newReal(t)
	bootReady(t, m)
	// P R I N T space 1 RETURN as (row, column).
	keys := [][2]int{{5, 1}, {2, 1}, {4, 1}, {4, 7}, {2, 6}, {7, 4}, {7, 0}, {0, 1}}
	for _, k := range keys {
		m.SetKey(k[0], k[1], true)
		for i := 0; i < 3; i++ {
			m.RunFrame()
		}
		m.SetKey(k[0], k[1], false)
		for i := 0; i < 3; i++ {
			m.RunFrame()
		}
	}
	runUntil(t, m, 50, "PRINT 1 output", func() bool {
		for _, l := range screenText(m) {
			if l == " 1" {
				return true
			}
		}
		return false
	})
}

func TestRealLoadFromFolder(t *testing.T) {
	m := newReal(t)
	dir := t.TempDir()
	// 10 PRINT "HI": a BASIC program at $0801.
	prg := []byte{0x01, 0x08, 0x0B, 0x08, 0x0A, 0x00, 0x99, 0x22, 0x48, 0x49, 0x22, 0x00, 0x00, 0x00}
	if err := os.WriteFile(filepath.Join(dir, "hello.prg"), prg, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.Drive().MountFolder(dir); err != nil {
		t.Fatal(err)
	}
	bootReady(t, m)
	m.Type("LOAD\"*\",8\n")
	runUntil(t, m, 100, "LOAD", func() bool { return strings.Count(strings.Join(screenText(m), "\n"), "READY.") >= 2 })
	if !bytes.Equal(m.ram[0x0801:0x0801+len(prg)-2], prg[2:]) {
		t.Fatal("program not in memory")
	}
	if end := int(m.ram[0x2D]) | int(m.ram[0x2E])<<8; end != 0x0801+len(prg)-2 {
		t.Fatalf("VARTAB $%04X", end)
	}
	m.Type("RUN\n")
	runUntil(t, m, 100, "RUN", func() bool {
		for _, l := range screenText(m) {
			if l == "HI" {
				return true
			}
		}
		return false
	})
	// SAVE goes back to the folder.
	m.Type("SAVE\"COPY\",8\n")
	runUntil(t, m, 100, "SAVE", func() bool {
		_, err := os.Stat(filepath.Join(dir, "copy.prg"))
		return err == nil
	})
	got, _ := os.ReadFile(filepath.Join(dir, "copy.prg"))
	if !bytes.Equal(got, prg) {
		t.Fatalf("saved % x", got)
	}
}

func TestRealDirectory(t *testing.T) {
	m := newReal(t)
	dir := t.TempDir()
	for _, n := range []string{"alpha.prg", "beta.prg"} {
		if err := os.WriteFile(filepath.Join(dir, n), make([]byte, 300), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.Drive().MountFolder(dir); err != nil {
		t.Fatal(err)
	}
	bootReady(t, m)
	m.Type("LOAD\"$\",8\n")
	runUntil(t, m, 100, "LOAD $", func() bool { return strings.Count(strings.Join(screenText(m), "\n"), "READY.") >= 2 })
	m.Type("LIST\n")
	runUntil(t, m, 100, "LIST", func() bool { return screenHas(m, "BLOCKS FREE.") })
	if !screenHas(m, `2    "ALPHA"`) || !screenHas(m, `"BETA"`) {
		t.Fatalf("listing:\n%s", strings.Join(screenText(m), "\n"))
	}
}

func TestRealAutostart(t *testing.T) {
	m := newReal(t)
	// A machine-code program at $C000: LDA #$2A, STA $0400, JMP *.
	prg := []byte{0x00, 0xC0, 0xA9, 0x2A, 0x8D, 0x00, 0x04, 0x4C, 0x05, 0xC0}
	if err := m.Autostart(prg, StartAuto, 0); err != nil {
		t.Fatal(err)
	}
	runUntil(t, m, 400, "autostart SYS", func() bool { return m.ram[0x0400] == 0x2A && m.Registers().PC == 0xC005 })
}

func TestRealAutostartBASIC(t *testing.T) {
	m := newReal(t)
	// 10 PRINT "HI"
	prg := []byte{0x01, 0x08, 0x0B, 0x08, 0x0A, 0x00, 0x99, 0x22, 0x48, 0x49, 0x22, 0x00, 0x00, 0x00}
	if err := m.Autostart(prg, StartAuto, 0); err != nil {
		t.Fatal(err)
	}
	runUntil(t, m, 400, "autostart RUN", func() bool {
		for _, l := range screenText(m) {
			if l == "HI" {
				return true
			}
		}
		return false
	})
	if !screenHas(m, "RUN") {
		t.Fatal("RUN was not typed")
	}
}

// E56-P10: a SAVE the drive refuses makes BASIC print an error.
func TestRealFailedSavePrintsError(t *testing.T) {
	m := newReal(t)
	dir := t.TempDir()
	if err := m.Drive().MountFolder(dir); err != nil {
		t.Fatal(err)
	}
	bootReady(t, m)
	m.Type("10 REM X\nSAVE\"DUP\",8\n")
	runUntil(t, m, 200, "SAVE", func() bool { return strings.Count(strings.Join(screenText(m), "\n"), "READY.") >= 2 })
	if _, err := os.Stat(filepath.Join(dir, "dup.prg")); err != nil {
		t.Fatal(err)
	}
	m.Type("SAVE\"DUP\",8\n")
	runUntil(t, m, 200, "second SAVE", func() bool { return screenHas(m, "ERROR") })
	runUntil(t, m, 100, "READY", func() bool { return strings.Count(strings.Join(screenText(m), "\n"), "READY.") >= 3 })
}

// E56-P1: OPEN15,8,15:INPUT#15,A$ must not hang. Without a drive BASIC
// prints ?DEVICE NOT PRESENT ERROR; with the folder mounted it reads the
// drive's status, and after a failed SAVE the error.
func TestRealCommandChannelDeviceNotPresent(t *testing.T) {
	m := newReal(t)
	bootReady(t, m)
	m.Type("OPEN15,8,15:INPUT#15,A$:PRINT\"DONE\"\n")
	runUntil(t, m, 300, "INPUT#15 without a drive", func() bool { return screenHas(m, "DEVICE NOT PRESENT") })
	runUntil(t, m, 100, "READY", func() bool { return strings.Count(strings.Join(screenText(m), "\n"), "READY.") >= 2 })
	// The machine still works afterwards.
	m.Type("PRINT 1+2\n")
	runUntil(t, m, 100, "BASIC", func() bool { return screenHas(m, " 3") })
}

func TestRealCommandChannelReadsStatus(t *testing.T) {
	m := newReal(t)
	dir := t.TempDir()
	if err := m.Drive().MountFolder(dir); err != nil {
		t.Fatal(err)
	}
	bootReady(t, m)
	ready := func(n int) func() bool {
		return func() bool { return strings.Count(strings.Join(screenText(m), "\n"), "READY.") >= n }
	}
	m.Type("20 OPEN15,8,15:INPUT#15,A,B$,C,D:PRINT A;B$;C;D:CLOSE15\n")
	m.Type("RUN\n")
	runUntil(t, m, 300, "status", func() bool { return screenHas(m, " 0 OK 0  0") })
	runUntil(t, m, 100, "READY", ready(2))
	m.Type("NEW\n10 REM X\nSAVE\"DUP\",8\n")
	runUntil(t, m, 300, "first SAVE", ready(3))
	m.Type("SAVE\"DUP\",8\n")
	runUntil(t, m, 300, "second SAVE", func() bool { return screenHas(m, "ERROR") })
	m.Type("20 OPEN15,8,15:INPUT#15,A,B$,C,D:PRINT A;B$;C;D:CLOSE15\n")
	m.Type("RUN\n")
	runUntil(t, m, 300, "error status", func() bool { return screenHas(m, " 63 FILE EXISTS 0  0") })
	// Read once: the drive's status is OK again.
	m.Type("RUN\n")
	runUntil(t, m, 300, "status cleared", func() bool { return strings.Count(strings.Join(screenText(m), "\n"), " 0 OK 0  0") >= 2 })
}
