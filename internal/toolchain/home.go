package toolchain

import (
	"os"
	"path/filepath"
)

// FindCC65Home locates cc65's data directory (the one holding cfg, lib and
// asminc). explicit is the user's tools.cc65_home setting; when empty the
// CC65_HOME environment variable is used, then the install layout around the
// real location of ca65 (<prefix>/bin/ca65 with <prefix>/share/cc65).
// It returns "" when none looks right.
func FindCC65Home(explicit, ca65 string) string {
	var cands []string
	if explicit != "" {
		cands = append(cands, explicit)
	} else {
		if h := os.Getenv("CC65_HOME"); h != "" {
			cands = append(cands, h)
		}
		if ca65 != "" {
			if real, err := filepath.EvalSymlinks(ca65); err == nil {
				prefix := filepath.Dir(filepath.Dir(real))
				cands = append(cands, filepath.Join(prefix, "share", "cc65"), prefix)
			}
		}
	}
	for _, c := range cands {
		if !filepath.IsAbs(c) {
			continue
		}
		if st, err := os.Stat(filepath.Join(c, "cfg", "c64-asm.cfg")); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}
