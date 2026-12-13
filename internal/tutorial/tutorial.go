// Package tutorial holds the interactive tutorials of the Help menu. A
// tutorial is data: a TOML file per language embedded in the binary (data/
// <id>.<lang>.toml) with steps. Each step has a text, a goal and a check of
// that goal that runs by itself while the user works: text in the editor
// buffer, a successful build, a run, the debugger, a breakpoint hit or a
// value read from the running emulator.
//
// The files are parsed when the list or a tutorial is asked for, not at
// start-up. Texts are capped; the matcher is linear in the buffer.
package tutorial

import (
	"embed"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"

	"pagezero/internal/zdata"
)

//go:embed data/*.toml.z
var dataFS embed.FS

// Limits on what a data file can hold.
const (
	MaxSteps    = 60
	MaxFileSize = 64 << 10
	MaxMatch    = 200
	MaxBuffer   = 256 << 10
)

// Goal kinds.
const (
	GoalText        = "text"        // the buffer matches Match
	GoalBuild       = "build"       // a build succeeded since the step began
	GoalRun         = "run"         // the program was run since the step began
	GoalDebug       = "debug"       // a debug session started since the step began
	GoalBreakpoint  = "breakpoint"  // the program stopped at a breakpoint since the step began
	GoalMem         = "mem"         // the byte at Addr in the running machine is Value
	GoalMemChange   = "memchange"   // the byte at Addr in the running machine differs from what it was when the step began
	GoalFile        = "file"        // the project file File exists (with Min bytes, with a non-zero byte if NonZero)
	GoalBreakpoints = "breakpoints" // at least one breakpoint is set
	GoalStep        = "step"        // the debugger stepped since the step began
	GoalPanel       = "panel"       // the debug dock shows the panel named in Match
	GoalExport      = "export"      // a project package (.pzproj) was written since the step began
	GoalView        = "view"        // the view named in Match is shown (see the View constants)
	GoalHelpCell    = "helpcell"    // the help panel shows the documentation of the memory cell at Addr
	GoalTestsPass   = "testspass"   // a run of the 6502 tests passed since the step began
	GoalTestsFail   = "testsfail"   // a run of the 6502 tests had a failing test since the step began
	GoalProfile     = "profile"     // a profiler result was taken since the step began
	GoalTimeline    = "timeline"    // a raster timeline was captured since the step began
	GoalRead        = "read"        // nothing to do: the user goes on by choice (Next)
)

// Views a GoalView can wait for (Facts.Views).
const (
	ViewPreview = "preview" // the 6502 panel
	ViewMemMap  = "memmap"  // the memory map
	ViewHelp    = "help"    // the help panel
	ViewDisk    = "disk"    // the tab shown is a disk image or tape
	ViewPRG     = "prg"     // the tab shown is the inspector of a .prg
)

var knownViews = map[string]bool{ViewPreview: true, ViewMemMap: true, ViewHelp: true, ViewDisk: true, ViewPRG: true}

// Project kinds a tutorial starts in.
const (
	KindBasic = "basic"
	KindAsm   = "asm"
)

// Goal is what a step waits for.
type Goal struct {
	Kind  string `toml:"kind"`
	Match string `toml:"match"` // for GoalText: see Match
	Addr  int    `toml:"addr"`  // for GoalMem
	Value int    `toml:"value"` // for GoalMem
	Mask  int    `toml:"mask"`  // for GoalMem: the bits that are compared; 0 means all eight (a register with unused bits that read as 1 needs one)
	// File is a project path with slashes. A GoalText looks at that file
	// instead of the one being edited; a GoalFile needs it.
	File    string `toml:"file"`
	Min     int    `toml:"min"`     // for GoalFile: the least size in bytes
	NonZero bool   `toml:"nonzero"` // for GoalFile: some byte is not zero (a drawn sprite)
	Text    string `toml:"text"`    // the goal in words, shown with its check mark
	// Line is set by the loader on a text goal of a step with a solution: the
	// user types the code, so the goal holds only when all of the solution is
	// there and its last line is finished with Enter. Match is then made from
	// the solution.
	Line bool `toml:"-"`
}

// mask is the bits of a memory goal that are compared.
func (g Goal) mask() int {
	if g.Mask == 0 {
		return 0xFF
	}
	return g.Mask
}

// Step is one step of a tutorial.
type Step struct {
	Chapter  string `toml:"chapter"` // set on the first step of a chapter
	Title    string `toml:"title"`
	Text     string `toml:"text"`
	Goal     Goal   `toml:"goal"`
	Solution string `toml:"solution"` // what to type, for a user who is stuck
	// Replace says the solution replaces the whole program below the start of
	// the file (the scaffold) instead of being added to it.
	Replace bool `toml:"replace"`
}

// Tutorial is a tutorial in one language.
type Tutorial struct {
	ID      string `toml:"id"`
	Kind    string `toml:"kind"` // KindBasic or KindAsm: the project it starts in
	Title   string `toml:"title"`
	Summary string `toml:"summary"`
	// Order sorts the list of tutorials (smaller first; 0 means 100).
	Order int `toml:"order"`
	// Lang is "en" or "pl": the language it was loaded in. The comments of
	// the scaffold follow it.
	Lang string `toml:"-"`
	// Extra holds the files the tutorial adds to the scratch project (or
	// replaces: the same path wins).
	Extra []ExtraFile `toml:"file"`
	Steps []Step      `toml:"step"`
}

// ExtraFile is a file a tutorial adds to its project: the Text, then Zeros
// zero bytes.
type ExtraFile struct {
	Path  string `toml:"path"`
	Text  string `toml:"text"`
	Zeros int    `toml:"zeros"`
}

// Limits on the extra files.
const (
	MaxExtraFiles = 16
	MaxExtraSize  = 16 << 10
)

// Info is a line of the list of tutorials.
type Info struct {
	ID, Kind, Title, Summary string
	Order                    int
	// Minutes is a rough time to finish it: about two minutes a step, in
	// whole fives, at least five.
	Minutes int
}

// minutesFor estimates the time of a tutorial of n steps.
func minutesFor(n int) int { return max((n*2+2)/5*5, 5) }

var (
	mu    sync.Mutex
	cache = map[string]*Tutorial{}
)

// IDs lists the tutorials, in the order of their file names.
func IDs() []string {
	ents, _ := dataFS.ReadDir("data")
	seen := map[string]bool{}
	var out []string
	for _, e := range ents {
		id, _, ok := strings.Cut(strings.TrimSuffix(e.Name(), ".z"), ".")
		if ok && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// List describes every tutorial in a language.
func List(lang string) []Info {
	var out []Info
	for _, id := range IDs() {
		if t, err := Load(id, lang); err == nil {
			o := t.Order
			if o == 0 {
				o = 100
			}
			out = append(out, Info{t.ID, t.Kind, t.Title, t.Summary, o, minutesFor(len(t.Steps))})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Order < out[j].Order })
	return out
}

// Load reads a tutorial ("pl" or anything else for English), once.
func Load(id, lang string) (*Tutorial, error) {
	if strings.HasPrefix(strings.ToLower(lang), "pl") {
		lang = "pl"
	} else {
		lang = "en"
	}
	key := id + "." + lang
	mu.Lock()
	defer mu.Unlock()
	if t, ok := cache[key]; ok {
		return t, nil
	}
	z, err := dataFS.ReadFile("data/" + key + ".toml.z")
	if err != nil {
		return nil, fmt.Errorf("tutorial %q: %w", key, err)
	}
	b, err := zdata.Inflate(z)
	if err != nil {
		return nil, fmt.Errorf("tutorial %q: %w", key, err)
	}
	t, err := parse(b)
	if err != nil {
		return nil, fmt.Errorf("tutorial %q: %w", key, err)
	}
	t.Lang = lang
	cache[key] = t
	return t, nil
}

func parse(b []byte) (*Tutorial, error) {
	if len(b) > MaxFileSize {
		return nil, fmt.Errorf("file is over %d bytes", MaxFileSize)
	}
	var t Tutorial
	if _, err := toml.Decode(string(b), &t); err != nil {
		return nil, err
	}
	if t.ID == "" || t.Title == "" || len(t.Steps) == 0 || len(t.Steps) > MaxSteps {
		return nil, fmt.Errorf("a tutorial needs an id, a title and 1 to %d steps", MaxSteps)
	}
	if t.Kind != KindBasic && t.Kind != KindAsm {
		return nil, fmt.Errorf("unknown kind %q", t.Kind)
	}
	for i := range t.Steps {
		g := &t.Steps[i].Goal
		if g.Kind == "" {
			g.Kind = GoalRead
		}
		if g.Kind == GoalText && t.Steps[i].Solution != "" {
			// The code to type is the solution: no hand-written pattern that
			// a part of it could satisfy.
			g.Match, g.Line = SolutionPattern(t.Steps[i].Solution), true
			if len(g.Match) > MaxFileSize {
				return nil, fmt.Errorf("step %d: the solution is too long", i+1)
			}
		}
		switch g.Kind {
		case GoalText:
			if g.Match == "" || !g.Line && len(g.Match) > MaxMatch {
				return nil, fmt.Errorf("step %d: a text goal needs a match of up to %d bytes", i+1, MaxMatch)
			}
			if g.File != "" && !SafePath(g.File) {
				return nil, fmt.Errorf("step %d: %q is not a project path", i+1, g.File)
			}
		case GoalMem:
			if g.Addr < 0 || g.Addr > 0xFFFF || g.Value < 0 || g.Value > 0xFF || g.Mask < 0 || g.Mask > 0xFF {
				return nil, fmt.Errorf("step %d: address, value or mask out of range", i+1)
			}
			if g.Value&^g.mask() != 0 {
				return nil, fmt.Errorf("step %d: the value has bits outside the mask", i+1)
			}
		case GoalView:
			if !knownViews[g.Match] {
				return nil, fmt.Errorf("step %d: unknown view %q", i+1, g.Match)
			}
		case GoalHelpCell:
			if g.Addr < 0 || g.Addr > 0xFFFF {
				return nil, fmt.Errorf("step %d: address out of range", i+1)
			}
		case GoalMemChange:
			if g.Addr < 0 || g.Addr > 0xFFFF {
				return nil, fmt.Errorf("step %d: address out of range", i+1)
			}
		case GoalFile:
			if !SafePath(g.File) || g.Min < 0 || g.Min > MaxExtraSize {
				return nil, fmt.Errorf("step %d: a file goal needs a project path and a small size", i+1)
			}
		case GoalPanel:
			if g.Match == "" || len(g.Match) > MaxMatch {
				return nil, fmt.Errorf("step %d: a panel goal needs a panel name", i+1)
			}
		case GoalBuild, GoalRun, GoalDebug, GoalBreakpoint, GoalBreakpoints, GoalStep, GoalExport, GoalRead,
			GoalTestsPass, GoalTestsFail, GoalProfile, GoalTimeline:
		default:
			return nil, fmt.Errorf("step %d: unknown goal %q", i+1, g.Kind)
		}
	}
	if len(t.Extra) > MaxExtraFiles {
		return nil, fmt.Errorf("a tutorial adds up to %d files", MaxExtraFiles)
	}
	for _, f := range t.Extra {
		if !SafePath(f.Path) || f.Zeros < 0 || len(f.Text)+f.Zeros > MaxExtraSize {
			return nil, fmt.Errorf("file %q: not a project path, or too big", f.Path)
		}
	}
	return &t, nil
}

// SafePath reports whether p is a project path of the kind a tutorial may
// name: relative, with slashes, with no "." or ".." part and no drive.
func SafePath(p string) bool {
	if p == "" || len(p) > MaxMatch || strings.ContainsAny(p, "\\:\x00") || strings.HasPrefix(p, "/") {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// ---- the matcher ----

// Match reports whether text holds the pattern: letter case, spaces, tabs
// and carriage returns do not matter, and "*" stands for any text (also
// none, also over lines). The fragments between the stars must be found in
// order. The work is linear in the text for each fragment; the text is cut
// at MaxBuffer.
func Match(pattern, text string) bool {
	if len(pattern) > MaxMatch {
		return false
	}
	return match(pattern, text, false)
}

// SolutionPattern makes the pattern of a typed-code goal from the solution:
// its lines, one fragment each (blank lines left out), in order.
func SolutionPattern(solution string) string {
	var lines []string
	for _, l := range strings.Split(solution, "\n") {
		if l = squash(l); l != "" {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "*")
}

// MatchLine is Match for typed code: the pattern also has to be finished
// with Enter, that is, a line break follows the last fragment. A line that
// is typed only in part, or not yet ended, does not hold.
func MatchLine(pattern, text string) bool { return match(pattern, text, true) }

func match(pattern, text string, ended bool) bool {
	if len(text) > MaxBuffer {
		text = text[:MaxBuffer]
	}
	t := squash(text)
	pos := 0
	for _, frag := range strings.Split(squash(pattern), "*") {
		if frag == "" {
			continue
		}
		i := strings.Index(t[pos:], frag)
		if i < 0 {
			return false
		}
		pos += i + len(frag)
	}
	return !ended || strings.IndexByte(t[pos:], '\n') >= 0
}

// squash lower-cases the text and drops spaces, tabs and carriage returns.
func squash(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == ' ' || c == '\t' || c == '\r':
		case c >= 'A' && c <= 'Z':
			b.WriteByte(c + 32)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// ---- running a tutorial ----

// Facts is what the window knows. The counters only grow; a step looks at
// how much they grew since it began.
type Facts struct {
	Text    string // the buffer of the file being edited
	Builds  uint64 // successful builds
	Runs    uint64 // runs started
	Debugs  uint64 // debug sessions started
	BPHits  uint64 // stops at a breakpoint
	Steps   uint64 // stops after a step
	Exports uint64 // project packages written
	// TestPasses and TestFails count the runs of the 6502 tests that passed
	// (some test, none failed) and that had a failing test; Profiles and
	// Timelines count the profiler results and the raster timelines taken.
	TestPasses, TestFails uint64
	Profiles, Timelines   uint64
	// Views names the views that are shown now (the View constants).
	Views []string
	// HelpCell is the address of the memory cell the help panel shows, when
	// HelpCellOK.
	HelpCell   int
	HelpCellOK bool
	// Breakpoints is how many breakpoints are set now; Panel names the panel
	// of the debug dock that is shown ("" when there is none).
	Breakpoints int
	Panel       string
	// File reads a project file by its path with slashes: the text of an
	// open tab, else the file (at most MaxBuffer bytes). It is nil when
	// there is no project.
	File      func(path string) (data []byte, ok bool)
	Mem       func(addr int) (value int, ok bool)
	MemActive bool // an emulator runs, so Mem can answer
}

// Run is a tutorial in progress.
type Run struct {
	T    *Tutorial
	Step int   // the current step; len(Steps) when finished
	base Facts // the counters when the step began
	// memBase is the byte a memchange goal saw first.
	memBase   int
	memBaseOK bool
}

// Start begins a tutorial at its first step.
func Start(t *Tutorial, f Facts) *Run {
	return &Run{T: t, base: f}
}

// MainPath is the file the solutions are typed into.
func (t *Tutorial) MainPath() string { return Scaffold(t.Kind, "x")[1].Path }

// Files returns the files of the scratch project: the scaffold of the kind
// with the tutorial's own files added (or replacing one of the same path).
func (t *Tutorial) Files(name string) []File {
	out := scaffold(t.Kind, name, t.Lang)
	for _, e := range t.Extra {
		f := File{Path: e.Path, Data: e.Text + strings.Repeat("\x00", e.Zeros)}
		replaced := false
		for i := range out {
			if out[i].Path == f.Path {
				out[i], replaced = f, true
			}
		}
		if !replaced {
			out = append(out, f)
		}
	}
	return out
}

// Done reports whether every step is finished.
func (r *Run) Done() bool { return r.Step >= len(r.T.Steps) }

// Cur is the current step, nil when done.
func (r *Run) Cur() *Step {
	if r.Done() {
		return nil
	}
	return &r.T.Steps[r.Step]
}

// Met reports whether a goal holds in the facts, counting from the base.
func (r *Run) met(g Goal, f Facts) bool {
	switch g.Kind {
	case GoalText:
		if g.File != "" {
			if f.File == nil {
				return false
			}
			data, ok := f.File(g.File)
			return ok && r.matchText(g, string(data))
		}
		return r.matchText(g, f.Text)
	case GoalFile:
		if f.File == nil {
			return false
		}
		data, ok := f.File(g.File)
		if !ok || len(data) < g.Min {
			return false
		}
		if g.NonZero {
			for _, b := range data {
				if b != 0 {
					return true
				}
			}
			return false
		}
		return true
	case GoalBreakpoints:
		return f.Breakpoints > 0
	case GoalStep:
		return f.Steps > r.base.Steps
	case GoalExport:
		return f.Exports > r.base.Exports
	case GoalPanel:
		return f.Panel != "" && f.Panel == g.Match
	case GoalView:
		for _, v := range f.Views {
			if v == g.Match {
				return true
			}
		}
		return false
	case GoalHelpCell:
		return f.HelpCellOK && f.HelpCell == g.Addr
	case GoalTestsPass:
		return f.TestPasses > r.base.TestPasses
	case GoalTestsFail:
		return f.TestFails > r.base.TestFails
	case GoalProfile:
		return f.Profiles > r.base.Profiles
	case GoalTimeline:
		return f.Timelines > r.base.Timelines
	case GoalMemChange:
		if f.Mem == nil || !f.MemActive {
			return false
		}
		v, ok := f.Mem(g.Addr)
		if !ok {
			return false
		}
		if !r.memBaseOK {
			r.memBase, r.memBaseOK = v, true
			return false
		}
		return v != r.memBase
	case GoalBuild:
		return f.Builds > r.base.Builds
	case GoalRun:
		return f.Runs > r.base.Runs
	case GoalDebug:
		return f.Debugs > r.base.Debugs
	case GoalBreakpoint:
		return f.BPHits > r.base.BPHits
	case GoalMem:
		if f.Mem == nil || !f.MemActive {
			return false
		}
		v, ok := f.Mem(g.Addr)
		return ok && v&g.mask() == g.Value
	}
	return false // GoalRead waits for Next
}

// matchText checks a text goal: typed code must be complete and ended.
func (r *Run) matchText(g Goal, text string) bool {
	if g.Line {
		return MatchLine(g.Match, text)
	}
	return Match(g.Match, text)
}

// Wants says what the current step needs the window to supply, so it reads
// the emulator's memory only when a step asks for it.
func (r *Run) Wants() (mem bool) {
	s := r.Cur()
	return s != nil && (s.Goal.Kind == GoalMem || s.Goal.Kind == GoalMemChange)
}

// Update checks the goal of the current step and moves on while goals hold.
// It reports whether the step changed.
func (r *Run) Update(f Facts) bool {
	moved := false
	for !r.Done() && r.met(r.Cur().Goal, f) {
		r.advance(1, f)
		moved = true
	}
	if !moved {
		return false
	}
	return true
}

// Met reports whether the current step's goal holds now, for its check mark.
func (r *Run) Met(f Facts) bool { return !r.Done() && r.met(r.Cur().Goal, f) }

// Next moves past the current step by the user's choice (a "read" step, or a
// step that cannot be checked).
func (r *Run) Next(f Facts) {
	if !r.Done() {
		r.advance(1, f)
	}
}

// Back goes to the previous step.
func (r *Run) Back(f Facts) {
	if r.Step > 0 {
		r.advance(-1, f)
	}
}

// advance moves by d steps and starts counting from f.
func (r *Run) advance(d int, f Facts) {
	r.Step += d
	r.base = f
	r.memBaseOK = false
}

// Scaffold is the file a tutorial project starts with: a project file and a
// source. The folder of a tutorial is always new or empty.
type File struct {
	Path string
	Data string
}

// Scaffold returns the files of the scratch project for a kind.
func Scaffold(kind, name string) []File { return scaffold(kind, name, "en") }

// scaffold is Scaffold with the comments in a language ("pl" or English).
func scaffold(kind, name, lang string) []File {
	pl := lang == "pl"
	switch kind {
	case KindAsm:
		return []File{
			{"pagezero.toml", "name = \"" + name + "\"\nmachine = \"c64\"\n\n[[targets]]\nname = \"main\"\nlanguage = \"asm\"\nassembler = \"zpasm\"\nsources = [\"src/main.asm\"]\n"},
			{"src/main.asm", pick(pl, "; Tutorial program. The first lines start it from BASIC (SYS 2061);\n; your code goes below them.\n", "; Program samouczka. Pierwsze wiersze uruchamiają go z BASIC-a (SYS 2061);\n; Twój kod idzie pod nimi.\n") + "* = $0801\n!byte $0b, $08, $0a, $00, $9e, $32, $30, $36, $31, $00, $00, $00\n\n"},
		}
	}
	return []File{
		{"pagezero.toml", "name = \"" + name + "\"\nmachine = \"c64\"\n\n[[targets]]\nname = \"main\"\nlanguage = \"basic\"\nsources = [\"src/main.bas\"]\n"},
		{"src/main.bas", pick(pl, "10 rem tutorial program\n", "10 rem program samouczka\n")},
	}
}

// pick chooses the Polish text when pl is set.
func pick(pl bool, en, pol string) string {
	if pl {
		return pol
	}
	return en
}
