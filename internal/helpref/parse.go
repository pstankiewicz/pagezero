package helpref

import "strings"

// The data files are line oriented, read by a hand-written scanner:
//
//	# a comment
//	= key, alias, alias        starts an entry (all names lower case)
//	syn: text                  the syntax, one line
//	title.en: text             a short title (only where no locale has it)
//	en: text                   what it does, one paragraph, in English
//	pl: text                   the same in Polish
//	err.en: text               common errors and pitfalls
//	err.pl: text
//	ex:                        the example; the lines that follow start
//	  10 print "hi"            with two spaces (removed)
//
// A line that starts with "@" in the file header (before the first entry)
// sets a label: "@mode.en: Mode".

// Limits that bound what a data file can make the parser keep.
const (
	maxEntries  = 4000
	maxLineLen  = 4000
	maxExample  = 40
	maxKeysPerE = 12
)

// entry is one page of the reference.
type entry struct {
	keys   []string
	syntax string
	title  map[string]string // by language
	text   map[string]string
	errs   map[string]string
	ex     []string
}

// file is a parsed data file.
type file struct {
	labels  map[string]string // "mode.en" -> "Mode"
	entries []*entry
	index   map[string]*entry
}

// parse reads a data file. Unknown lines are ignored, so a newer data file
// does not break an older reader; every list is capped.
func parse(src string) *file {
	f := &file{labels: map[string]string{}, index: map[string]*entry{}}
	var cur *entry
	inEx := false
	for len(src) > 0 {
		var line string
		if i := strings.IndexByte(src, '\n'); i >= 0 {
			line, src = src[:i], src[i+1:]
		} else {
			line, src = src, ""
		}
		line = strings.TrimRight(line, "\r")
		if len(line) > maxLineLen {
			line = line[:maxLineLen]
		}
		if inEx {
			if strings.HasPrefix(line, "  ") || line == "" {
				if cur != nil && len(cur.ex) < maxExample {
					if line == "" {
						cur.ex = append(cur.ex, "")
					} else {
						cur.ex = append(cur.ex, line[2:])
					}
				}
				continue
			}
			inEx = false
			trimEx(cur)
		}
		switch {
		case line == "" || line[0] == '#':
		case line[0] == '=':
			if len(f.entries) >= maxEntries {
				return f
			}
			cur = &entry{title: map[string]string{}, text: map[string]string{}, errs: map[string]string{}}
			for _, k := range strings.Split(line[1:], ",") {
				k = strings.ToLower(strings.TrimSpace(k))
				if k != "" && len(cur.keys) < maxKeysPerE {
					cur.keys = append(cur.keys, k)
					if _, dup := f.index[k]; !dup {
						f.index[k] = cur
					}
				}
			}
			f.entries = append(f.entries, cur)
		case line[0] == '@':
			if k, v, ok := strings.Cut(line[1:], ":"); ok {
				f.labels[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		case cur == nil:
		default:
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			v = strings.TrimSpace(v)
			switch k {
			case "syn":
				cur.syntax = v
			case "en", "pl":
				cur.text[k] = v
			case "err.en", "err.pl":
				cur.errs[k[4:]] = v
			case "title.en", "title.pl":
				cur.title[k[6:]] = v
			case "ex":
				inEx = true
			}
		}
	}
	trimEx(cur)
	return f
}

// trimEx drops the blank lines that end an example.
func trimEx(e *entry) {
	for e != nil && len(e.ex) > 0 && e.ex[len(e.ex)-1] == "" {
		e.ex = e.ex[:len(e.ex)-1]
	}
}

// label returns a label of the header in a language, English when missing.
func (f *file) label(name, lang string) string {
	if v := f.labels[name+"."+lang]; v != "" {
		return v
	}
	return f.labels[name+".en"]
}

// pick returns the text in lang, English when there is none.
func pick(m map[string]string, lang string) string {
	if v := m[lang]; v != "" {
		return v
	}
	return m["en"]
}
