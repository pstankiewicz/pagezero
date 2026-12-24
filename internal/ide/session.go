package ide

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"pagezero/internal/fsutil"
)

// Limits that keep a damaged or hostile session file from costing anything.
const (
	MaxSessionSize     = 4 << 20
	maxSessionTabs     = 64
	maxSessionFolds    = 2000 // per tab
	maxSessionScroll   = 1 << 28
	maxSessionExpanded = 1000
	maxSessionTarget   = 256
	maxSessionBreaks   = 2000 // breakpoints per workspace
	maxBreakText       = 1000 // bytes of a condition or a log message
	maxBreakIgnore     = 1 << 24
	maxWorkspaces      = 24
	maxGfxKinds        = 500 // remembered answers per workspace
	MaxRecent          = 12
	// MaxPaletteMRU is how many recently used palette entries are kept.
	MaxPaletteMRU = 20
	maxMRUText    = 300

	MinDockHeight     = 60
	MaxDockHeight     = 4000
	MinSIDPanelHeight = 100
	MaxSIDPanelHeight = 4000
	MinSidebarWidth   = 120
	MaxSidebarWidth   = 900
	sessionVersion    = 1
)

// UserConfig is the folder of the user's PageZero files: settings.toml, the
// keymap and the session.
type UserConfig struct{ Dir string }

// DefaultUserConfig returns the folder under os.UserConfigDir, or nil when
// the OS has none (nothing is then saved).
func DefaultUserConfig() *UserConfig {
	d, err := os.UserConfigDir()
	if err != nil || d == "" {
		return nil
	}
	return &UserConfig{Dir: filepath.Join(d, "pagezero")}
}

// KeymapPath is where the user's keymap.toml is.
func (c *UserConfig) KeymapPath() string {
	if c == nil {
		return ""
	}
	return filepath.Join(c.Dir, "keymap.toml")
}

// SettingsPath is where settings.toml is (the same file as settings.Path).
func (c *UserConfig) SettingsPath() string {
	if c == nil {
		return ""
	}
	return filepath.Join(c.Dir, "settings.toml")
}

// SessionPath is where session.json is.
func (c *UserConfig) SessionPath() string {
	if c == nil {
		return ""
	}
	return filepath.Join(c.Dir, "session.json")
}

// TabState is one open tab.
type TabState struct {
	Path string `json:"path"`
	Gfx  bool   `json:"gfx,omitempty"`  // a graphics editor, not a text tab
	Disk bool   `json:"disk,omitempty"` // a disk image or tape, not a text tab
	Bin  bool   `json:"bin,omitempty"`  // the hex or disassembly view
	// Folds are the header lines (0-based) of the collapsed regions of a
	// text tab. A line that no longer starts a region is ignored when the
	// tab is restored.
	Folds []int `json:"folds,omitempty"`
	// Top is the first visible line (0-based) of a text tab and Left its
	// first visible display column. Both are clamped when restored.
	Top  int `json:"top,omitempty"`
	Left int `json:"left,omitempty"`
	// Wrap is whether the tab wraps long lines; nil (an older session)
	// leaves the default of the file's language.
	Wrap *bool `json:"wrap,omitempty"`
}

// GroupState is one editor group.
type GroupState struct {
	Tabs   []TabState `json:"tabs"`
	Active int        `json:"active"`
}

// RowState is a row of one or two groups side by side.
type RowState struct {
	Groups   []GroupState `json:"groups"`
	ColRatio float64      `json:"col_ratio,omitempty"` // width of the first group
}

// WorkspaceState is what is remembered of one project folder.
type WorkspaceState struct {
	Updated  int64      `json:"updated"`
	Rows     []RowState `json:"rows,omitempty"` // one or two rows
	RowRatio float64    `json:"row_ratio,omitempty"`
	FocusRow int        `json:"focus_row,omitempty"`
	FocusCol int        `json:"focus_col,omitempty"`
	// Expanded lists the open folders of the explorer, as slash paths
	// relative to the workspace root.
	Expanded []string `json:"expanded,omitempty"`
	// Breakpoints are the breakpoints of the project, with their conditions,
	// ignore counts and log messages.
	Breakpoints []BreakpointState `json:"breakpoints,omitempty"`
	// Bookmarks are the bookmarks of the project's files, with their names.
	Bookmarks []BookmarkState `json:"bookmarks,omitempty"`
	// Watches are the watch expressions of the debugger, in order.
	Watches []string `json:"watches,omitempty"`
	// DataMarks are the ranges marked as data, code or text in the
	// disassembly.
	DataMarks []DataMarkState `json:"data_marks,omitempty"`
	// DebugView is the state of the Heat map and Graphics tabs.
	DebugView *DebugViewState `json:"debug_view,omitempty"`
	// Target is the build target pinned in the toolbar's selector ("": the
	// target of the open file); RunUltimate says Run sends to the Ultimate.
	Target      string `json:"target,omitempty"`
	RunUltimate bool   `json:"run_ultimate,omitempty"`
	// GfxKinds is the answer to "What is this data?" per raw file: a
	// slash path relative to the workspace root (an absolute one outside it)
	// and the ID of the chosen reading ("hex" is the hex editor).
	GfxKinds map[string]string `json:"gfx_kinds,omitempty"`
}

// BreakpointState is one saved breakpoint: what the user set, not what the
// last build or the debugger said about it.
type BreakpointState struct {
	File      string `json:"file"` // project-relative, slash separated
	Line      int    `json:"line"` // 1-based
	Condition string `json:"condition,omitempty"`
	Ignore    int    `json:"ignore,omitempty"`
	Log       string `json:"log,omitempty"`
	Disabled  bool   `json:"disabled,omitempty"`
	// Addr marks a breakpoint on an instruction address: File is empty and
	// Line is the address.
	Addr bool `json:"addr,omitempty"`
	// Unit is the disk drive (8 to 11) whose CPU the breakpoint is for; 0 or
	// missing: the computer. Address breakpoints keep it; a line
	// breakpoint's comes from the project's drive code.
	Unit int `json:"unit,omitempty"`
}

// cleanBreakpoints keeps the valid saved breakpoints: a relative path that
// stays inside the project, a positive line, texts of a sane length, and at
// most maxSessionBreaks of them.
func cleanBreakpoints(in []BreakpointState) []BreakpointState {
	var out []BreakpointState
	for _, b := range in {
		if b.Unit != 0 && (b.Unit < 8 || b.Unit > 11) {
			continue
		}
		if !b.Addr {
			b.Unit = 0 // a line breakpoint's unit comes from the project
		}
		if b.Addr {
			if b.Line >= 0 && b.Line <= 0xFFFF && len(b.Condition) <= maxBreakText && len(b.Log) <= maxBreakText && len(out) < maxSessionBreaks {
				b.File = ""
				b.Ignore = min(max(b.Ignore, 0), maxBreakIgnore)
				out = append(out, b)
			}
			continue
		}
		f := strings.ReplaceAll(b.File, `\`, "/")
		if len(out) >= maxSessionBreaks || f == "" || b.Line < 1 || len(f) > 4096 ||
			strings.HasPrefix(f, "/") || filepath.IsAbs(f) || (len(f) > 1 && f[1] == ':') {
			continue
		}
		escapes := false
		for _, el := range strings.Split(f, "/") {
			if el == ".." {
				escapes = true
			}
		}
		if escapes || len(b.Condition) > maxBreakText || len(b.Log) > maxBreakText {
			continue
		}
		b.File = f
		b.Ignore = min(max(b.Ignore, 0), maxBreakIgnore)
		out = append(out, b)
	}
	return out
}

// SavedSession is the whole file.
type SavedSession struct {
	Version       int  `json:"version"`
	SidebarWidth  int  `json:"sidebar_width,omitempty"`
	SidebarHidden bool `json:"sidebar_hidden,omitempty"`
	// ToolbarHidden says the user hid the main toolbar (View > Show
	// Toolbar).
	ToolbarHidden bool `json:"toolbar_hidden,omitempty"`
	// SIDPanelHeight is the height in dp the user gave the SID panel; 0 is the
	// default.
	SIDPanelHeight int `json:"sid_panel_height,omitempty"`
	// DockHeight is the height in dp the user gave the debug dock; 0 is the
	// default. DockRegsHidden says the user collapsed its registers column.
	DockHeight     int  `json:"dock_height,omitempty"`
	DockRegsHidden bool `json:"dock_regs_hidden,omitempty"`
	// DockRegsTabs is the choice per panel (by panel ID): true when the user
	// collapsed the registers column of that panel, false when they brought
	// it back. A panel without an entry follows DockRegsHidden (a session
	// from before the choice was per panel).
	DockRegsTabs map[string]bool `json:"dock_regs_tabs,omitempty"`
	// HelpOpen says the help panel under the editor was open.
	HelpOpen bool `json:"help_open,omitempty"`
	// EncOpen says the Encyclopedia window was open and EncEntry is the entry
	// it showed (an ID of the catalogue).
	EncOpen  bool   `json:"enc_open,omitempty"`
	EncEntry string `json:"enc_entry,omitempty"`
	Last     string `json:"last,omitempty"` // the workspace of the previous run
	// NewProjectTemplate and NewProjectParent are what the New Project
	// dialog used last: the template ID and the folder the project went into.
	NewProjectTemplate string `json:"new_project_template,omitempty"`
	NewProjectParent   string `json:"new_project_parent,omitempty"`
	// TrashNoAsk skips the question before the explorer moves a file to the
	// trash ("Move to Trash, don't ask again"). Deleting for good still asks.
	TrashNoAsk bool `json:"trash_no_ask,omitempty"`
	// ExamplesMachine, ExamplesLanguage, ExamplesTopic and ExamplesSelected are
	// what the Examples window had last: its three filters and the example.
	ExamplesMachine  string `json:"examples_machine,omitempty"`
	ExamplesLanguage string `json:"examples_language,omitempty"`
	ExamplesTopic    string `json:"examples_topic,omitempty"`
	ExamplesSelected string `json:"examples_selected,omitempty"`
	// PRGAssembler, PRGMachine and PRGTrace are the choices of the Open .prg
	// as Project dialog last time (the assembler and machine IDs, and the
	// seconds of trace in VICE).
	PRGAssembler string `json:"prg_assembler,omitempty"`
	PRGMachine   string `json:"prg_machine,omitempty"`
	PRGTrace     int    `json:"prg_trace,omitempty"`
	// GuideDone lists the hints the user hid for good.
	GuideDone     []string `json:"guide_done,omitempty"`
	RecentFiles   []string `json:"recent_files,omitempty"`
	RecentFolders []string `json:"recent_folders,omitempty"`
	// VimNoticeShown says the notice that comes with the first use of the Vim
	// mode was shown.
	VimNoticeShown bool `json:"vim_notice,omitempty"`
	// Find is what the find bar remembers: its options and its history.
	Find *FindState `json:"find,omitempty"`
	// PaletteMRU lists the entries the palette ran last, newest first: "c:"
	// and a command ID, or "f:" and a project-relative file.
	// Window is the size and the mode of the IDE window at the last close.
	Window     *WindowState               `json:"window,omitempty"`
	PaletteMRU []string                   `json:"palette_mru,omitempty"`
	Workspaces map[string]*WorkspaceState `json:"workspaces,omitempty"`
}

// MaxFindHistory is how many search texts the find bar remembers, and
// maxFindText the longest one (in bytes).
const (
	MaxFindHistory = 20
	maxFindText    = 200
)

// FindState is the options of the find bar (Aa, W, .*, In selection, Keep
// case) and the texts searched for and replaced with, newest first.
type FindState struct {
	Case     bool     `json:"case,omitempty"`
	Word     bool     `json:"word,omitempty"`
	Regex    bool     `json:"regex,omitempty"`
	InSel    bool     `json:"in_selection,omitempty"`
	Keep     bool     `json:"keep_case,omitempty"`
	History  []string `json:"history,omitempty"`
	Replaced []string `json:"replace_history,omitempty"`
}

// PushFindHistory puts a text first in a history list, without a duplicate,
// and keeps MaxFindHistory entries. Empty and very long texts are not kept.
func PushFindHistory(list []string, t string) []string {
	if t == "" || len(t) > maxFindText || !utf8.ValidString(t) {
		return list
	}
	out := make([]string, 0, min(len(list)+1, MaxFindHistory))
	out = append(out, t)
	for _, q := range list {
		if q != t && len(out) < MaxFindHistory {
			out = append(out, q)
		}
	}
	return out
}

func cleanFindHistory(in []string) []string {
	var out []string
	for _, t := range in {
		if t != "" && len(t) <= maxFindText && utf8.ValidString(t) && len(out) < MaxFindHistory {
			out = append(out, t)
		}
	}
	return out
}

// NewSession returns an empty session.
func NewSession() *SavedSession {
	return &SavedSession{Version: sessionVersion, Workspaces: map[string]*WorkspaceState{}}
}

// Workspace returns what is remembered of a folder, or nil.
func (s *SavedSession) Workspace(root string) *WorkspaceState {
	if s == nil || root == "" {
		return nil
	}
	return s.Workspaces[PathKey(root)]
}

// SetWorkspace remembers a folder's state and forgets the oldest ones beyond
// the limit.
func (s *SavedSession) SetWorkspace(root string, w *WorkspaceState) {
	if root == "" || w == nil {
		return
	}
	w.Updated = time.Now().Unix()
	if s.Workspaces == nil {
		s.Workspaces = map[string]*WorkspaceState{}
	}
	s.Workspaces[PathKey(root)] = w
	for len(s.Workspaces) > maxWorkspaces {
		oldest, key := int64(1<<62), ""
		for k, v := range s.Workspaces {
			if v.Updated < oldest {
				oldest, key = v.Updated, k
			}
		}
		delete(s.Workspaces, key)
	}
}

// PushRecent puts p first in a recent list, without a duplicate, and keeps
// MaxRecent entries.
func PushRecent(list []string, p string) []string {
	out := []string{p}
	for _, q := range list {
		if PathKey(q) != PathKey(p) && len(out) < MaxRecent {
			out = append(out, q)
		}
	}
	return out
}

// PushMRU puts an entry of the palette first, drops an older copy of it and
// keeps MaxPaletteMRU entries.
func PushMRU(list []string, e string) []string {
	out := make([]string, 0, min(len(list)+1, MaxPaletteMRU))
	out = append(out, e)
	for _, q := range list {
		if q != e && len(out) < MaxPaletteMRU {
			out = append(out, q)
		}
	}
	return out
}

// cleanMRU keeps the well-formed entries of a palette list, up to the cap.
func cleanMRU(in []string) []string {
	var out []string
	for _, e := range in {
		if len(e) > 2 && len(e) <= maxMRUText && (e[:2] == "c:" || e[:2] == "f:") && len(out) < MaxPaletteMRU {
			out = append(out, e)
		}
	}
	return out
}

// LoadSession reads session.json. A missing file gives an empty session; a
// damaged one too, with the error. Everything in it is validated: paths must
// be absolute, ratios and sizes are clamped, lists are capped. Files that no
// longer exist are dropped by the caller when it opens them.
func LoadSession(path string) (*SavedSession, error) {
	if path == "" {
		return NewSession(), nil
	}
	f, err := fsutil.OpenRegular(path)
	if errors.Is(err, fs.ErrNotExist) {
		return NewSession(), nil
	}
	if err != nil {
		return NewSession(), fmt.Errorf("session: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxSessionSize+1))
	if err != nil {
		return NewSession(), fmt.Errorf("session: %w", err)
	}
	if len(data) > MaxSessionSize {
		return NewSession(), fmt.Errorf("session: %s is too large", path)
	}
	return ParseSession(data)
}

// ParseSession decodes and validates session data.
func ParseSession(data []byte) (*SavedSession, error) {
	s := NewSession()
	if err := json.NewDecoder(bytes.NewReader(data)).Decode(s); err != nil {
		return NewSession(), fmt.Errorf("session: %w", err)
	}
	s.validate()
	return s, nil
}

func (s *SavedSession) validate() {
	if s.Version != sessionVersion {
		*s = *NewSession()
		return
	}
	if s.SidebarWidth != 0 {
		s.SidebarWidth = min(max(s.SidebarWidth, MinSidebarWidth), MaxSidebarWidth)
	}
	if s.SIDPanelHeight != 0 {
		s.SIDPanelHeight = min(max(s.SIDPanelHeight, MinSIDPanelHeight), MaxSIDPanelHeight)
	}
	if s.DockHeight != 0 {
		s.DockHeight = min(max(s.DockHeight, MinDockHeight), MaxDockHeight)
	}
	if !filepath.IsAbs(s.Last) {
		s.Last = ""
	}
	if filepath.IsAbs(s.NewProjectParent) {
		s.NewProjectParent = filepath.Clean(s.NewProjectParent)
	} else {
		s.NewProjectParent = ""
	}
	if len(s.NewProjectTemplate) > 64 {
		s.NewProjectTemplate = ""
	}
	for _, f := range []*string{&s.ExamplesMachine, &s.ExamplesLanguage, &s.ExamplesTopic, &s.ExamplesSelected, &s.PRGAssembler, &s.PRGMachine} {
		if len(*f) > 64 || !utf8.ValidString(*f) {
			*f = ""
		}
	}
	if s.PRGTrace < -1 || s.PRGTrace > 120 {
		s.PRGTrace = 0
	}
	s.RecentFiles = cleanPaths(s.RecentFiles)
	s.RecentFolders = cleanPaths(s.RecentFolders)
	s.PaletteMRU = cleanMRU(s.PaletteMRU)
	if s.Find != nil {
		s.Find.History = cleanFindHistory(s.Find.History)
		s.Find.Replaced = cleanFindHistory(s.Find.Replaced)
	}
	if s.Workspaces == nil {
		s.Workspaces = map[string]*WorkspaceState{}
	}
	for k, w := range s.Workspaces {
		if w == nil || !filepath.IsAbs(k) {
			delete(s.Workspaces, k)
			continue
		}
		w.validate()
	}
	for len(s.Workspaces) > maxWorkspaces {
		var oldest string
		var ot int64 = 1 << 62
		for k, w := range s.Workspaces {
			if w.Updated < ot {
				ot, oldest = w.Updated, k
			}
		}
		delete(s.Workspaces, oldest)
	}
}

// cleanFolds keeps the valid fold lines: not negative, at most maxSessionFolds.
func cleanFolds(in []int) []int {
	var out []int
	for _, l := range in {
		if l >= 0 && len(out) < maxSessionFolds {
			out = append(out, l)
		}
	}
	return out
}

func cleanPaths(in []string) []string {
	var out []string
	for _, p := range in {
		if filepath.IsAbs(p) && len(out) < MaxRecent {
			out = append(out, filepath.Clean(p))
		}
	}
	return out
}

func (w *WorkspaceState) validate() {
	ratio := func(r float64) float64 {
		if r != r || r < 0.1 || r > 0.9 { // NaN, or too small or large to use
			return 0.5
		}
		return r
	}
	w.RowRatio = ratio(w.RowRatio)
	if len(w.Rows) > 2 {
		w.Rows = w.Rows[:2]
	}
	tabs := 0
	rows := w.Rows[:0]
	for _, r := range w.Rows {
		r.ColRatio = ratio(r.ColRatio)
		if len(r.Groups) > 2 {
			r.Groups = r.Groups[:2]
		}
		groups := r.Groups[:0]
		for _, g := range r.Groups {
			var ts []TabState
			for _, t := range g.Tabs {
				if filepath.IsAbs(t.Path) && tabs < maxSessionTabs {
					t.Path = filepath.Clean(t.Path) // every other field is kept
					t.Folds = cleanFolds(t.Folds)
					t.Top, t.Left = min(max(t.Top, 0), maxSessionScroll), min(max(t.Left, 0), maxSessionScroll)
					ts = append(ts, t)
					tabs++
				}
			}
			g.Tabs = ts
			g.Active = min(max(g.Active, 0), max(len(ts)-1, 0))
			if len(ts) > 0 {
				groups = append(groups, g)
			}
		}
		r.Groups = groups
		if len(groups) > 0 {
			rows = append(rows, r)
		}
	}
	w.Rows = rows
	w.FocusRow = min(max(w.FocusRow, 0), max(len(rows)-1, 0))
	if len(rows) > 0 {
		w.FocusCol = min(max(w.FocusCol, 0), len(rows[w.FocusRow].Groups)-1)
	} else {
		w.FocusCol = 0
	}
	var ex []string
	for _, e := range w.Expanded {
		if e != "" && !filepath.IsAbs(e) && len(ex) < maxSessionExpanded {
			ex = append(ex, filepath.ToSlash(filepath.Clean(filepath.FromSlash(e))))
		}
	}
	sort.Strings(ex)
	w.Expanded = ex
	w.Breakpoints = cleanBreakpoints(w.Breakpoints)
	w.Bookmarks = cleanBookmarks(w.Bookmarks)
	w.Watches = cleanWatches(w.Watches)
	w.DataMarks = cleanDataMarks(w.DataMarks)
	w.DebugView = cleanDebugView(w.DebugView)
	w.Target = cleanTargetName(w.Target)
	w.GfxKinds = cleanGfxKinds(w.GfxKinds)
}

// cleanGfxKinds keeps the remembered readings with sane keys and IDs, at most
// maxGfxKinds of them.
func cleanGfxKinds(in map[string]string) map[string]string {
	var out map[string]string
	for k, v := range in {
		if k == "" || len(k) > 4096 || len(v) == 0 || len(v) > 64 || !utf8.ValidString(k) || !utf8.ValidString(v) || len(out) >= maxGfxKinds {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		out[k] = v
	}
	return out
}

// cleanTargetName drops a pinned target name that is too long or has control
// characters (a damaged file); the UI ignores a name the project lacks.
func cleanTargetName(n string) string {
	if len(n) > maxSessionTarget || !utf8.ValidString(n) {
		return ""
	}
	for _, r := range n {
		if r < ' ' || r == 0x7f {
			return ""
		}
	}
	return n
}

// SaveSession writes the session atomically: a temporary file in the same
// folder, then a rename. The file is compact JSON and never larger than
// LoadSession reads (see encodeSession); s itself is not changed.
func SaveSession(path string, s *SavedSession) error {
	if path == "" {
		return nil
	}
	s.Version = sessionVersion
	data, err := encodeSession(s)
	if err != nil {
		return fmt.Errorf("session: %w", err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("session: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".session-*.tmp")
	if err != nil {
		return fmt.Errorf("session: %w", err)
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		_ = os.Remove(name)
		return fmt.Errorf("session: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("session: %w", err)
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("session: %w", err)
	}
	return nil
}

// ErrSessionTooLarge is returned when even a trimmed session does not fit in
// MaxSessionSize; nothing is written then and the old file stays.
var ErrSessionTooLarge = errors.New("the session is too large to save")

// encodeSession writes s as compact JSON of at most MaxSessionSize bytes, so
// LoadSession never refuses what was saved (R65E-P5). When the whole session
// does not fit, a copy keeps the workspaces that fit, the current one (Last)
// first and then the most recently used; the current one is trimmed inside
// (see trimWorkspace) rather than dropped. Each workspace is encoded once,
// so the cost stays linear.
func encodeSession(s *SavedSession) ([]byte, error) {
	data, err := json.Marshal(s)
	if err != nil || len(data) <= MaxSessionSize {
		return data, err
	}
	c := *s
	c.Workspaces = map[string]*WorkspaceState{}
	base, err := json.Marshal(&c)
	if err != nil {
		return nil, err
	}
	budget := MaxSessionSize - len(base) - 64 // the "workspaces" key and braces
	type entry struct {
		key  string
		w    *WorkspaceState
		size int
	}
	var list []entry
	for k, w := range s.Workspaces {
		b, err := json.Marshal(w)
		if err != nil {
			return nil, err
		}
		list = append(list, entry{k, w, len(b) + len(k) + 8})
	}
	cur := ""
	if s.Last != "" {
		cur = PathKey(s.Last)
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if (a.key == cur) != (b.key == cur) {
			return a.key == cur
		}
		if a.w.Updated != b.w.Updated {
			return a.w.Updated > b.w.Updated
		}
		return a.key < b.key
	})
	for _, e := range list {
		w, size := e.w, e.size
		if size > budget && e.key == cur {
			w, size = trimWorkspace(w, budget-len(e.key)-8)
			size += len(e.key) + 8
		}
		if size <= budget {
			c.Workspaces[e.key] = w
			budget -= size
		}
	}
	data, err = json.Marshal(&c)
	if err == nil && len(data) > MaxSessionSize {
		return nil, ErrSessionTooLarge
	}
	return data, err
}

// trimWorkspace returns a copy of w that encodes in at most budget bytes,
// dropping the least important data first: the expanded folders, the
// graphics answers, the data marks, the folds, the watches, then the later
// half of the breakpoints and bookmarks again and again. The open tabs stay.
// The size it returns is over budget when even that does not fit.
func trimWorkspace(w *WorkspaceState, budget int) (*WorkspaceState, int) {
	c := *w
	size := func() int {
		b, err := json.Marshal(&c)
		if err != nil {
			return budget + 1
		}
		return len(b)
	}
	steps := []func() bool{
		func() bool { c.Expanded = nil; return true },
		func() bool { c.GfxKinds = nil; return true },
		func() bool { c.DataMarks = nil; return true },
		func() bool {
			rows := make([]RowState, len(c.Rows))
			for i, r := range c.Rows {
				rows[i] = r
				rows[i].Groups = make([]GroupState, len(r.Groups))
				for j, g := range r.Groups {
					rows[i].Groups[j] = g
					rows[i].Groups[j].Tabs = make([]TabState, len(g.Tabs))
					for k, t := range g.Tabs {
						t.Folds = nil
						rows[i].Groups[j].Tabs[k] = t
					}
				}
			}
			c.Rows = rows
			return true
		},
		func() bool { c.Watches = nil; return true },
	}
	n := size()
	for _, step := range steps {
		if n <= budget {
			return &c, n
		}
		step()
		n = size()
	}
	for n > budget && (len(c.Breakpoints) > 0 || len(c.Bookmarks) > 0) {
		if len(c.Breakpoints) > 0 {
			c.Breakpoints = c.Breakpoints[:len(c.Breakpoints)/2]
		} else {
			c.Bookmarks = c.Bookmarks[:len(c.Bookmarks)/2]
		}
		n = size()
	}
	return &c, n
}

// The modes of WindowState.
const (
	WindowMaximized  = "maximized"
	WindowFullscreen = "fullscreen"
)

// MaxWindowDp bounds a remembered window side. Gio cannot tell the size of
// the screens, so a size saved on a monitor that is gone is clamped to this
// and the window system shrinks the window to the screen it opens on.
const MaxWindowDp = 8192

// WindowState is the IDE window as it was closed: its windowed size in dp
// (kept while maximised or full screen, for the way back) and its mode.
// Frame and WorkArea are where the windowed window was (see PlaceWindow);
// nil where the platform cannot tell (Wayland).
type WindowState struct {
	W        int         `json:"w"`
	H        int         `json:"h"`
	Mode     string      `json:"mode,omitempty"`
	Frame    *ScreenRect `json:"frame,omitempty"`
	WorkArea *ScreenRect `json:"work_area,omitempty"`
}

// ClampWindow gives the size and mode to open the window with: the defaults
// when nothing usable was saved, else the saved size between the minimum and
// MaxWindowDp, and a mode that is known.
func ClampWindow(w *WindowState, defW, defH, minW, minH int) (width, height int, mode string) {
	if w == nil || w.W <= 0 || w.H <= 0 {
		return defW, defH, ""
	}
	width, height = min(max(w.W, minW), MaxWindowDp), min(max(w.H, minH), MaxWindowDp)
	switch w.Mode {
	case WindowMaximized, WindowFullscreen:
		mode = w.Mode
	}
	return width, height, mode
}
