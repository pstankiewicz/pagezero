package music

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// TrackerInfo is what PageZero knows about an external tracker.
type TrackerInfo struct {
	ID   string
	Name string
	// SongExt is the extension of the tracker's own song files.
	SongExt string
	// ExportArgs is the command line of the tracker's own exporter when it
	// has one that PageZero knows ({song} and {out} stand for the files); the
	// user's settings can replace it (trackers.<id>.export_args). Empty: the
	// tracker has no command-line exporter that is known here, and the song
	// is exported from inside the tracker.
	ExportArgs []string
}

// Trackers lists the trackers.
//
// GoatTracker 2 comes with gt2reloc, a command-line program that packs a song
// and its player into a .sid file: "gt2reloc song.sng out.sid" (the output
// extension chooses the format; run with gt2reloc of GoatTracker 2.77).
// CheeseCutter 2.10 comes with ct2util: "ct2util sid song.ct -o out.sid"
// (from its manual page and source; not run). SID-Wizard has no command-line
// exporter: its SID export is the C64 program SID-Maker, and its SWMconvert
// does not make a .sid from a song; for it the user exports from the tracker
// to the project's .sid file, and PageZero rebuilds when that file has
// changed. The user can give any of them an exporter and its arguments in the
// settings.
func Trackers() []TrackerInfo {
	return []TrackerInfo{
		{ID: settings.TrackerGoatTracker, Name: "GoatTracker 2", SongExt: ".sng", ExportArgs: []string{"{song}", "{out}"}},
		{ID: settings.TrackerSIDWizard, Name: "SID-Wizard", SongExt: ".swm"},
		{ID: settings.TrackerCheeseCutter, Name: "CheeseCutter", SongExt: ".ct", ExportArgs: []string{"sid", "{song}", "-o", "{out}"}},
	}
}

// TrackerByID finds a tracker.
func TrackerByID(id string) (TrackerInfo, bool) {
	for _, t := range Trackers() {
		if t.ID == id {
			return t, true
		}
	}
	return TrackerInfo{}, false
}

// NotSetError says a program of a tracker is not set up in the user's
// settings. Program is "program" or "exporter"; the UI words it.
type NotSetError struct {
	Tracker string
	Program string
}

func (e *NotSetError) Error() string {
	return fmt.Sprintf("music: the %s of %s is not set up (trackers.%s.%s in the settings)", e.Program, e.Tracker, e.Tracker, e.Program)
}

// ErrNoExportArgs is returned when an exporter is set but the tracker has no
// known command line and the settings give none.
var ErrNoExportArgs = errors.New("music: the exporter has no arguments (trackers.<id>.export_args in the settings)")

// ExportError is a failed export; Output is what the program printed.
type ExportError struct {
	Reason string // English, for logs; the UI words Kind itself
	Output string
	Kind   ExportKind
	Err    error // the cause (ExportRun), for the UI to word
}

func (e *ExportError) Error() string { return "music: export: " + e.Reason }

// Unwrap gives the cause of a run that could not be done, so that a timeout
// or a cancel can be told from the rest.
func (e *ExportError) Unwrap() error { return e.Err }

// ExportKind says why an export failed.
type ExportKind int

const (
	ExportNoSong    ExportKind = iota // the song file does not exist
	ExportRun                         // the program could not run or was stopped (Err)
	ExportFailed                      // the program exited with an error
	ExportBadResult                   // the result is not a usable tune
	ExportNoFile                      // the program made no file
)

// ProgramFor resolves the program of a tracker from the user's settings:
// which is "program" (the tracker) or "exporter". A name without a directory
// is looked up in PATH; nothing else is ever searched.
func ProgramFor(s settings.Settings, id, which string) (string, error) {
	if f, _ := lookupObserver.Load().(func()); f != nil {
		f()
	}
	t := s.Trackers[id]
	explicit := t.Program
	if which == "exporter" {
		explicit = t.Exporter
	}
	if explicit == "" {
		return "", &NotSetError{Tracker: id, Program: which}
	}
	exe, err := settings.Resolve(explicit, "")
	if err != nil {
		return "", &NotSetError{Tracker: id, Program: which}
	}
	return exe, nil
}

// Sig is the stat of a file, to see that it changed.
type Sig struct {
	Exists bool
	Mod    time.Time
	Size   int64
}

// StatSig stats a file.
func StatSig(path string) Sig {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return Sig{}
	}
	return Sig{Exists: true, Mod: fi.ModTime(), Size: fi.Size()}
}

// Session is a running tracker started by the user.
type Session struct {
	Tracker string
	Song    string // absolute path of the song file
	// Before is the stat of the song when the tracker was started, After
	// of the tune.
	SongBefore, TuneBefore Sig
	Done                   chan struct{}
	cmd                    *exec.Cmd
}

// Start launches the tracker program with the song file as its only
// argument, in the song's folder. It does not wait; Done is closed when the
// process ends. The program is a path from the user's settings, never from a
// project, and the caller starts it only on the user's explicit command. No
// shell is involved. The song file is created empty by the tracker if it does
// not exist, so a missing song is not an error here.
func Start(exe, song, tune string) (*Session, error) { return startArgs(exe, song, tune, nil) }

// startArgs is Start with arguments in front of the song (tests).
func startArgs(exe, song, tune string, lead []string) (*Session, error) {
	if !filepath.IsAbs(exe) || !filepath.IsAbs(song) {
		return nil, errors.New("music: the tracker needs absolute paths")
	}
	args := append([]string(nil), lead...)
	if _, err := os.Stat(song); err == nil {
		args = append(args, song) // a new song: the tracker starts empty
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(song)
	s := &Session{Song: song, SongBefore: StatSig(song), TuneBefore: StatSig(tune), Done: make(chan struct{}), cmd: cmd}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	go func() {
		_ = cmd.Wait()
		close(s.Done)
	}()
	return s, nil
}

// Running reports whether the tracker process is still there.
func (s *Session) Running() bool {
	select {
	case <-s.Done:
		return false
	default:
		return true
	}
}

// SongChanged reports whether the song file was saved since the tracker
// started or since the last call to Mark.
func (s *Session) SongChanged() bool { return StatSig(s.Song) != s.SongBefore }

// TuneChanged reports whether the tune file changed (the user exported from
// inside the tracker).
func (s *Session) TuneChanged(tune string) bool { return StatSig(tune) != s.TuneBefore }

// Mark takes the current state of both files as the new reference.
func (s *Session) Mark(tune string) {
	s.SongBefore, s.TuneBefore = StatSig(s.Song), StatSig(tune)
}

// ExportTimeout bounds one export.
const ExportTimeout = 120 * time.Second

// expand replaces {song} and {out} in the arguments.
func expand(args []string, song, out string) []string {
	r := strings.NewReplacer("{song}", song, "{out}", out)
	res := make([]string, len(args))
	for i, a := range args {
		res[i] = r.Replace(a)
	}
	return res
}

// shortPath is path relative to dir when that is shorter, written so that it
// cannot be taken for an option.
func shortPath(dir, path string) string {
	rel, err := filepath.Rel(dir, path)
	if err != nil || len(rel) >= len(path) {
		return path
	}
	if strings.HasPrefix(rel, "-") {
		rel = "." + string(filepath.Separator) + rel
	}
	return rel
}

// Export runs the tracker's own exporter on the song and writes the tune to
// out (absolute paths). The exporter is started only on the user's explicit
// command, or after a save in a folder the user trusts. The tune is made in a
// temporary file next to out (same extension) and moved over out only when it
// is a valid .sid, so a failed export never leaves a broken tune behind.
func Export(ctx context.Context, s settings.Settings, id, song, out string) (string, error) {
	info, ok := TrackerByID(id)
	if !ok {
		return "", fmt.Errorf("music: unknown tracker %q", id)
	}
	exe, err := ProgramFor(s, id, "exporter")
	if err != nil {
		return "", err
	}
	args := s.Trackers[id].ExportArgs
	if len(args) == 0 {
		args = info.ExportArgs
	}
	if len(args) == 0 {
		return "", ErrNoExportArgs
	}
	if !filepath.IsAbs(song) || !filepath.IsAbs(out) {
		return "", errors.New("music: the export needs absolute paths")
	}
	if _, err := os.Stat(song); err != nil {
		return "", &ExportError{Kind: ExportNoSong, Reason: "the song file does not exist"}
	}
	tmp, err := os.CreateTemp(filepath.Dir(out), ".export-*"+filepath.Ext(out))
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpName)
	// The exporter must make the file, not find an empty one.
	_ = os.Remove(tmpName)

	// The exporter runs in the song's folder and gets short paths: gt2reloc of
	// GoatTracker 2.77 copies its arguments into buffers of 60 bytes without a
	// check and crashes on a long absolute path (found with the real program).
	dir := filepath.Dir(song)
	cmd := toolchain.Command{Path: exe, Tool: id, Dir: dir, Args: expand(args, shortPath(dir, song), shortPath(dir, tmpName))}
	res, err := toolchain.Run(ctx, toolchain.Plan{Steps: []toolchain.Command{cmd}},
		toolchain.RunOptions{Timeout: ExportTimeout, MaxOutput: 16 << 10})
	text := strings.TrimSpace(res.Output())
	if err != nil {
		return text, &ExportError{Kind: ExportRun, Err: err, Reason: err.Error(), Output: text}
	}
	if !res.OK {
		return text, &ExportError{Kind: ExportFailed, Reason: "the program failed", Output: text}
	}
	if strings.EqualFold(filepath.Ext(out), ".sid") {
		if _, err := Read(tmpName); err != nil {
			return text, &ExportError{Kind: ExportBadResult, Reason: "the result is not a usable tune: " + err.Error(), Output: text}
		}
	} else if st, err := os.Stat(tmpName); err != nil || st.Size() == 0 {
		return text, &ExportError{Kind: ExportNoFile, Reason: "the program made no file", Output: text}
	}
	if err := os.Rename(tmpName, out); err != nil {
		return text, err
	}
	return text, nil
}

var lookupObserver atomic.Value

// SetLookupObserver registers f, called at the start of every ProgramFor (a
// file stat or a PATH search), so a test can see which goroutine does the
// lookup. It returns a function that removes it.
func SetLookupObserver(f func()) (restore func()) {
	lookupObserver.Store(f)
	return func() { lookupObserver.Store(func() {}) }
}
