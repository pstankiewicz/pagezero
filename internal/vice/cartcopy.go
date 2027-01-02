package vice

import (
	"io"
	"os"
	"path/filepath"

	"pagezero/internal/fsutil"
)

// cartWriteOffArgs switch off every VICE cartridge option that writes to the
// attached image (or to a file next to it) when the emulator ends or the
// cartridge flashes itself: EasyFlash and Megabyter rewrite the .crt on
// exit, GMod2/GMod3 write the flash, and the others write their EEPROM or
// BIOS. The program may still use its flash in memory. Measured with VICE
// 3.10: without +easyflashcrtwrite a run shrank the built .crt.
var cartWriteOffArgs = []string{
	"+easyflashcrtwrite", "+megabytercrtwrite",
	"+gmod2flashwrite", "+gmod3flashwrite", "+gmod2eepromrw", "+mmcreepromrw",
	"+rrbioswrite", "+rrnetmk3bioswrite",
}

// copyImage copies the file at path into a new private folder and returns
// the folder and the copy, which keeps the base name. The caller removes the
// folder once VICE has ended.
func copyImage(path string) (dir, file string, err error) {
	src, err := fsutil.OpenRegular(path)
	if err != nil {
		return "", "", err
	}
	defer src.Close()
	dir, err = os.MkdirTemp("", "pagezero-cart-")
	if err != nil {
		return "", "", err
	}
	file = filepath.Join(dir, filepath.Base(path))
	dst, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		_, err = io.Copy(dst, src)
		if cerr := dst.Close(); err == nil {
			err = cerr
		}
	}
	if err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	return dir, file, nil
}

// cartCopies points the cartridge images of cfg and prog at private copies,
// so that nothing VICE writes back reaches the project's file. dirs are the
// folders to remove when VICE has ended (also after an error: none then).
func cartCopies(cfg Config, prog Program) (Config, Program, []string, error) {
	var dirs []string
	fail := func(err error) (Config, Program, []string, error) {
		for _, d := range dirs {
			os.RemoveAll(d)
		}
		return cfg, prog, nil, err
	}
	if cfg.Cartridge.Path != "" {
		dir, file, err := copyImage(cfg.Cartridge.Path)
		if err != nil {
			// an unreadable image is reported by args' own check; keep the path
			return cfg, prog, nil, nil
		}
		dirs = append(dirs, dir)
		cfg.Cartridge.Path = file
	}
	if prog.Kind == KindCart && prog.Path != "" {
		dir, file, err := copyImage(prog.Path)
		if err != nil {
			return fail(err)
		}
		dirs = append(dirs, dir)
		prog.Path = file
	}
	return cfg, prog, dirs, nil
}
