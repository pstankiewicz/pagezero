package debugger

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Reverse debugging (see docs/reverse-debugging.md). The session keeps a
// timeline of VICE snapshots, one at every public stop, one every second
// while the program runs and one after every change the debugger makes to
// the machine. Going back restores the newest snapshot before the target and
// replays forward a counted number of instructions, which is deterministic
// in VICE as long as no input comes from outside the machine.
//
// A position in time is named by K: the CPU clock at the start of the last
// instruction executed before it (the clock of the newest CPU history item).

// RewindOptions configure the timeline of a session. The zero value is off.
type RewindOptions struct {
	// Enabled turns the recording and the rewind commands on.
	Enabled bool
	// MemoryBytes bounds the snapshot files of the timeline; 0 means
	// [DefaultRewindBytes]. The files are on disk (VICE writes them), not in
	// PageZero's memory.
	MemoryBytes int64
	// Every is the period of the snapshots taken while the program runs; 0
	// means [DefaultRewindEvery], a negative value turns them off.
	Every time.Duration
	// Dir is the folder the session's private folder is made in; empty: the
	// system's temporary folder.
	Dir string
}

// Defaults and limits of the timeline.
const (
	DefaultRewindBytes = 64 << 20
	MinRewindBytes     = 8 << 20
	MaxRewindBytes     = 1 << 30
	DefaultRewindEvery = time.Second
	// MaxRewindEntries bounds the timeline whatever the size of a snapshot.
	MaxRewindEntries = 4096
)

// Errors of the rewind commands.
var (
	// ErrRewindOff: the session records no timeline (the setting is off, or
	// the machine is not debugged in VICE).
	ErrRewindOff = errors.New("debugger: rewind is off")
	// ErrRewindNoEarlier: nothing is recorded before the current position.
	ErrRewindNoEarlier = errors.New("debugger: nothing recorded before this point")
	// ErrRewindUnknown: the current position is not known (the CPU history
	// holds nothing yet).
	ErrRewindUnknown = errors.New("debugger: the current position is not known yet")
	// ErrRewindNotFound: Run Back found no hit in the recorded past within
	// its bounds.
	ErrRewindNotFound = errors.New("debugger: no hit found in the recorded past")
	// ErrRewindDiverged: a replay did not arrive where the program had been:
	// input from outside the machine (keyboard, joystick) or a change made
	// in VICE itself since the recorded point.
	ErrRewindDiverged = errors.New("debugger: the replay diverged")
	// ErrRewindTooFar: the target is further back than the CPU history and
	// the recorded points reach.
	ErrRewindTooFar = errors.New("debugger: the target is too far back")
	// ErrRewindNoEntry: no recorded point with that id.
	ErrRewindNoEntry = errors.New("debugger: no such recorded point")
)

// RewindKind says why a point of the timeline was recorded.
type RewindKind uint8

// Kinds of recorded points.
const (
	RewindStop     RewindKind = iota // a public stop
	RewindPeriodic                   // the program was running
	RewindEdit                       // after a change made by the debugger
	RewindRewound                    // where a rewind arrived
)

// RewindEntry is one recorded point of the timeline.
type RewindEntry struct {
	ID        uint64
	K         uint64 // clock at the start of the last instruction executed
	Kind      RewindKind
	Reason    Reason // of the stop (RewindStop, RewindRewound)
	PC        uint16
	Registers Registers
	File      string
	Line      int
	HasLine   bool
	BasicLine int // -1: none
	Size      int64
	path      string
}

// RewindInfo is the timeline as the UI shows it.
type RewindInfo struct {
	Enabled bool
	Entries []RewindEntry // oldest first
	// Current is the id of the entry at the current position, 0 when none
	// is (the program runs, or the point was not recorded).
	Current    uint64
	CurrentK   uint64
	HasCurrent bool
	Bytes, Cap int64
}

// timeline is the ring of recorded points. The caller holds its mutex.
type timeline struct {
	parent  string
	dir     string // made on the first snapshot
	entries []*RewindEntry
	bytes   int64
	cap     int64
	nextID  uint64
}

func newTimeline(parent string, capBytes int64) *timeline {
	switch {
	case capBytes <= 0:
		capBytes = DefaultRewindBytes
	case capBytes < MinRewindBytes:
		capBytes = MinRewindBytes
	case capBytes > MaxRewindBytes:
		capBytes = MaxRewindBytes
	}
	return &timeline{parent: parent, cap: capBytes, nextID: 1}
}

// newPath returns the id and the file of the next entry, making the
// session's folder first.
func (t *timeline) newPath() (uint64, string, error) {
	if t.dir == "" {
		sweepRewindTempsOnce(t.parent)
		dir, err := os.MkdirTemp(t.parent, rewindTempPrefix)
		if err != nil {
			return 0, "", fmt.Errorf("debugger: rewind folder: %w", err)
		}
		t.dir = dir
	}
	id := t.nextID
	t.nextID++
	return id, filepath.Join(t.dir, fmt.Sprintf("rw%06d.vsf", id)), nil
}

// rewindTempPrefix starts the name of a session's folder; os.MkdirTemp adds
// a decimal number.
const rewindTempPrefix = "pagezero-rewind-"

// rewindTempMaxAge is the age after which a leftover folder (a crash, a kill)
// is removed.
const rewindTempMaxAge = 24 * time.Hour

// rewindSwept holds the parent folders swept by this process.
var rewindSwept sync.Map

// sweepRewindTempsOnce sweeps a parent folder at its first use in the
// process, before this process has a folder of its own there.
func sweepRewindTempsOnce(parent string) {
	dir := parent
	if dir == "" {
		dir = os.TempDir()
	}
	if _, done := rewindSwept.LoadOrStore(dir, true); done {
		return
	}
	sweepRewindTemps(dir, rewindTempMaxAge, time.Now())
}

// isRewindTempName reports whether name is what os.MkdirTemp makes from
// rewindTempPrefix: the prefix and digits only.
func isRewindTempName(name string) bool {
	rest, ok := strings.CutPrefix(name, rewindTempPrefix)
	return ok && allDigits(rest)
}

// isRewindFileName reports whether name is a snapshot of the timeline
// (rw000001.vsf).
func isRewindFileName(name string) bool {
	rest, ok := strings.CutPrefix(name, "rw")
	if !ok {
		return false
	}
	num, ok := strings.CutSuffix(rest, ".vsf")
	return ok && len(num) >= 6 && allDigits(num)
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// sweepRewindTemps removes the timeline folders in dir that a session left
// behind (a crash, a force quit) and that are older than maxAge: real
// folders with the exact name pattern that hold nothing but snapshot files.
// Links are never followed. It returns how many folders it removed.
func sweepRewindTemps(dir string, maxAge time.Duration, now time.Time) int {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range ents {
		if !e.IsDir() || e.Type()&os.ModeSymlink != 0 || !isRewindTempName(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil || now.Sub(info.ModTime()) < maxAge {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if !onlyRewindFiles(path) {
			continue
		}
		if os.RemoveAll(path) == nil {
			n++
		}
	}
	return n
}

// onlyRewindFiles reports whether a folder holds regular snapshot files and
// nothing else.
func onlyRewindFiles(path string) bool {
	ents, err := os.ReadDir(path)
	if err != nil {
		return false
	}
	for _, e := range ents {
		if !e.Type().IsRegular() || !isRewindFileName(e.Name()) {
			return false
		}
	}
	return true
}

// add puts a written entry in its place; an entry with the same K is
// replaced. Then the oldest entries go until the files fit the cap; the
// entry at keepK (the current position) stays.
func (t *timeline) add(e *RewindEntry, keepK uint64) {
	i := sort.Search(len(t.entries), func(i int) bool { return t.entries[i].K >= e.K })
	if i < len(t.entries) && t.entries[i].K == e.K {
		old := t.entries[i]
		t.bytes -= old.Size
		if old.path != e.path {
			_ = os.Remove(old.path)
		}
		t.entries[i] = e
	} else {
		t.entries = append(t.entries, nil)
		copy(t.entries[i+1:], t.entries[i:])
		t.entries[i] = e
	}
	t.bytes += e.Size
	t.evict(keepK)
}

// evict drops entries until the files fit the cap and the count the limit:
// the oldest periodic entry while periodic entries use more than half of the
// cap, else the oldest entry. The entry at keepK and the newest one stay.
func (t *timeline) evict(keepK uint64) {
	for (t.bytes > t.cap || len(t.entries) > MaxRewindEntries) && len(t.entries) > 1 {
		var periodic int64
		for _, e := range t.entries {
			if e.Kind == RewindPeriodic {
				periodic += e.Size
			}
		}
		victim := -1
		if periodic > t.cap/2 {
			for i, e := range t.entries {
				if e.Kind == RewindPeriodic && e.K != keepK && i != len(t.entries)-1 {
					victim = i
					break
				}
			}
		}
		if victim < 0 {
			for i, e := range t.entries {
				if e.K != keepK && i != len(t.entries)-1 {
					victim = i
					break
				}
			}
		}
		if victim < 0 {
			return
		}
		t.remove(victim)
	}
}

func (t *timeline) remove(i int) {
	e := t.entries[i]
	_ = os.Remove(e.path)
	t.bytes -= e.Size
	t.entries = append(t.entries[:i], t.entries[i+1:]...)
}

// atOrBefore returns the newest entry with K <= k.
func (t *timeline) atOrBefore(k uint64) *RewindEntry {
	i := sort.Search(len(t.entries), func(i int) bool { return t.entries[i].K > k })
	if i == 0 {
		return nil
	}
	return t.entries[i-1]
}

// before returns the newest entry with K < k.
func (t *timeline) before(k uint64) *RewindEntry {
	if k == 0 {
		return nil
	}
	return t.atOrBefore(k - 1)
}

// at returns the entry with K == k.
func (t *timeline) at(k uint64) *RewindEntry {
	if e := t.atOrBefore(k); e != nil && e.K == k {
		return e
	}
	return nil
}

func (t *timeline) byID(id uint64) *RewindEntry {
	for _, e := range t.entries {
		if e.ID == id {
			return e
		}
	}
	return nil
}

// after returns the oldest entry with K > k.
func (t *timeline) after(k uint64) *RewindEntry {
	i := sort.Search(len(t.entries), func(i int) bool { return t.entries[i].K > k })
	if i < len(t.entries) {
		return t.entries[i]
	}
	return nil
}

// truncateAfter drops the entries after k: the program runs forward from k
// and may take another path.
func (t *timeline) truncateAfter(k uint64) {
	i := sort.Search(len(t.entries), func(i int) bool { return t.entries[i].K > k })
	for j := len(t.entries) - 1; j >= i; j-- {
		t.remove(j)
	}
}

// clear drops every entry (a new program, a reset).
func (t *timeline) clear() {
	for j := len(t.entries) - 1; j >= 0; j-- {
		t.remove(j)
	}
}

// close drops every entry and the folder.
func (t *timeline) close() {
	t.clear()
	if t.dir != "" {
		_ = os.RemoveAll(t.dir)
		t.dir = ""
	}
}

// ---- the CPU history after a restore ----

// rwHist is one item of the CPU history: the registers before the
// instruction ran and the clock at its start.
type rwHist struct {
	PC             uint16
	A, X, Y, SP, P uint8
	Clock          uint64
	Op             byte
	Blank          bool
}

// marker is the newest history item at the moment of a snapshot restore:
// VICE keeps its history over a restore, so only what follows it belongs to
// the restored timeline.
type marker struct {
	valid bool
	clock uint64
	pc    uint16
	// back: the restore went to a point before the marker (its K is
	// lower than the marker's clock).
	back bool
}

func (m marker) is(it rwHist) bool {
	return m.valid && !it.Blank && it.Clock == m.clock && it.PC == m.pc
}

// trustedSuffix returns the items after the last cut: the marker, an empty
// item, or a step where the clock does not grow. atMarker reports that the
// cut was the marker, so the items start right at the restored point.
//
// A replay after a restore to an earlier point (m.back) reproduces the
// items of the abandoned future exactly, the marker's among them. Once the
// CPU ran (ran), an item equal to the marker is therefore the marker only
// where the clock steps back right after it, the restore's own step: the
// first instruction after the restored point starts no later than any
// instruction after it on the same path, the marker's included.
func trustedSuffix(items []rwHist, m marker, ran bool) (out []rwHist, atMarker bool) {
	strict := m.back && ran
	for i := len(items) - 1; i >= 0; i-- {
		it := items[i]
		if it.Blank {
			return items[i+1:], false
		}
		if m.is(it) && (!strict || (i+1 < len(items) && items[i+1].Clock <= it.Clock)) {
			return items[i+1:], true
		}
		if i > 0 && !items[i-1].Blank && items[i-1].Clock >= it.Clock {
			if m.is(items[i-1]) {
				continue // the marker, next round
			}
			return items[i:], false
		}
	}
	return items, false
}

// rewindTarget is a position to reach: its K and, when known, the registers
// the CPU has there (PC included).
type rewindTarget struct {
	K       uint64
	Regs    Registers
	HasRegs bool
}

// sameRegs compares what a history item and a stop both know: PC, A, X, Y,
// SP and the flags without B and the unused bit.
func sameRegs(a, b Registers) bool {
	const flags = 0xCF
	return a.PC == b.PC && a.A == b.A && a.X == b.X && a.Y == b.Y && a.SP == b.SP && a.P&flags == b.P&flags
}

func (it rwHist) regs() Registers {
	return Registers{PC: it.PC, A: it.A, X: it.X, Y: it.Y, SP: it.SP, P: it.P}
}

// rwState is the session's timeline and what it knows about the history.
type rwState struct {
	mu    sync.Mutex
	opt   RewindOptions
	tl    *timeline
	mark  marker
	baseK uint64 // K of the last restore by the debugger
	base  bool   // baseK is known (and mark belongs to it)
	curK  uint64 // K of the current public stop
	cur   bool
	// ran: the CPU ran since the last restore, so the newest history item
	// is new even when it equals the marker (a replay can pass the exact
	// point the marker was taken at).
	ran bool
	// baseRegs are the registers right after the last restore by the
	// debugger, raster position included (see player.adv).
	baseRegs Registers
}

func newRWState(opt RewindOptions) *rwState {
	return &rwState{opt: opt, tl: newTimeline(opt.Dir, opt.MemoryBytes)}
}

// info returns a copy of the timeline for the UI.
func (r *rwState) info(stopped bool) RewindInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	ri := RewindInfo{Enabled: true, Bytes: r.tl.bytes, Cap: r.tl.cap, CurrentK: r.curK, HasCurrent: r.cur && stopped}
	ri.Entries = make([]RewindEntry, len(r.tl.entries))
	for i, e := range r.tl.entries {
		ri.Entries[i] = *e
		ri.Entries[i].path = ""
		if ri.HasCurrent && e.K == r.curK {
			ri.Current = e.ID
		}
	}
	return ri
}
