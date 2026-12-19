package ide

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"pagezero/internal/fsutil"
	"pagezero/internal/walkguard"
)

// Limits of the project file index.
const (
	MaxIndexFiles = 20000
	maxIndexDepth = walkguard.MaxDepth
)

// FileIndex is the list of files for quick open. It is built once, off the
// UI goroutine, and capped; Files is safe to call while it is being built.
type FileIndex struct {
	mu        sync.Mutex
	files     []string // slash paths relative to Root
	done      bool
	truncated bool
	refused   bool
	started   bool
	Root      string
}

// Start builds the index in a goroutine (once) and calls done when it is
// ready. dim lists absolute folders left out (the build output).
func (x *FileIndex) Start(root string, dim map[string]bool, done func()) {
	x.mu.Lock()
	if x.started {
		x.mu.Unlock()
		return
	}
	x.started = true
	x.Root = root
	if walkguard.Refused(root) {
		// A home folder or a disk root is not walked (see walkguard).
		x.refused, x.done = true, true
		x.mu.Unlock()
		if done != nil {
			done()
		}
		return
	}
	x.mu.Unlock()
	go func() {
		defer func() {
			if recover() != nil {
				x.mu.Lock()
				x.done = true
				x.mu.Unlock()
			}
			if done != nil {
				done()
			}
		}()
		files, trunc := scanFiles(root, dim)
		x.mu.Lock()
		x.files, x.truncated, x.done = files, trunc, true
		x.mu.Unlock()
	}()
}

// Files returns the indexed paths (sorted) and whether the index is
// complete. The slice must not be changed.
func (x *FileIndex) Files() (files []string, done, truncated bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.files, x.done, x.truncated
}

// Refused reports whether the root is too large to index (a home folder or a
// disk root), so the index stays empty.
func (x *FileIndex) Refused() bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.refused
}

// Started reports whether Start was called.
func (x *FileIndex) Started() bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.started
}

// scanFiles walks root breadth-first, so a cap cuts the deepest files first.
// It skips version-control folders, dependencies and dim folders, and does
// not follow symbolic links.
func scanFiles(root string, dim map[string]bool) ([]string, bool) {
	if walkguard.Refused(root) {
		return nil, true
	}
	type item struct {
		dir   string
		depth int
	}
	var out []string
	queue := []item{{root, 0}}
	for dirs := 0; len(queue) > 0; dirs++ {
		if dirs >= walkguard.MaxDirs {
			sort.Strings(out)
			return out, true
		}
		it := queue[0]
		queue = queue[1:]
		des, err := os.ReadDir(it.dir)
		if err != nil {
			continue
		}
		for _, de := range des {
			name := de.Name()
			p := filepath.Join(it.dir, name)
			switch {
			case de.IsDir():
				if walkguard.SkipTree[name] || skipped[name] || dim[p] || it.depth+1 > maxIndexDepth || walkguard.Skip(root, p) {
					continue
				}
				queue = append(queue, item{p, it.depth + 1})
			case de.Type()&fs.ModeSymlink != 0, !de.Type().IsRegular():
				continue
			default:
				if skipped[name] || fsutil.IsLeftoverName(name) {
					continue
				}
				if len(out) >= MaxIndexFiles {
					sort.Strings(out)
					return out, true
				}
				out = append(out, filepath.ToSlash(strings.TrimPrefix(p, root+string(filepath.Separator))))
			}
		}
	}
	sort.Strings(out)
	return out, false
}
