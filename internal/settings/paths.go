package settings

import (
	"fmt"
	"strings"
)

// The language systems that run inside the emulator from an image the user
// supplies (settings key images.<id>). They are listed in the Tools window so
// that a user can point PageZero at a copy they own.
const (
	ImageCOMAL80      = "comal80"
	ImageLogo         = "logo"
	ImageDurexForth   = "durexforth"
	ImageOxfordPascal = "oxford_pascal"
	ImagePascal64     = "pascal64"
	// ImageMEGA65ROM is the MEGA65 ROM (MEGA65.ROM) that xmega65 runs:
	// copyrighted, so the user supplies it. Empty: Xemu's built-in
	// Open-ROMs (C64 mode only).
	ImageMEGA65ROM = "mega65_rom"
)

// ImageIDs lists the IDs of [images] in display order.
func ImageIDs() []string {
	return []string{ImageCOMAL80, ImageLogo, ImageDurexForth, ImageOxfordPascal, ImagePascal64, ImageMEGA65ROM}
}

// KnownImage reports whether id is an [images] ID.
func KnownImage(id string) bool {
	for _, k := range ImageIDs() {
		if k == id {
			return true
		}
	}
	return false
}

// SetPath writes the location of a program or a data file under its dotted
// settings key and touches only that line of the file at path (creating the
// file when there is none). The keys it accepts are the ones that hold a
// path: tools.<key>, vice.<machine>, dialects.<id>, images.<id>,
// trackers.<id>.program, trackers.<id>.exporter and sid.hvsc_path. The Tools
// window uses it for Locate and after an install.
func SetPath(path, key, value string) error {
	table, name, err := pathKey(key)
	if err != nil {
		return err
	}
	if err := checkValue(value); err != nil {
		return fmt.Errorf("settings: %s: %w", key, err)
	}
	return editSettingsText(path, func(text string) (string, error) {
		out := setTableKey(text, table, name, tomlString(value))
		// Never write a file that the settings reader would refuse.
		if _, _, err := Parse([]byte(out)); err != nil {
			return "", err
		}
		return out, nil
	})
}

// toolsPathKeys are the [tools] keys that hold a path.
var toolsPathKeys = map[string]bool{
	"acme": true, "64tass": true, "kickass_jar": true, "java": true, "ca65": true, "ld65": true,
	"cl65": true, "cc65": true, "cc65_home": true, "oscar64": true, "llvm_mos": true, "dasm": true,
	"clangd": true, "git": true, "prog8c": true, "trse": true, "mospeed_jar": true, "sidreloc": true, "exomizer": true,
	"tscrunch": true, "dali": true, "zx0": true, "spindle": true, "d64copy": true, "cbmctrl": true,
}

// pathKey splits a dotted key into the TOML table and the key in it, and
// refuses every key that does not hold a path.
func pathKey(key string) (table, name string, err error) {
	bad := fmt.Errorf("settings: %q is not a path setting", key)
	if len(key) > 128 || strings.ContainsAny(key, " \t\"'[]=#\x00\r\n") {
		return "", "", bad
	}
	i := strings.LastIndexByte(key, '.')
	if i <= 0 || i == len(key)-1 {
		return "", "", bad
	}
	table, name = key[:i], key[i+1:]
	switch {
	case table == "tools" && toolsPathKeys[name]:
	case table == "vice" && validID(name):
	case table == "dialects" && validID(name) && name != "v2":
	case table == "images" && KnownImage(name):
	case table == "sid" && name == "hvsc_path":
	case strings.HasPrefix(table, "trackers.") && KnownTracker(strings.TrimPrefix(table, "trackers.")) && (name == "program" || name == "exporter"):
	default:
		return "", "", bad
	}
	return table, name, nil
}

func validID(s string) bool {
	if s == "" || len(s) > 32 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}
