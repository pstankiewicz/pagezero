// Package fsutil holds small file helpers shared by the atomic writers.
package fsutil

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// CreateTemp is os.CreateTemp for a file that will be renamed over dst: the
// temporary file gets the mode dst has now, or, when dst does not exist, the
// mode os.WriteFile would give a new file (0666 minus the umask), instead of
// the 0600 of os.CreateTemp. pattern is as for os.CreateTemp (one optional
// "*"). A failed chmod is ignored: Windows has no permission bits to keep.
func CreateTemp(dir, pattern, dst string) (*os.File, error) {
	prefix, suffix, _ := strings.Cut(pattern, "*")
	if strings.ContainsAny(pattern, `/\`) {
		return nil, errors.New("fsutil: pattern contains a path separator")
	}
	var lastErr error
	for range 100 {
		var b [6]byte
		if _, err := rand.Read(b[:]); err != nil {
			return nil, err
		}
		name := filepath.Join(dir, prefix+hex.EncodeToString(b[:])+suffix)
		f, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o666)
		if errors.Is(err, fs.ErrExist) {
			lastErr = err
			continue
		}
		if err != nil {
			return nil, err
		}
		if st, err := os.Stat(dst); err == nil && st.Mode().IsRegular() {
			_ = f.Chmod(st.Mode().Perm())
		}
		return f, nil
	}
	return nil, lastErr
}
