package encyclopedia

import (
	"bufio"
	"bytes"
	"compress/flate"
	"embed"
	"io"
	"io/fs"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"pagezero/internal/zdata"
)

//go:embed data/*.txt.z data/shots
var dataFS embed.FS

// Catalogue is the loaded encyclopedia: the entries, their screenshots and
// the search index.
type Catalogue struct {
	entries []*Entry
	byID    map[string]*Entry
	shots   func(name string) ([]byte, bool)
	index   *Index
	errs    []error // entries that could not be read (a bug, tested)
}

// NewCatalogue makes a catalogue of parsed entries, sorted by their order.
// shots returns the PNG of a screenshot ("<id>-<step>.png") and may be nil.
// The UI tests make one from synthetic entries.
func NewCatalogue(es []*Entry, shots func(name string) ([]byte, bool)) *Catalogue {
	es = append([]*Entry(nil), es...)
	sort.SliceStable(es, func(i, j int) bool {
		if es[i].Order != es[j].Order {
			return es[i].Order < es[j].Order
		}
		return es[i].ID < es[j].ID
	})
	c := &Catalogue{entries: es, byID: make(map[string]*Entry, len(es)), shots: shots}
	for _, e := range es {
		c.byID[e.ID] = e
	}
	if c.shots == nil {
		c.shots = func(string) ([]byte, bool) { return nil, false }
	}
	c.index = buildIndex(es)
	return c
}

// All lists the entries in their order.
func (c *Catalogue) All() []*Entry { return c.entries }

// Get finds an entry by ID.
func (c *Catalogue) Get(id string) *Entry { return c.byID[id] }

// Title returns the title of an entry in lang, "" when there is none.
func (c *Catalogue) Title(id, lang string) string {
	if e := c.byID[id]; e != nil {
		return e.Title.In(lang)
	}
	return ""
}

// Shot returns the PNG of a step's screenshot.
func (c *Catalogue) Shot(id, step string) ([]byte, bool) {
	return c.shots(ShotName(id, step))
}

// ShotName is the file name of a step's screenshot in data/shots.
func ShotName(id, step string) string { return id + "-" + step + ".png" }

// Tags lists the tags in use, sorted.
func (c *Catalogue) Tags() []string {
	seen := map[string]bool{}
	var out []string
	for _, e := range c.entries {
		for _, t := range e.Tags {
			if !seen[t] {
				seen[t] = true
				out = append(out, t)
			}
		}
	}
	sort.Strings(out)
	return out
}

// Errs lists the entries that could not be read.
func (c *Catalogue) Errs() []error { return c.errs }

var (
	loadOnce sync.Once
	loaded   *Catalogue
	loads    atomic.Int32 // how many times the embedded data was parsed (tests)
)

// Loaded reports whether Load has run: the tests check that nothing is
// parsed before the window opens.
func Loaded() bool { return loads.Load() > 0 }

// Loads counts how many times the embedded data was parsed; tests compare it
// before and after, because another test may already have loaded it.
func Loads() int { return int(loads.Load()) }

// Load parses the embedded entries and builds the index, once.
func Load() *Catalogue {
	loadOnce.Do(func() {
		loads.Add(1)
		var es []*Entry
		var errs []error
		for _, name := range entryFiles() {
			z, err := dataFS.ReadFile("data/" + name)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			b, err := zdata.Inflate(z)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			e, err := Parse(string(b))
			if err != nil {
				errs = append(errs, err)
				continue
			}
			es = append(es, e)
		}
		loaded = NewCatalogue(es, func(name string) ([]byte, bool) {
			b, err := dataFS.ReadFile("data/shots/" + name)
			return b, err == nil
		})
		loaded.errs = errs
	})
	return loaded
}

// entryFiles lists the embedded entry files, sorted.
func entryFiles() []string {
	ents, _ := fs.ReadDir(dataFS, "data")
	var out []string
	for _, d := range ents {
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".txt.z") {
			out = append(out, d.Name())
		}
	}
	return out
}

var (
	hdrOnce sync.Once
	headers []Header
)

// Headers returns the metadata of every entry without loading the
// encyclopedia: each file is inflated only up to its first section. F1 uses
// it for the "In the encyclopedia" list.
func Headers() []Header {
	hdrOnce.Do(func() {
		for _, name := range entryFiles() {
			z, err := dataFS.ReadFile("data/" + name)
			if err != nil {
				continue
			}
			if h, err := readHeader(z); err == nil && h.ID != "" {
				headers = append(headers, h)
			}
		}
		sort.SliceStable(headers, func(i, j int) bool { return headers[i].Order < headers[j].Order })
	})
	return headers
}

// readHeader inflates a compressed entry up to its first section.
func readHeader(z []byte) (Header, error) {
	r := flate.NewReader(bytes.NewReader(z))
	defer r.Close()
	sc := bufio.NewScanner(io.LimitReader(r, MaxEntrySize))
	sc.Buffer(make([]byte, 0, 4096), 64<<10)
	h, _, err := scanHeader(func() (string, bool) {
		if !sc.Scan() {
			return "", false
		}
		return sc.Text(), true
	})
	return h, err
}

// RelatedToAddress lists the entries whose metadata names an address.
func RelatedToAddress(addr int) []Header {
	var out []Header
	for _, h := range Headers() {
		for _, r := range h.Addresses {
			if r.Has(addr) {
				out = append(out, h)
				break
			}
		}
	}
	return out
}

// RelatedToMnemonic lists the entries whose metadata names a mnemonic.
func RelatedToMnemonic(m string) []Header {
	m = strings.ToLower(strings.TrimSpace(m))
	var out []Header
	for _, h := range Headers() {
		for _, x := range h.Mnemonics {
			if x == m {
				out = append(out, h)
				break
			}
		}
	}
	return out
}
