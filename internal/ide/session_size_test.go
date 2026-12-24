package ide

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fullWorkspace fills every per-item cap of a workspace.
func fullWorkspace(root string, updated int64) *WorkspaceState {
	folds := make([]int, maxSessionFolds)
	for i := range folds {
		folds[i] = 100000 + i
	}
	var tabs []TabState
	for i := 0; i < maxSessionTabs; i++ {
		tabs = append(tabs, TabState{Path: filepath.Join(root, fmt.Sprintf("f%02d.asm", i)), Folds: folds})
	}
	w := &WorkspaceState{Updated: updated, Rows: []RowState{{Groups: []GroupState{{Tabs: tabs}}}}}
	long := strings.Repeat("c", maxBreakText)
	for i := 0; i < maxSessionBreaks; i++ {
		w.Breakpoints = append(w.Breakpoints, BreakpointState{File: "a.asm", Line: i + 1, Condition: long, Log: long})
	}
	return w
}

// R65E-P5: a session at the caps is saved compact and trimmed (oldest
// workspaces first) so that the file always loads again; the current
// workspace is kept.
func TestSaveSessionAlwaysWritesAFileLoadAccepts(t *testing.T) {
	dir := t.TempDir()
	s := NewSession()
	var last string
	for i := 0; i < maxWorkspaces; i++ {
		root := filepath.Join(dir, fmt.Sprintf("p%02d", i))
		s.Workspaces[PathKey(root)] = fullWorkspace(root, int64(1000+i))
		last = root
	}
	s.Last = last
	s.RecentFiles = []string{filepath.Join(dir, "x.asm")}
	path := filepath.Join(dir, "session.json")
	if err := SaveSession(path, s); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(path)
	if err != nil || st.Size() > MaxSessionSize {
		t.Fatalf("size %v %v", st.Size(), err)
	}
	got, err := LoadSession(path)
	if err != nil {
		t.Fatalf("the saved file does not load: %v", err)
	}
	if got.Workspace(last) == nil {
		t.Error("the current workspace was dropped")
	}
	if len(got.RecentFiles) != 1 {
		t.Error("the recent files were lost")
	}
	if len(s.Workspaces) != maxWorkspaces {
		t.Error("the session in memory was trimmed")
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "\n ") {
		t.Error("the file is indented")
	}
}

// A single workspace over the limit is trimmed inside, not dropped whole.
func TestSaveSessionTrimsAHugeCurrentWorkspace(t *testing.T) {
	dir := t.TempDir()
	s := NewSession()
	root := filepath.Join(dir, "p")
	w := fullWorkspace(root, 1)
	long := strings.Repeat("e", 4000)
	for i := 0; i < maxSessionExpanded; i++ {
		w.Expanded = append(w.Expanded, long)
	}
	s.Workspaces[PathKey(root)] = w
	s.Last = root
	path := filepath.Join(dir, "session.json")
	if err := SaveSession(path, s); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSession(path)
	if err != nil {
		t.Fatalf("does not load: %v", err)
	}
	gw := got.Workspace(root)
	if gw == nil || len(gw.Rows) == 0 || len(gw.Rows[0].Groups[0].Tabs) != maxSessionTabs {
		t.Fatal("the open tabs were lost")
	}
}
