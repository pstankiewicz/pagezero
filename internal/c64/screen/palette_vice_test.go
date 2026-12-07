package screen

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Palette files are tiny; anything bigger is not a .vpl file.
const maxVPLSize = 64 << 10

// viceDataDir returns the VICE C64 data directory, or "" if none is found.
// PAGEZERO_VICE_DATA overrides the search.
func viceDataDir() string {
	if d := os.Getenv("PAGEZERO_VICE_DATA"); d != "" {
		return d
	}
	for _, d := range []string{
		"/opt/homebrew/share/vice/C64",
		"/usr/share/vice/C64",
		"/usr/local/share/vice/C64",
	} {
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			return d
		}
	}
	return ""
}

func hexNibble(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// parseHexByte parses exactly two hex digits.
func parseHexByte(f string) (byte, error) {
	if len(f) != 2 {
		return 0, fmt.Errorf("bad hex byte %q", f)
	}
	hi, ok1 := hexNibble(f[0])
	lo, ok2 := hexNibble(f[1])
	if !ok1 || !ok2 {
		return 0, fmt.Errorf("bad hex byte %q", f)
	}
	return hi<<4 | lo, nil
}

// parseVPL parses a VICE palette file: '#' comment lines, then one line per
// colour: "RR GG BB dither" (the dither field is optional and ignored).
func parseVPL(data []byte) (Palette, error) {
	var p Palette
	if len(data) > maxVPLSize {
		return p, fmt.Errorf("file too large: %d bytes", len(data))
	}
	n := 0
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		if n >= len(p) {
			return p, fmt.Errorf("more than %d colours", len(p))
		}
		f := strings.Fields(line)
		if len(f) < 3 {
			return p, fmt.Errorf("line %q: want RR GG BB", line)
		}
		var c [3]byte
		for i := range c {
			v, err := parseHexByte(f[i])
			if err != nil {
				return p, fmt.Errorf("line %q: %w", line, err)
			}
			c[i] = v
		}
		p[n] = rgb(c[0], c[1], c[2])
		n++
	}
	if n != len(p) {
		return p, fmt.Errorf("got %d colours, want %d", n, len(p))
	}
	return p, nil
}

func TestPalettesMatchVICE(t *testing.T) {
	dir := viceDataDir()
	if dir == "" {
		t.Skip("VICE data directory not found (set PAGEZERO_VICE_DATA)")
	}
	for _, tc := range []struct {
		file string
		want *Palette
	}{
		{"pepto-pal.vpl", &Pepto},
		{"colodore.vpl", &Colodore},
		{"vice.vpl", &VICE},
	} {
		t.Run(tc.file, func(t *testing.T) {
			path := filepath.Join(dir, tc.file)
			data, err := os.ReadFile(path)
			if os.IsNotExist(err) {
				t.Skipf("%s not present", path)
			}
			if err != nil {
				t.Fatal(err)
			}
			got, err := parseVPL(data)
			if err != nil {
				t.Fatalf("%s: %v", path, err)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("%s colour %d (%s): VICE %v, ours %v",
						tc.file, i, ColorNames[i], got[i], tc.want[i])
				}
			}
		})
	}
}
