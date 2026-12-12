package xmega65

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
)

// An Open-ROMs run uses a Xemu settings folder of PageZero's own (the
// "profile"), never the user's: Xemu reads it through XEMU_PREF_DIR. Its SD
// card is virtual (-virtsd: built in memory from the empty folder sd, lost
// when Xemu ends), so a fresh card is formatted at every start and Hyppo,
// the MEGA65's boot program, would run the onboarding utility, which waits
// for a key. -extonboard replaces that utility with onboardSkip.
//
// The profile keeps what Xemu writes there itself (mega65-default.cfg,
// i2c.bin, hdos/mega65.d81): deleting the folder resets it, and Xemu shows
// a one-time "Cannot load I2C reg-space" message at the next start.

// ProfileDirName is the folder of the Open-ROMs profile inside the user's
// cache folder (os.UserCacheDir()/pagezero).
const ProfileDirName = "xemu-openroms"

// onboardFile is the replacement onboarding utility in the profile.
const onboardFile = "onboard.prg"

// sdDir is the (empty) folder the virtual SD card is built from.
const sdDir = "sd"

// DefaultProfile is the Open-ROMs profile folder:
//
//	macOS:   ~/Library/Caches/pagezero/xemu-openroms
//	Windows: %LOCALAPPDATA%\pagezero\xemu-openroms
//	Linux:   $XDG_CACHE_HOME/pagezero/xemu-openroms (~/.cache/...)
func DefaultProfile() (string, error) {
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(d) {
		return "", errors.New("xmega65: no cache folder")
	}
	return filepath.Join(d, "pagezero", ProfileDirName), nil
}

// onboardSkip is the replacement for the MEGA65's onboarding utility
// (Xemu's -extonboard), PageZero's own code. Xemu puts the file at $40000;
// when the configuration sector says onboarding is not done yet, Hyppo
// copies it to $07FF and jumps to $080D in the hypervisor's context. Just
// before, Hyppo read the configuration sector into the SD buffer
// ($FFD6E00), and the SD address registers still point at that sector.
//
// The code sets bit 7 of byte $0E ("onboarding done") in the buffer, writes
// the sector back to the (virtual) card and jumps to $8100, the entry of
// the reset trap ($8000 + 4 * $40): Hyppo boots again, finds onboarding
// done and starts the ROM. It needs no key, and it writes no $42 to $D6CF
// (the FPGA reconfiguration Xemu would ask about in a dialog).
//
// 45GS02 flat addressing: NOP ($EA) before LDA/STA (zp),Z makes the zero
// page pointer 32 bits wide.
var onboardSkip = func() []byte {
	b := []byte{0x01, 0x08}            // load address $0801 (byte 0 lands at $07FF)
	b = append(b, make([]byte, 12)...) // $0801-$080C: unused, the code starts at $080D
	b = append(b,
		0x78,       // $080D SEI
		0xA9, 0x0E, // LDA #$0E      pointer $F8-$FB = $0FFD6E0E,
		0x85, 0xF8, // STA $F8       byte $0E of the SD buffer
		0xA9, 0x6E, // LDA #$6E
		0x85, 0xF9, // STA $F9
		0xA9, 0xFD, // LDA #$FD
		0x85, 0xFA, // STA $FA
		0xA9, 0x0F, // LDA #$0F
		0x85, 0xFB, // STA $FB
		0xA3, 0x00, // LDZ #$00
		0xEA, 0xB2, 0xF8, // LDA [$F8],Z
		0x09, 0x80, // ORA #$80      onboarding done
		0xEA, 0x92, 0xF8, // STA [$F8],Z
		0xA9, 0x80, // LDA #$80      pointer = $0FFD3680, the SD
		0x85, 0xF8, // STA $F8       controller's command register
		0xA9, 0x36, // LDA #$36
		0x85, 0xF9, // STA $F9
		0xA9, 0x57, // LDA #$57      open the write gate
		0xEA, 0x92, 0xF8, // STA [$F8],Z
		0xA9, 0x03, // LDA #$03      write the sector
		0xEA, 0x92, 0xF8, // STA [$F8],Z
		0xEA, 0xB2, 0xF8, // wait: LDA [$F8],Z
		0x29, 0x03, // AND #$03      busy bits
		0xD0, 0xF9, // BNE wait
		0x4C, 0x00, 0x81, // JMP $8100     the reset trap
	)
	return b
}()

// OnboardSkip returns a copy of the replacement onboarding utility.
func OnboardSkip() []byte { return bytes.Clone(onboardSkip) }

// PrepareProfile makes dir an Open-ROMs profile: the folder (private),
// the empty folder of the virtual SD card and the replacement onboarding
// utility, rewritten when it differs.
func PrepareProfile(dir string) error {
	if !filepath.IsAbs(dir) {
		return errors.New("xmega65: the profile folder is not an absolute path")
	}
	if err := os.MkdirAll(filepath.Join(dir, sdDir), 0o700); err != nil {
		return err
	}
	f := filepath.Join(dir, onboardFile)
	if old, err := os.ReadFile(f); err == nil && bytes.Equal(old, onboardSkip) {
		return nil
	}
	return os.WriteFile(f, onboardSkip, 0o600)
}

// profileArgs are the options of a run in the profile dir.
func profileArgs(dir string) []string {
	return []string{"-virtsd", "-sdimg", filepath.Join(dir, sdDir), "-extonboard", filepath.Join(dir, onboardFile)}
}
