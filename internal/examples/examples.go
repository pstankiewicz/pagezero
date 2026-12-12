// Package examples holds the example library of the Help menu: small,
// commented, runnable projects that each teach one technique.
//
// The catalogue (data/catalogue.toml) and each example (data/<id>.txt, a
// pack of files, each introduced by a line "=== path") are stored deflated,
// like the other embedded text (see package zdata; run go run ./tools/zdata
// after editing). An example is parsed only when it is asked for. Extracting
// an example never overwrites anything and never leaves the target folder.
package examples

import (
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"

	"pagezero/internal/project"
	"pagezero/internal/zdata"
)

//go:embed data/*.z data/shots
var dataFS embed.FS

// ShotName is the file name of an example's screenshot in data/shots.
func ShotName(id string) string { return id + ".png" }

// Shot returns the PNG screenshot of an example (made by go run
// ./tools/encshots -examples), false when it has none. The images are
// palettized PNGs, already compressed, so they are embedded as they are.
func Shot(id string) ([]byte, bool) {
	if id == "" || strings.ContainsAny(id, "/\\") {
		return nil, false
	}
	b, err := dataFS.ReadFile("data/shots/" + ShotName(id))
	return b, err == nil
}

// Limits on what the data can hold.
const (
	MaxFiles    = 32
	MaxFileSize = 64 << 10
)

// ErrNotEmpty is returned when the target folder holds something already.
var ErrNotEmpty = errors.New("the folder is not empty")

// Example is one entry of the catalogue.
type Example struct {
	ID       string   `toml:"id"`
	Machine  string   `toml:"machine"`  // "c64", "x16", "plus4", "vic20"
	Language string   `toml:"language"` // "asm", "basic", "sbasic", "c", "forth", ...
	Topics   []string `toml:"topics"`
	Needs    string   `toml:"needs"` // the external program or image, "" for none
	Main     string   `toml:"main"`  // the source to preview
	TitleEN  string   `toml:"title_en"`
	TitlePL  string   `toml:"title_pl"`
	DescEN   string   `toml:"desc_en"`
	DescPL   string   `toml:"desc_pl"`
}

// Title returns the title in lang ("pl" or anything else for English).
func (e Example) Title(lang string) string {
	if lang == "pl" {
		return e.TitlePL
	}
	return e.TitleEN
}

// Desc returns the description in lang.
func (e Example) Desc(lang string) string {
	if lang == "pl" {
		return e.DescPL
	}
	return e.DescEN
}

// File is one file of an example.
type File struct {
	Path string // project-relative, with slashes
	Data []byte
}

var (
	once sync.Once
	list []Example
	lerr error
)

func load() {
	z, err := dataFS.ReadFile("data/catalogue.toml.z")
	if err != nil {
		lerr = err
		return
	}
	b, err := zdata.Inflate(z)
	if err != nil {
		lerr = err
		return
	}
	var c struct {
		Example []Example `toml:"example"`
	}
	if _, err := toml.Decode(string(b), &c); err != nil {
		lerr = err
		return
	}
	list = c.Example
}

// All lists the examples in the order of the catalogue.
func All() []Example {
	once.Do(load)
	return append([]Example(nil), list...)
}

// Get finds an example by ID.
func Get(id string) (Example, bool) {
	for _, e := range All() {
		if e.ID == id {
			return e, true
		}
	}
	return Example{}, false
}

// Err reports a problem with the embedded catalogue (a bug, tested).
func Err() error { once.Do(load); return lerr }

// Machines, Languages and Topics list the values in use, sorted, for the
// filters of the window.
func Machines() []string  { return distinct(func(e Example) []string { return []string{e.Machine} }) }
func Languages() []string { return distinct(func(e Example) []string { return []string{e.Language} }) }
func Topics() []string    { return distinct(func(e Example) []string { return e.Topics }) }

func distinct(f func(Example) []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, e := range All() {
		for _, v := range f(e) {
			if !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	sort.Strings(out)
	return out
}

// Files returns the files of an example, in a fixed order. Every path is
// checked with the rules of project files.
func Files(id string) ([]File, error) {
	if _, ok := Get(id); !ok {
		return nil, fmt.Errorf("unknown example %q", id)
	}
	z, err := dataFS.ReadFile("data/" + id + ".txt.z")
	if err != nil {
		return nil, err
	}
	b, err := zdata.Inflate(z)
	if err != nil {
		return nil, err
	}
	return parsePack(string(b))
}

func parsePack(s string) ([]File, error) {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var out []File
	var cur *File
	var body strings.Builder
	flush := func() {
		if cur != nil {
			cur.Data = []byte(body.String())
			out = append(out, *cur)
		}
		body.Reset()
	}
	for _, line := range strings.SplitAfter(s, "\n") {
		if p, ok := strings.CutPrefix(strings.TrimRight(line, "\n"), "=== "); ok {
			flush()
			if err := project.CheckRelPath(p); err != nil {
				return nil, fmt.Errorf("example file %q: %w", p, err)
			}
			cur = &File{Path: p}
			continue
		}
		if cur == nil {
			if strings.TrimSpace(line) != "" {
				return nil, errors.New("text before the first file")
			}
			continue
		}
		body.WriteString(line)
	}
	flush()
	if len(out) == 0 || len(out) > MaxFiles {
		return nil, fmt.Errorf("an example has 1 to %d files", MaxFiles)
	}
	for _, f := range out {
		if len(f.Data) > MaxFileSize {
			return nil, fmt.Errorf("%s is over %d bytes", f.Path, MaxFileSize)
		}
	}
	return out, nil
}

// Extract writes the example into dir, which must not exist or be empty.
// A .gitignore is not added. Nothing is overwritten; on a failure what was
// made is removed again.
func Extract(id, dir string) error {
	fl, err := Files(id)
	if err != nil {
		return err
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return err
	}
	var made []string
	created := false // dir itself was made by this call
	undo := func() {
		if created {
			_ = os.RemoveAll(dir)
			return
		}
		for i := len(made) - 1; i >= 0; i-- {
			_ = os.Remove(made[i])
		}
	}
	switch ents, err := os.ReadDir(dir); {
	case err == nil:
		if len(ents) > 0 {
			return ErrNotEmpty
		}
	case errors.Is(err, os.ErrNotExist):
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		created = true
	default:
		return err
	}
	for _, f := range fl {
		p := filepath.Join(dir, filepath.FromSlash(f.Path))
		if !project.Inside(dir, p) {
			undo()
			return fmt.Errorf("example %s: %q leaves the folder", id, f.Path)
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			undo()
			return err
		}
		fh, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err == nil {
			_, err = fh.Write(f.Data)
			if cerr := fh.Close(); err == nil {
				err = cerr
			}
			made = append(made, p)
		}
		if err != nil {
			undo()
			return err
		}
	}
	return nil
}
