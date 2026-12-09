package debugger

import (
	"context"
	"fmt"
)

// rwMachine is what the replay needs of the emulator; the VICE side is
// viceMachine (rewindvice.go), the tests use a simulated CPU.
type rwMachine interface {
	// dump writes the machine to a snapshot file, undump restores one and
	// leaves the CPU halted.
	dump(ctx context.Context, path string) error
	undump(ctx context.Context, path string) error
	// advance runs n instructions (1 to 65535), or fewer when an enabled
	// checkpoint stops the CPU first (hit is then true).
	advance(ctx context.Context, n int) (hit bool, err error)
	// history returns up to n of the newest history items, oldest first,
	// without any order checks.
	history(ctx context.Context, n int) ([]rwHist, error)
	registers(ctx context.Context) (Registers, error)
	// search enables (or disables) the checkpoints of a Run Back search.
	search(ctx context.Context, on bool) error
}

// Bounds of the replay.
const (
	maxAdvance = 65535
	// maxRunBackCycles bounds the replay of one Run Back search: about 20
	// seconds of a C64's time, a second or two at full speed.
	maxRunBackCycles = 20_000_000
	maxRunBackHits   = 20_000
	// maxScanRounds bounds the advances of one scan.
	maxScanRounds = 1 << 16
)

// player runs the rewind algorithms on a machine and a session's timeline.
// It runs under the session's operation lock; it takes rw.mu only around
// the timeline's data.
type player struct {
	m       rwMachine
	rw      *rwState
	histCap int // instructions the emulator's history holds
	// entryHit tells whether a recorded point is itself a hit of the
	// current Run Back search (an advance never reports the checkpoint it
	// starts on).
	entryHit func(e *RewindEntry) bool
	// match, when set, makes Run Back find its hits in the CPU history of
	// a replay that does not stop (searchIntervalScan): it tells whether
	// the instruction of an item is a hit. Without it the search stops at
	// checkpoints (searchInterval), the fallback for what the history
	// cannot show (memory accesses, conditions).
	match func(h rwHist) bool
	// replayed counts the cycles run during a search.
	replayed uint64
}

// minScanHistory is the shortest CPU history a scanning Run Back uses.
const minScanHistory = 64

func (p *player) lastItems(ctx context.Context, n int) ([]rwHist, bool, error) {
	n = min(max(n, 1), max(p.histCap, 1))
	items, err := p.m.history(ctx, n)
	if err != nil {
		return nil, false, err
	}
	p.rw.mu.Lock()
	m, ran := p.rw.mark, p.rw.ran
	p.rw.mu.Unlock()
	tr, at := trustedSuffix(items, m, ran)
	return tr, at, nil
}

// lastK is the K of the machine now, from the newest history item (or the
// restored point when nothing ran since).
func (p *player) lastK(ctx context.Context) (uint64, bool, error) {
	items, err := p.m.history(ctx, 1)
	if err != nil {
		return 0, false, err
	}
	p.rw.mu.Lock()
	defer p.rw.mu.Unlock()
	return kOf(items, p.rw.mark, p.rw.baseK, p.rw.base, p.rw.ran)
}

// kOf is the K the newest history item gives.
func kOf(items []rwHist, m marker, baseK uint64, base, ran bool) (uint64, bool, error) {
	if len(items) == 0 {
		return 0, false, nil
	}
	it := items[len(items)-1]
	if m.is(it) && !ran {
		return baseK, base, nil
	}
	if it.Blank {
		return 0, false, nil
	}
	return it.Clock, true, nil
}

// restore undumps an entry and notes the marker for the history.
func (p *player) restore(ctx context.Context, e *RewindEntry) error {
	items, err := p.m.history(ctx, 1)
	if err != nil {
		return err
	}
	if err := p.m.undump(ctx, e.path); err != nil {
		return err
	}
	regs, err := p.m.registers(ctx)
	if err != nil {
		return err
	}
	p.rw.mu.Lock()
	p.rw.mark = marker{}
	if len(items) == 1 && !items[0].Blank {
		p.rw.mark = marker{valid: true, clock: items[0].Clock, pc: items[0].PC, back: e.K < items[0].Clock}
	}
	p.rw.baseK, p.rw.base, p.rw.ran, p.rw.baseRegs = e.K, true, false, regs
	p.rw.mu.Unlock()
	return nil
}

// adv runs the machine and notes that it ran since the restore.
//
// VICE's first Advance after an undump now and then runs one instruction
// fewer than asked, so Advance(1) runs none. Nothing in the history shows
// that (the newest item is still the marker, which a replay could also
// reach), so after the first advance since a restore that stopped no
// checkpoint, the CPU is checked to be still at the restored point: the
// marker on top of the history and the very same registers and raster
// position. Then the advance is repeated once. A shortfall of one in a
// longer advance is made up by advanceTo, and the scans go by the clock.
func (p *player) adv(ctx context.Context, n int) (bool, error) {
	p.rw.mu.Lock()
	first := !p.rw.ran
	p.rw.ran = true
	p.rw.mu.Unlock()
	hit, err := p.m.advance(ctx, n)
	if err != nil || hit || !first {
		return hit, err
	}
	idle, err := p.idle(ctx)
	if err != nil || !idle {
		return false, err
	}
	hit, err = p.m.advance(ctx, n)
	if err != nil || hit {
		return hit, err
	}
	if idle, err = p.idle(ctx); err != nil {
		return false, err
	} else if idle {
		return false, fmt.Errorf("%w: the CPU does not move", ErrRewindDiverged)
	}
	return false, nil
}

// idle reports that the CPU has not run since the last restore.
func (p *player) idle(ctx context.Context) (bool, error) {
	items, err := p.m.history(ctx, 1)
	if err != nil {
		return false, err
	}
	p.rw.mu.Lock()
	m, want := p.rw.mark, p.rw.baseRegs
	p.rw.mu.Unlock()
	if len(items) == 0 || items[0].Blank {
		if m.valid {
			return false, nil
		}
	} else if !m.is(items[0]) {
		return false, nil
	}
	regs, err := p.m.registers(ctx)
	if err != nil {
		return false, err
	}
	same := sameRegs(regs, want) && regs.HasRaster == want.HasRaster &&
		regs.Raster == want.Raster && regs.Cycle == want.Cycle
	return same, nil
}

// advanceN runs exactly n instructions (in chunks), with no checkpoint
// enabled.
func (p *player) advanceN(ctx context.Context, n int) error {
	for n > 0 {
		c := min(n, maxAdvance)
		if _, err := p.adv(ctx, c); err != nil {
			return err
		}
		n -= c
	}
	return nil
}

// maxShortfall bounds the instructions advanceTo adds when the emulator
// ran fewer than asked.
const maxShortfall = 4

// advanceTo runs n instructions towards the position with K kt. VICE's
// first Advance after an undump now and then runs one instruction fewer
// than asked (seen after a pause, with the same snapshot and count both
// ways), so a run that ended short of kt goes on one instruction at a time,
// a few at most; verify then checks the position is exactly kt.
func (p *player) advanceTo(ctx context.Context, n int, kt uint64) error {
	if err := p.advanceN(ctx, n); err != nil {
		return err
	}
	for range maxShortfall {
		k, ok, err := p.lastK(ctx)
		if err != nil {
			return err
		}
		if !ok || k >= kt {
			return nil
		}
		if _, err := p.adv(ctx, 1); err != nil {
			return err
		}
	}
	return nil
}

// countFromHistory counts the instructions from entry s to the position
// with K kt in the trusted history, when it covers both.
func (p *player) countFromHistory(ctx context.Context, s *RewindEntry, kt uint64) (int, bool, error) {
	tr, atMarker, err := p.lastItems(ctx, p.histCap)
	if err != nil {
		return 0, false, err
	}
	p.rw.mu.Lock()
	baseK, base := p.rw.baseK, p.rw.base
	p.rw.mu.Unlock()
	j := -1
	for k := len(tr) - 1; k >= 0; k-- {
		if tr[k].Clock == kt {
			j = k
			break
		}
		if tr[k].Clock < kt {
			break
		}
	}
	if j < 0 {
		return 0, false, nil
	}
	i := -2
	if atMarker && base && baseK == s.K {
		i = -1
	} else {
		for k := j - 1; k >= 0; k-- {
			if tr[k].Clock == s.K {
				i = k
				break
			}
			if tr[k].Clock < s.K {
				break
			}
		}
	}
	if i == -2 {
		return 0, false, nil
	}
	return j - i, true, nil
}

// scanCount restores s and runs forward in chunks until the clock passes
// kt, then counts back in the history. done reports that the machine
// stopped exactly at kt (nothing more to do).
func (p *player) scanCount(ctx context.Context, s *RewindEntry, kt uint64) (n int, done bool, err error) {
	if err := p.restore(ctx, s); err != nil {
		return 0, false, err
	}
	total := 0
	k := s.K
	limit := max(min(maxAdvance, p.histCap-1), 1)
	for round := 0; ; round++ {
		if round > maxScanRounds {
			return 0, false, ErrRewindTooFar
		}
		if k == kt {
			return total, true, nil
		}
		if k > kt {
			break
		}
		chunk := int(min((kt-k)/8, uint64(limit)))
		chunk = max(chunk, 1)
		if _, err := p.adv(ctx, chunk); err != nil {
			return 0, false, err
		}
		total += chunk
		nk, ok, err := p.lastK(ctx)
		if err != nil {
			return 0, false, err
		}
		if !ok || nk <= k {
			return 0, false, fmt.Errorf("%w: the CPU does not move (a JAM?)", ErrRewindDiverged)
		}
		k = nk
	}
	tr, _, err := p.lastItems(ctx, p.histCap)
	if err != nil {
		return 0, false, err
	}
	for j := len(tr) - 1; j >= 0; j-- {
		if tr[j].Clock == kt {
			return total - (len(tr) - 1 - j), false, nil
		}
		if tr[j].Clock < kt {
			// No instruction started at kt in this run.
			return 0, false, ErrRewindDiverged
		}
	}
	return 0, false, ErrRewindTooFar
}

// reach brings the machine to target t and checks it got there.
func (p *player) reach(ctx context.Context, t rewindTarget) error {
	p.rw.mu.Lock()
	s := p.rw.tl.atOrBefore(t.K)
	p.rw.mu.Unlock()
	if s == nil {
		return ErrRewindNoEarlier
	}
	if s.K == t.K {
		if err := p.restore(ctx, s); err != nil {
			return err
		}
		return p.verify(ctx, t)
	}
	n, ok, err := p.countFromHistory(ctx, s, t.K)
	if err != nil {
		return err
	}
	if !ok {
		var done bool
		n, done, err = p.scanCount(ctx, s, t.K)
		if err != nil {
			return err
		}
		if done {
			return p.verify(ctx, t)
		}
	}
	if err := p.restore(ctx, s); err != nil {
		return err
	}
	if err := p.advanceTo(ctx, n, t.K); err != nil {
		return err
	}
	return p.verify(ctx, t)
}

// verify checks that the machine is at t.
func (p *player) verify(ctx context.Context, t rewindTarget) error {
	k, ok, err := p.lastK(ctx)
	if err != nil {
		return err
	}
	if !ok || k != t.K {
		return fmt.Errorf("%w: arrived at cycle %d, not %d", ErrRewindDiverged, k, t.K)
	}
	if t.HasRegs {
		regs, err := p.m.registers(ctx)
		if err != nil {
			return err
		}
		if !sameRegs(regs, t.Regs) {
			return fmt.Errorf("%w: PC $%04x A $%02x X $%02x Y $%02x SP $%02x, recorded PC $%04x A $%02x X $%02x Y $%02x SP $%02x",
				ErrRewindDiverged, regs.PC, regs.A, regs.X, regs.Y, regs.SP, t.Regs.PC, t.Regs.A, t.Regs.X, t.Regs.Y, t.Regs.SP)
		}
	}
	p.rw.mu.Lock()
	p.rw.curK, p.rw.cur = t.K, true
	p.rw.mu.Unlock()
	return nil
}

// current returns the K of the current position.
func (p *player) current() (uint64, error) {
	p.rw.mu.Lock()
	defer p.rw.mu.Unlock()
	if !p.rw.cur {
		return 0, ErrRewindUnknown
	}
	return p.rw.curK, nil
}

// freshHistory returns the trusted history at the current position,
// replaying from the previous entry first when there is none (right after
// a restore). base is the K before tr[0]: known when the history starts at
// a restored point.
func (p *player) freshHistory(ctx context.Context, cur uint64, want int) (tr []rwHist, base uint64, hasBase bool, err error) {
	tr, atMarker, err := p.lastItems(ctx, want)
	if err != nil {
		return nil, 0, false, err
	}
	p.rw.mu.Lock()
	bk, b := p.rw.baseK, p.rw.base
	p.rw.mu.Unlock()
	if len(tr) >= 2 || (len(tr) == 1 && atMarker && b) {
		return tr, bk, atMarker && b, nil
	}
	// Nothing ran since the last restore: replay from the entry before.
	p.rw.mu.Lock()
	prev := p.rw.tl.before(cur)
	here := p.rw.tl.at(cur)
	p.rw.mu.Unlock()
	if prev == nil {
		return nil, 0, false, ErrRewindNoEarlier
	}
	t := rewindTarget{K: cur}
	if here != nil {
		t.Regs, t.HasRegs = here.Registers, true
	}
	if err := p.reachFrom(ctx, prev, t); err != nil {
		return nil, 0, false, err
	}
	tr, atMarker, err = p.lastItems(ctx, want)
	if err != nil {
		return nil, 0, false, err
	}
	p.rw.mu.Lock()
	bk, b = p.rw.baseK, p.rw.base
	p.rw.mu.Unlock()
	return tr, bk, atMarker && b, nil
}

// reachFrom is reach that starts at a given entry, by a scan.
func (p *player) reachFrom(ctx context.Context, s *RewindEntry, t rewindTarget) error {
	n, done, err := p.scanCount(ctx, s, t.K)
	if err != nil {
		return err
	}
	if !done {
		if err := p.restore(ctx, s); err != nil {
			return err
		}
		if err := p.advanceTo(ctx, n, t.K); err != nil {
			return err
		}
	}
	return p.verify(ctx, t)
}

// before returns the target "just before item i of tr ran".
func before(tr []rwHist, i int, base uint64, hasBase bool) (rewindTarget, bool) {
	t := rewindTarget{Regs: tr[i].regs(), HasRegs: true}
	switch {
	case i >= 1:
		t.K = tr[i-1].Clock
	case hasBase:
		t.K = base
	default:
		return t, false
	}
	return t, true
}

// stepBack goes to the position before the last instruction.
func (p *player) stepBack(ctx context.Context) error {
	cur, err := p.current()
	if err != nil {
		return err
	}
	tr, base, hasBase, err := p.freshHistory(ctx, cur, 2)
	if err != nil {
		return err
	}
	if len(tr) == 0 {
		return ErrRewindNoEarlier
	}
	t, ok := before(tr, len(tr)-1, base, hasBase)
	if !ok {
		return ErrRewindTooFar
	}
	return p.reach(ctx, t)
}

// errOverSearch: Step Back Over must search for the JSR (see stepBackOver).
type errOverSearch struct {
	jsr uint16
	sp  uint8
}

func (e errOverSearch) Error() string {
	return fmt.Sprintf("debugger: the call at $%04x is not in the history", e.jsr)
}

// stepBackOver goes to the previous instruction at the same stack depth:
// over a subroutine that just returned (RTS) to its JSR, over an interrupt
// that just ended (RTI) to the instruction before it; else one instruction.
func (p *player) stepBackOver(ctx context.Context, sp uint8, pc uint16) error {
	cur, err := p.current()
	if err != nil {
		return err
	}
	tr, base, hasBase, err := p.freshHistory(ctx, cur, p.histCap)
	if err != nil {
		return err
	}
	if len(tr) == 0 {
		return ErrRewindNoEarlier
	}
	last := len(tr) - 1
	if op := tr[last].Op; op != 0x60 && op != 0x40 {
		t, ok := before(tr, last, base, hasBase)
		if !ok {
			return ErrRewindTooFar
		}
		return p.reach(ctx, t)
	}
	for i := last - 1; i >= 0; i-- {
		if tr[i].SP == sp {
			t, ok := before(tr, i, base, hasBase)
			if !ok {
				break
			}
			return p.reach(ctx, t)
		}
	}
	if tr[last].Op == 0x60 && pc >= 3 {
		return errOverSearch{jsr: pc - 3, sp: sp}
	}
	return ErrRewindTooFar
}

// runBack searches the timeline backwards from the current position for the
// newest hit of the search checkpoints (the session has set them up,
// disabled) and goes there.
func (p *player) runBack(ctx context.Context) error {
	cur, err := p.current()
	if err != nil {
		return err
	}
	end := cur
	p.replayed = 0
	for {
		p.rw.mu.Lock()
		s := p.rw.tl.before(end)
		p.rw.mu.Unlock()
		if s == nil {
			return ErrRewindNotFound
		}
		var hit rewindTarget
		var found bool
		if p.match != nil && p.histCap >= minScanHistory {
			hit, found, err = p.searchIntervalScan(ctx, s, end, cur)
		} else {
			hit, found, err = p.searchInterval(ctx, s, end, cur)
		}
		if err != nil {
			return err
		}
		if !found && p.entryHit != nil && p.entryHit(s) {
			hit, found = rewindTarget{K: s.K, Regs: s.Registers, HasRegs: true}, true
		}
		if found {
			if err := p.m.search(ctx, false); err != nil {
				return err
			}
			return p.reach(ctx, hit)
		}
		if p.replayed > maxRunBackCycles {
			return ErrRewindNotFound
		}
		end = s.K
	}
}

// searchIntervalScan replays from s up to end without a checkpoint and
// reads the CPU history after every chunk: the newest item that matches
// before cur is the hit. A hot loop with a breakpoint costs one history
// read per chunk instead of one stop (and a few commands) per hit, which
// VICE does not always survive by the thousand.
func (p *player) searchIntervalScan(ctx context.Context, s *RewindEntry, end, cur uint64) (rewindTarget, bool, error) {
	var best rewindTarget
	found := false
	if err := p.m.search(ctx, false); err != nil {
		return best, false, err
	}
	if err := p.restore(ctx, s); err != nil {
		return best, false, err
	}
	limit := max(min(maxAdvance, p.histCap-1), 1)
	k := s.K
	for k < end {
		if err := ctx.Err(); err != nil {
			return best, false, err
		}
		// At least two cycles an instruction: a chunk rarely runs far past
		// end, and never past what the history holds.
		chunk := int(min(max((end-k)/2, 1), uint64(limit)))
		if _, err := p.adv(ctx, chunk); err != nil {
			return best, false, err
		}
		tr, atMarker, err := p.lastItems(ctx, chunk+1)
		if err != nil {
			return best, false, err
		}
		// The items of this chunk follow the instruction at k (or the
		// restored point, when the history starts there).
		start := len(tr)
		for start > 0 && tr[start-1].Clock > k {
			start--
		}
		if start == len(tr) || tr[len(tr)-1].Clock <= k {
			return best, false, fmt.Errorf("%w: the CPU does not move (a JAM?)", ErrRewindDiverged)
		}
		if start == 0 && !(atMarker && k == s.K) {
			return best, false, fmt.Errorf("%w: the CPU history does not hold a whole chunk", ErrRewindTooFar)
		}
		prev := k
		for i := start; i < len(tr); i++ {
			if i > start {
				prev = tr[i-1].Clock
			}
			if prev < cur && prev <= end && p.match(tr[i]) {
				best, found = rewindTarget{K: prev, Regs: tr[i].regs(), HasRegs: true}, true
			}
		}
		nk := tr[len(tr)-1].Clock
		p.replayed += nk - k
		k = nk
		if p.replayed > maxRunBackCycles {
			break
		}
	}
	return best, found, nil
}

// searchInterval replays from s up to end with the search checkpoints on
// and returns the newest hit before cur.
func (p *player) searchInterval(ctx context.Context, s *RewindEntry, end, cur uint64) (rewindTarget, bool, error) {
	var best rewindTarget
	found := false
	if err := p.m.search(ctx, false); err != nil {
		return best, false, err
	}
	if err := p.restore(ctx, s); err != nil {
		return best, false, err
	}
	if err := p.m.search(ctx, true); err != nil {
		return best, false, err
	}
	k := s.K
	hits := 0
	for k < end {
		if err := ctx.Err(); err != nil {
			return best, false, err
		}
		chunk := int(min(max((end-k)/8, 1), maxAdvance))
		hit, err := p.adv(ctx, chunk)
		if err != nil {
			return best, false, err
		}
		nk, ok, err := p.lastK(ctx)
		if err != nil {
			return best, false, err
		}
		if !ok || nk < k || (nk == k && !hit) {
			return best, false, fmt.Errorf("%w: the CPU does not move (a JAM?)", ErrRewindDiverged)
		}
		p.replayed += nk - k
		k = nk
		if hit && k < cur && k <= end {
			// Only the K: a search can stop thousands of times, and every
			// command to VICE counts (reach checks the K, deterministic
			// replay does the rest).
			best, found = rewindTarget{K: k}, true
			hits++
			if hits > maxRunBackHits {
				return best, false, fmt.Errorf("%w: more than %d hits", ErrRewindTooFar, maxRunBackHits)
			}
		}
		if p.replayed > maxRunBackCycles {
			break
		}
	}
	return best, found, nil
}
