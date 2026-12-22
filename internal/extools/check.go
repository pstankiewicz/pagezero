package extools

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"pagezero/internal/settings"
	"pagezero/internal/vicerom"
)

// Status is what a check found.
type Status uint8

const (
	// Missing: not set and not found.
	Missing Status = iota
	// Found: there and working.
	Found
	// Old: there, but older than Tool.MinVersion.
	Old
	// Broken: set (or found) but it does not work: not a file, too big, not
	// executable, or it does not answer like the tool.
	Broken
)

// State is the result of checking one tool.
type State struct {
	Tool    Tool
	Status  Status
	Path    string // what was found ("" when missing)
	Version string // "" when unknown
	// Set is true when the path comes from the settings file.
	Set bool
	// Unsaved is true when the path was found in a package manager's
	// folder outside PATH; saving it makes the builds use it.
	Unsaved bool
	// Detail is a short English reason for Broken, or the first line of the
	// program's own output. The window does not show it as it is: it shows a
	// sentence of Code and keeps Detail in a tooltip.
	Detail string
	// Code names the reason for Broken (the Problem* constants); the window
	// maps it to a translated sentence with the next step.
	Code string
}

// The reasons a tool is Broken (State.Code).
const (
	ProblemNotAbsolute = "not_absolute" // the path does not start at a root
	ProblemUnreadable  = "unreadable"   // the file cannot be read
	ProblemNotFile     = "not_file"     // it is not a file
	ProblemTooLarge    = "too_large"    // the file is too large
	ProblemEmpty       = "empty"        // the file is empty
	ProblemNotFolder   = "not_folder"   // it is not a folder
	ProblemNoMarker    = "no_marker"    // the folder lacks the marker (Detail names it)
	ProblemNoKernal    = "no_kernal"    // VICE has no KERNAL ROM
	ProblemNotRunnable = "not_runnable" // the program is not there or cannot be started
	ProblemOutput      = "output"       // the program ran and said something else (Detail)
	ProblemExec        = "exec_failed"  // the program did not start (Detail is the error)
)

// MaxDetail caps the program output kept in State.Detail, in bytes.
const MaxDetail = 200

// MaxProbeOutput caps what a version probe keeps of a program's output.
const MaxProbeOutput = 8 << 10

// RunFunc runs a program with arguments and returns its combined output,
// capped at MaxProbeOutput bytes. Tests replace it.
type RunFunc func(ctx context.Context, path string, args []string) (string, error)

// Env is what Check needs from the outside.
type Env struct {
	Settings settings.Settings
	// Run runs a probe; nil means RunProbe.
	Run RunFunc
	// GOOS selects the SearchAfter folders; "" means runtime.GOOS.
	GOOS string
}

// SettingValue returns the value of a path setting ("" when not set).
func SettingValue(s settings.Settings, key Setting) string {
	k := string(key)
	i := strings.LastIndexByte(k, '.')
	if i < 0 {
		return ""
	}
	table, name := k[:i], k[i+1:]
	switch {
	case table == "tools":
		t := s.Tools
		switch name {
		case "acme":
			return t.Acme
		case "64tass":
			return t.Tass64
		case "kickass_jar":
			return t.KickAssJar
		case "java":
			return t.Java
		case "ca65":
			return t.Ca65
		case "ld65":
			return t.Ld65
		case "cl65":
			return t.Cl65
		case "cc65":
			return t.CC65
		case "cc65_home":
			return t.CC65Home
		case "oscar64":
			return t.Oscar64
		case "llvm_mos":
			return t.LLVMMOS
		case "dasm":
			return t.Dasm
		case "clangd":
			return t.Clangd
		case "git":
			return t.Git
		case "prog8c":
			return t.Prog8c
		case "trse":
			return t.Trse
		case "mospeed_jar":
			return t.MoSpeedJar
		case "sidreloc":
			return t.Sidreloc
		case "exomizer":
			return t.Exomizer
		case "tscrunch":
			return t.TSCrunch
		case "dali":
			return t.Dali
		case "zx0":
			return t.ZX0
		case "d64copy":
			return t.D64Copy
		case "cbmctrl":
			return t.CbmCtrl
		case "spindle":
			return t.Spindle
		}
	case table == "vice":
		return s.Vice[name]
	case table == "dialects":
		return s.Dialects[name]
	case table == "images":
		return s.Images[name]
	case table == "sid" && name == "hvsc_path":
		return s.SID.HVSCPath
	case strings.HasPrefix(table, "trackers."):
		tr := s.Trackers[strings.TrimPrefix(table, "trackers.")]
		if name == "program" {
			return tr.Program
		}
		if name == "exporter" {
			return tr.Exporter
		}
	}
	return ""
}

// Check finds and checks one tool. It may run the tool's version probe
// (with a time limit), so call it off the UI goroutine.
func Check(ctx context.Context, t Tool, env Env) State {
	st := State{Tool: t}
	value := SettingValue(env.Settings, t.Setting)
	st.Set = value != ""
	goos := env.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	switch {
	case t.Probe.Kind == ProbeROM:
		return checkROM(st, env.Settings)
	case t.Kind == KindFolder:
		return checkFolder(st, value)
	case t.Kind == KindJar, t.Kind == KindFile:
		return checkFile(st, value, t.Probe.MaxSize)
	}
	if strings.EqualFold(filepath.Ext(value), ".jar") {
		return checkFile(st, value, maxJar) // prog8c may be its jar; a jar is never run to look at it
	}
	// A program: the setting, else PATH and the usual folders, else the
	// folders a package manager uses outside PATH.
	p, err := settings.Resolve(value, t.Program)
	if err != nil && value == "" && t.Program != "" {
		if q, ok := searchAfter(t, goos); ok {
			p, err, st.Unsaved = q, nil, true
		}
	}
	if err != nil {
		if value == "" {
			return st // Missing
		}
		st.Status, st.Path, st.Detail, st.Code = Broken, value, err.Error(), ProblemNotRunnable
		return st
	}
	st.Path = p
	if t.Probe.Kind != ProbeExec {
		st.Status = Found
		return st
	}
	run := env.Run
	if run == nil {
		run = RunProbe
	}
	timeout := t.Probe.Timeout
	if timeout <= 0 {
		timeout = DefaultProbeTimeout
	}
	pctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := run(pctx, p, t.Probe.Args)
	if len(out) > MaxProbeOutput {
		out = out[:MaxProbeOutput]
	}
	if t.Probe.Parse != nil {
		st.Version = t.Probe.Parse(out)
	}
	var exitErr *exec.ExitError
	switch {
	case st.Version != "":
	case !t.Probe.NeedVersion && (err == nil || errors.As(err, &exitErr)):
		// It ran and said no version we know; still the program.
		st.Status = Found
		return st
	default:
		st.Status = Broken
		st.Detail, st.Code = capDetail(firstLine(out)), ProblemOutput
		if st.Detail == "" {
			st.Code = ProblemExec
			if err != nil {
				st.Detail = capDetail(err.Error())
			}
		}
		return st
	}
	st.Status = Found
	if t.MinVersion != "" && CompareVersions(st.Version, t.MinVersion) < 0 {
		st.Status = Old
	}
	return st
}

func checkFile(st State, value string, max int64) State {
	if value == "" {
		return st
	}
	st.Path = value
	if !filepath.IsAbs(value) {
		st.Status, st.Detail, st.Code = Broken, "the path is not absolute", ProblemNotAbsolute
		return st
	}
	fi, err := os.Stat(value)
	switch {
	case err != nil:
		st.Status, st.Detail, st.Code = Broken, "the file cannot be read", ProblemUnreadable
	case !fi.Mode().IsRegular():
		st.Status, st.Detail, st.Code = Broken, "not a file", ProblemNotFile
	case max > 0 && fi.Size() > max:
		st.Status, st.Detail, st.Code = Broken, "the file is too large", ProblemTooLarge
	case fi.Size() == 0:
		st.Status, st.Detail, st.Code = Broken, "the file is empty", ProblemEmpty
	default:
		st.Status = Found
	}
	return st
}

func checkFolder(st State, value string) State {
	if value == "" {
		return st
	}
	st.Path = value
	fi, err := os.Stat(value)
	if err != nil || !fi.IsDir() || !filepath.IsAbs(value) {
		st.Status, st.Detail, st.Code = Broken, "not a folder", ProblemNotFolder
		return st
	}
	m := st.Tool.Probe.Marker
	if m == "" {
		st.Status = Found
		return st
	}
	if _, err := os.Stat(filepath.Join(value, m)); err == nil {
		st.Status = Found
		return st
	}
	// The parent of the collection (the folder that holds C64Music).
	entries, err := os.ReadDir(value)
	if err == nil {
		for i, e := range entries {
			if i >= 256 {
				break
			}
			if e.IsDir() {
				if _, err := os.Stat(filepath.Join(value, e.Name(), m)); err == nil {
					st.Status = Found
					return st
				}
			}
		}
	}
	st.Status, st.Detail, st.Code = Broken, "no "+m+" folder in it", ProblemNoMarker
	return st
}

func checkROM(st State, s settings.Settings) State {
	exe, err := s.ViceProgram("c64", "x64sc")
	if err != nil {
		return st // no VICE, so no ROMs
	}
	st.Path = exe
	if _, err := vicerom.Find(exe, vicerom.Kernal); err != nil {
		st.Status, st.Detail, st.Code = Broken, "the KERNAL ROM is not in this VICE installation", ProblemNoKernal
		return st
	}
	st.Status = Found
	return st
}

// searchAfter looks for the program in the folders the recipes of goos
// name (package manager folders outside PATH).
func searchAfter(t Tool, goos string) (string, bool) {
	name := t.Program
	if goos == "windows" && filepath.Ext(name) == "" {
		name += ".exe"
	}
	for _, r := range t.RecipesFor(goos) {
		for _, pat := range r.SearchAfter {
			for _, dir := range ExpandSearch(pat) {
				p := filepath.Join(dir, name)
				if q, err := settings.Resolve(p, ""); err == nil {
					return q, true
				}
			}
		}
	}
	return "", false
}

// ExpandSearch turns a SearchAfter pattern into existing folders: $HOME,
// %LOCALAPPDATA%, %ProgramFiles% and %USERPROFILE% are replaced by their
// values (a pattern whose variable is not set gives nothing), then the
// pattern is globbed. No shell is involved.
func ExpandSearch(pat string) []string {
	for _, v := range []struct{ tok, env string }{
		{"$HOME", "HOME"}, {"%LOCALAPPDATA%", "LOCALAPPDATA"}, {"%ProgramFiles%", "ProgramFiles"}, {"%USERPROFILE%", "USERPROFILE"},
	} {
		if strings.Contains(pat, v.tok) {
			val := os.Getenv(v.env)
			if val == "" || !filepath.IsAbs(val) {
				return nil
			}
			pat = strings.ReplaceAll(pat, v.tok, val)
		}
	}
	pat = filepath.FromSlash(pat)
	if !filepath.IsAbs(pat) {
		return nil
	}
	m, err := filepath.Glob(pat)
	if err != nil {
		return nil
	}
	var out []string
	for i, d := range m {
		if i >= 16 {
			break
		}
		if fi, err := os.Stat(d); err == nil && fi.IsDir() {
			out = append(out, d)
		}
	}
	return out
}

// RunProbe runs a program without a shell and without input, with the
// context's deadline, and returns at most MaxProbeOutput bytes of what it
// printed on stdout and stderr.
func RunProbe(ctx context.Context, path string, args []string) (string, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.WaitDelay = time.Second
	w := &capWriter{max: MaxProbeOutput}
	cmd.Stdout, cmd.Stderr = w, w
	err := cmd.Run()
	return w.b.String(), err
}

// capWriter keeps the first max bytes and drops the rest without failing,
// so the child never blocks on a full pipe.
type capWriter struct {
	max int
	b   bytes.Buffer
}

func (w *capWriter) Write(p []byte) (int, error) {
	if room := w.max - w.b.Len(); room > 0 {
		w.b.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

// firstLine is the first non-empty line of s, at most 200 bytes.
func firstLine(s string) string {
	for s != "" {
		var l string
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			l, s = s[:i], s[i+1:]
		} else {
			l, s = s, ""
		}
		l = strings.TrimSpace(l)
		if l != "" {
			if len(l) > 200 {
				l = l[:200]
			}
			return l
		}
	}
	return ""
}

// capDetail cuts a program's text to MaxDetail bytes at a rune boundary.
func capDetail(s string) string {
	if len(s) <= MaxDetail {
		return s
	}
	s = s[:MaxDetail]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}
