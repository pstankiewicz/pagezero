package project

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/fsutil"
	"pagezero/internal/settings"
)

// Music is a tune of the project: a .sid file that is part of the program,
// and optionally the song of an external tracker it is made from.
//
//	[[music]]
//	name = "title"                  # default: the file name without its extension
//	file = "music/title.sid"        # the tune; the memory map shows it
//	song = "music/title.sng"        # optional: the tracker's own file
//	tracker = "goattracker"         # goattracker, sidwizard or cheesecutter
//
// A tracker is named by its ID only; its programs are in the user's settings.
// The tracker exports the tune to file, so file may not exist before the
// first export.
type Music struct {
	Name    string `toml:"name"`
	File    string `toml:"file"`
	Song    string `toml:"song"`
	Tracker string `toml:"tracker"`
}

// MaxMusic bounds the tunes of a project.
const MaxMusic = 64

// SongExtensions are the file extensions of each tracker's song files.
var SongExtensions = map[string][]string{
	settings.TrackerGoatTracker:  {".sng"},
	settings.TrackerSIDWizard:    {".swm"},
	settings.TrackerCheeseCutter: {".ct"},
}

// Issue keys of the music fields; the UI translates them (Arg is the value).
const (
	KeyMusicMany    = "prj_music_many"
	KeyMusicName    = "prj_music_name"
	KeyMusicDup     = "prj_music_dup"
	KeyMusicFile    = "prj_music_file"
	KeyMusicTracker = "prj_music_tracker"
	KeyMusicSong    = "prj_music_song"
	KeyMusicSongExt = "prj_music_song_ext"
	KeyMusicNoSong  = "prj_music_no_song"
)

// checkMusic validates the music entries and fills in the names.
func checkMusic(list []Music, root string, fold bool, add addFunc, addErr func(field string, err error)) {
	if len(list) > MaxMusic {
		add("music", KeyMusicMany, fmt.Sprint(MaxMusic), "too many music entries (limit %d)", MaxMusic)
		return
	}
	for i := range list {
		m := &list[i]
		field := fmt.Sprintf("music[%d]", i)
		if m.File == "" {
			add(field+".file", KeyMusicFile, "", "the tune file is required")
		} else if _, err := resolveIn(root, m.File, fold); err != nil {
			addErr(field+".file", err)
		} else if !strings.EqualFold(filepath.Ext(m.File), ".sid") {
			add(field+".file", KeyMusicFile, fmt.Sprintf("%q", m.File), "the tune must be a .sid file")
		}
		if m.Name == "" && m.File != "" {
			base := m.File[strings.LastIndexByte(m.File, '/')+1:]
			m.Name = strings.TrimSuffix(base, filepath.Ext(base))
		}
		if !validName(m.Name, 64, " ") {
			add(field+".name", KeyMusicName, fmt.Sprintf("%q", m.Name), "invalid music name %q", m.Name)
		}
		for j := 0; j < i; j++ {
			if samePath(list[j].File, m.File, fold) {
				add(field+".file", KeyMusicDup, fmt.Sprintf("%q", m.File), "the tune %q is listed twice", m.File)
			} else if samePath(list[j].Name, m.Name, fold) {
				add(field+".name", KeyMusicDup, fmt.Sprintf("%q", m.Name), "duplicate music name %q", m.Name)
			}
		}
		switch {
		case m.Tracker == "" && m.Song == "":
		case m.Tracker == "":
			add(field+".tracker", KeyMusicTracker, "", "a song needs a tracker (%s)", strings.Join(settings.TrackerIDs(), ", "))
		case !settings.KnownTracker(m.Tracker):
			add(field+".tracker", KeyMusicTracker, fmt.Sprintf("%q", m.Tracker), "unknown tracker %q (%s)", m.Tracker, strings.Join(settings.TrackerIDs(), ", "))
		case m.Song == "":
			add(field+".song", KeyMusicNoSong, "", "a tracker needs the song file it edits")
		}
		if m.Song != "" {
			if _, err := resolveIn(root, m.Song, fold); err != nil {
				addErr(field+".song", err)
			} else if exts := SongExtensions[m.Tracker]; len(exts) > 0 {
				ok := false
				for _, e := range exts {
					ok = ok || strings.EqualFold(filepath.Ext(m.Song), e)
				}
				if !ok {
					add(field+".song", KeyMusicSongExt, strings.Join(exts, ", "), "a %s song file ends in %s", m.Tracker, strings.Join(exts, ", "))
				}
			}
			if samePath(m.Song, m.File, fold) {
				add(field+".song", KeyMusicSong, "", "the song and the tune are the same file")
			}
		}
	}
}

// MusicByFile returns the music entry of a tune file, matched the way the OS
// matches file names.
func (p *Project) MusicByFile(rel string) (*Music, bool) {
	fold := FoldCase()
	for i := range p.Music {
		if samePath(p.Music[i].File, rel, fold) {
			return &p.Music[i], true
		}
	}
	return nil, false
}

// ErrMusicExists is returned by AddMusic for a tune that is listed already.
var ErrMusicExists = errors.New("project: the tune is already in the project file")

// musicBlock is the text of an entry.
func musicBlock(m Music) string {
	var b strings.Builder
	b.WriteString("\n[[music]]\n")
	if m.Name != "" {
		fmt.Fprintf(&b, "name = %s\n", tomlString(m.Name))
	}
	fmt.Fprintf(&b, "file = %s\n", tomlString(m.File))
	if m.Song != "" {
		fmt.Fprintf(&b, "song = %s\n", tomlString(m.Song))
	}
	if m.Tracker != "" {
		fmt.Fprintf(&b, "tracker = %s\n", tomlString(m.Tracker))
	}
	return b.String()
}

func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, "\\u%04X", r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// AddMusic appends an entry to the project file of the folder root and
// writes it back. The text before it is kept as it is (comments and all).
// The result must load again as a valid project; if it does not, nothing is
// written. It returns ErrMusicExists when the tune is listed already.
func AddMusic(root string, m Music) error {
	return editFile(root, func(text string, p *Project) (string, error) {
		if _, ok := p.MusicByFile(m.File); ok {
			return "", ErrMusicExists
		}
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		return text + musicBlock(m), nil
	})
}

// SetMusicFile makes the entry whose file is old point to the new file. It
// edits the text of that entry only.
func SetMusicFile(root, old, newFile string) error {
	return editFile(root, func(text string, p *Project) (string, error) {
		if _, ok := p.MusicByFile(old); !ok {
			return "", errors.New("project: no such tune in the project file")
		}
		lines := strings.SplitAfter(text, "\n")
		inMusic, done := false, false
		for i, l := range lines {
			t := strings.TrimSpace(l)
			switch {
			case strings.HasPrefix(t, "["):
				inMusic = t == "[[music]]"
			case inMusic && !done && strings.HasPrefix(t, "file"):
				k := strings.IndexByte(t, '=')
				if k < 0 || strings.TrimSpace(t[:k]) != "file" {
					continue
				}
				val := strings.TrimSpace(t[k+1:])
				if h := strings.Index(val, "#"); h > 0 && strings.HasSuffix(strings.TrimSpace(val[:h]), `"`) {
					val = strings.TrimSpace(val[:h])
				}
				if val != tomlString(old) && val != "'"+old+"'" {
					continue
				}
				eol := ""
				if strings.HasSuffix(l, "\r\n") {
					eol = "\r\n"
				} else if strings.HasSuffix(l, "\n") {
					eol = "\n"
				}
				lines[i] = "file = " + tomlString(newFile) + eol
				done = true
			}
		}
		if !done {
			return "", errors.New("project: the entry of the tune could not be found in the text")
		}
		return strings.Join(lines, ""), nil
	})
}

// editFile reads the project file, lets fn change the text and writes it
// back atomically when the new text is a valid project.
func editFile(root string, fn func(text string, p *Project) (string, error)) error {
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	name := filepath.Join(abs, FileName)
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	f.Close()
	if err != nil {
		return err
	}
	if len(data) > MaxFileSize {
		return fmt.Errorf("project: %s is larger than %d bytes", FileName, MaxFileSize)
	}
	p, err := Parse(data, abs)
	if err != nil {
		return err
	}
	out, err := fn(string(data), p)
	if err != nil {
		return err
	}
	if len(out) > MaxFileSize {
		return fmt.Errorf("project: %s would be larger than %d bytes", FileName, MaxFileSize)
	}
	if _, err := Parse([]byte(out), abs); err != nil {
		return err
	}
	if bytes.Equal([]byte(out), data) {
		return nil
	}
	tmp, err := fsutil.CreateTemp(abs, ".pagezero-*.tmp", name)
	if err != nil {
		return err
	}
	tn := tmp.Name()
	_, werr := tmp.WriteString(out)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		_ = os.Remove(tn)
		return werr
	}
	if err := os.Rename(tn, name); err != nil {
		_ = os.Remove(tn)
		return err
	}
	return nil
}
