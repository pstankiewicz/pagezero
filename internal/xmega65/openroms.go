package xmega65

import (
	"crypto/sha256"
	"encoding/hex"
	"io"

	"pagezero/internal/fsutil"
)

// BuiltinROMVersion is the ROM Xemu builds in as its init ROM and runs with
// -useinitrom, which PageZero uses when images.mega65_rom is empty: the
// Open-ROMs of mega65-core 0.97, which Xemu's log calls "Open-ROMs detected
// with version 210824" and whose screen says "RELEASE DEV.210824.FC.1"
// (SHA-1 bbdfca752a6e7b81fbbf70c5555444d82fad8af7, measured with Xemu
// master e2a668f, 20261205130457). The same bytes as OpenROMsSHA256.
const BuiltinROMVersion = "Open-ROMs 210824"

// OpenROMsSHA256 is the SHA-256 of bin/mega65.rom of the Open-ROMs project
// (github.com/MEGA65/open-roms, commit f9a1bab1fddc99aeb872ca7c15dac71197c86ac7,
// 2021-08-24), byte for byte Xemu's built-in init ROM. It is a free C64
// KERNAL/BASIC replacement: it runs C64-mode programs ($0801) only, not
// BASIC 65 or anything loaded at $2001. A user who locates this file as
// images.mega65_rom gets the same refusal of $2001 programs.
const OpenROMsSHA256 = "430e64de736d590b26c3314a65627e5ea366a5bf596f2d935e7a041828784422"

// openROMsSum is OpenROMsSHA256; tests replace it.
var openROMsSum = OpenROMsSHA256

// ROMSize is the size of a MEGA65 ROM image.
const ROMSize = 128 << 10

// IsOpenROMs reports whether the file at path is the pinned Open-ROMs
// image. Nothing but a regular file of exactly ROMSize bytes is read.
func IsOpenROMs(path string) bool {
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return false
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() || fi.Size() != ROMSize {
		return false
	}
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, ROMSize+1)); err != nil {
		return false
	}
	return hex.EncodeToString(h.Sum(nil)) == openROMsSum
}
