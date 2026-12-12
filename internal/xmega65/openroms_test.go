package xmega65

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestIsOpenROMs(t *testing.T) {
	dir := t.TempDir()
	img := make([]byte, ROMSize)
	img[7] = 1
	good := filepath.Join(dir, "a.rom")
	if err := os.WriteFile(good, img, 0o644); err != nil {
		t.Fatal(err)
	}
	if IsOpenROMs(good) {
		t.Error("an unknown image is not Open-ROMs")
	}
	old := openROMsSum
	defer func() { openROMsSum = old }()
	sum := sha256.Sum256(img)
	openROMsSum = hex.EncodeToString(sum[:])
	if !IsOpenROMs(good) {
		t.Error("the pinned image is not detected")
	}
	short := filepath.Join(dir, "short.rom")
	if err := os.WriteFile(short, img[:100], 0o644); err != nil {
		t.Fatal(err)
	}
	if IsOpenROMs(short) || IsOpenROMs(filepath.Join(dir, "missing")) || IsOpenROMs(dir) {
		t.Error("a short, missing or folder path is not Open-ROMs")
	}
	if len(OpenROMsSHA256) != 64 {
		t.Errorf("pinned hash %q", OpenROMsSHA256)
	}
}
