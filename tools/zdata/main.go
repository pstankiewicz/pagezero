// Command zdata rewrites the compressed embedded data files (see
// internal/zdata): for every X.z under the given root (default internal) it
// deflates the source file X next to it. Run it from the repository root
// after editing an embedded source text.
package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/zdata"
)

func main() {
	root := "internal"
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".z") {
			return err
		}
		src, err := os.ReadFile(strings.TrimSuffix(p, ".z"))
		if err != nil {
			return err
		}
		z, err := zdata.Deflate(src)
		if err != nil {
			return err
		}
		if old, err := os.ReadFile(p); err == nil && bytes.Equal(old, z) {
			return nil
		}
		fmt.Printf("%s: %d -> %d bytes\n", p, len(src), len(z))
		return os.WriteFile(p, z, 0o644)
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "zdata:", err)
		os.Exit(1)
	}
}
