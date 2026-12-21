package debugger

import (
	"context"
	"errors"
	"fmt"

	"pagezero/internal/vice/binmon"
)

// MaxWriteCountBytes is the largest range [Session.StartWriteCount] counts:
// one store checkpoint is set for every byte, and VICE tests every memory
// access against all of them, so the emulation slows down with the range.
const MaxWriteCountBytes = 64

// ErrWriteCountRange: the range to count writes in is empty, backwards or too
// large.
var ErrWriteCountRange = errors.New("debugger: the range to count writes in is invalid")

// ErrWriteCountDropped wraps the error of a write count that a new VICE
// refused (see Rebind): the count is gone.
var ErrWriteCountDropped = errors.New("debugger: the new emulator refused the write count")

// writeCount is the exact write counter: one non-stopping store checkpoint
// for each byte of the range. VICE counts the hits of a checkpoint whether
// or not it stops the CPU, so the counts are read back from the checkpoints.
type writeCount struct {
	start uint16
	nums  []uint32 // the checkpoint of byte start+i; 0 when it is not set
	base  []uint64 // the writes counted before a new VICE took over
	last  []uint64 // what the checkpoints reported at the last read, carried past 32 bits
}

// extendHits widens VICE's 32-bit hit count h to 64 bits, given the widened
// count of the previous read: a count lower than the previous low 32 bits
// went round once. A byte written every 4 cycles wraps after about 4.7
// hours; the count is read far more often than that while it is shown.
func extendHits(prev uint64, h uint32) uint64 {
	high := prev &^ 0xFFFFFFFF
	if h < uint32(prev) {
		high += 1 << 32
	}
	return high | uint64(h)
}

// WriteCounts is the number of stores to each byte of a range since the
// count was started: Counts[i] is for address Start+i.
type WriteCounts struct {
	Start  uint16
	Counts []uint64
}

// WriteCountRange returns the range that is being counted.
func (s *Session) WriteCountRange() (start, end uint16, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.wc == nil {
		return 0, 0, false
	}
	return s.wc.start, s.wc.start + uint16(len(s.wc.nums)-1), true
}

// StartWriteCount counts, from now on, every store to the bytes start..end
// (at most [MaxWriteCountBytes]). The program may be running; it is paused
// for the commands. A count that is running is replaced. The program does not
// stop at these writes, but the emulation gets slower the larger the range
// and the more the program writes. Remove the count with StopWriteCount.
func (s *Session) StartWriteCount(ctx context.Context, start, end uint16) error {
	if end < start || int(end)-int(start)+1 > MaxWriteCountBytes {
		return fmt.Errorf("%w: %s-%s, at most %d bytes", ErrWriteCountRange, hex4(start), hex4(end), MaxWriteCountBytes)
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if s.State() == Exited {
		return ErrExited
	}
	c, release, err := s.halted(ctx)
	defer release()
	if err != nil {
		return err
	}
	s.removeWriteCount(ctx, c)
	wc := &writeCount{start: start}
	n := int(end) - int(start) + 1
	wc.nums, wc.base, wc.last = make([]uint32, n), make([]uint64, n), make([]uint64, n)
	if err := s.installWriteCount(ctx, c, wc); err != nil {
		return err
	}
	s.mu.Lock()
	s.wc = wc
	s.mu.Unlock()
	return nil
}

// installWriteCount sets the checkpoints of wc. On failure none of wc stays
// set. The caller holds opMu and the CPU is halted.
func (s *Session) installWriteCount(ctx context.Context, c *binmon.Client, wc *writeCount) error {
	cctx, cancel := context.WithTimeout(ctx, 4*s.opt.CallTimeout)
	defer cancel()
	for i := range wc.nums {
		a := wc.start + uint16(i)
		cp, err := c.CheckpointSet(cctx, binmon.CheckpointSpec{Start: a, End: a, Op: binmon.OpStore, Stop: false, Enabled: true})
		if err == nil && cp.Stop {
			// A checkpoint that stops would halt the program at every write.
			_ = c.CheckpointDelete(cctx, cp.Number)
			err = errors.New("VICE sets the checkpoint to stop")
		}
		if err != nil {
			dctx, dcancel := context.WithTimeout(context.Background(), s.opt.CallTimeout)
			s.deleteNums(dctx, c, wc.nums)
			dcancel()
			s.mu.Lock()
			for j, n := range wc.nums {
				delete(s.cps, n)
				wc.nums[j] = 0
			}
			s.mu.Unlock()
			return fmt.Errorf("debugger: write count at %s: %w", hex4(a), err)
		}
		s.mu.Lock()
		wc.nums[i] = cp.Number
		s.cps[cp.Number] = cpOwner{tag: tagWriteCount}
		s.mu.Unlock()
	}
	return nil
}

// deleteNums deletes checkpoints (best effort).
func (s *Session) deleteNums(ctx context.Context, c *binmon.Client, nums []uint32) {
	for _, n := range nums {
		if n != 0 {
			_ = c.CheckpointDelete(ctx, n)
		}
	}
}

// removeWriteCount deletes the checkpoints of the count in VICE (best effort)
// and forgets the count. The caller holds opMu and the CPU is halted.
func (s *Session) removeWriteCount(ctx context.Context, c *binmon.Client) {
	s.mu.Lock()
	wc := s.wc
	s.wc = nil
	if wc != nil {
		for _, n := range wc.nums {
			delete(s.cps, n)
		}
	}
	s.mu.Unlock()
	if wc == nil {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 4*s.opt.CallTimeout)
	defer cancel()
	s.deleteNums(cctx, c, wc.nums)
}

// StopWriteCount removes the write count: its checkpoints are deleted in
// VICE, and the counts so far are returned (nil when no count ran). It is
// safe to call at any time, also after the emulator is gone.
func (s *Session) StopWriteCount(ctx context.Context) (*WriteCounts, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	return s.stopWriteCountLocked(ctx)
}

func (s *Session) stopWriteCountLocked(ctx context.Context) (*WriteCounts, error) {
	s.mu.Lock()
	wc := s.wc
	exited := s.state == Exited
	s.mu.Unlock()
	if wc == nil {
		return nil, nil
	}
	if exited {
		s.mu.Lock()
		s.wc = nil
		out := snapshotCounts(wc)
		s.mu.Unlock()
		return out, nil
	}
	c, release, err := s.halted(ctx)
	defer release()
	if err != nil {
		return nil, err
	}
	out, _ := s.readWriteCount(ctx, c, wc) // a failed read still removes
	s.removeWriteCount(ctx, c)
	if out == nil {
		s.mu.Lock()
		out = snapshotCounts(wc)
		s.mu.Unlock()
	}
	return out, nil
}

// snapshotCounts copies the counts; the caller holds s.mu.
func snapshotCounts(wc *writeCount) *WriteCounts {
	out := &WriteCounts{Start: wc.start, Counts: make([]uint64, len(wc.nums))}
	for i := range out.Counts {
		out.Counts[i] = wc.base[i] + wc.last[i]
	}
	return out
}

// WriteCounts reads the number of stores to each byte of the range since the
// count started. The program is paused for the read. It returns nil when no
// count runs.
func (s *Session) WriteCounts(ctx context.Context) (*WriteCounts, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	s.mu.Lock()
	wc := s.wc
	s.mu.Unlock()
	if wc == nil {
		return nil, nil
	}
	c, release, err := s.halted(ctx)
	defer release()
	if err != nil {
		return nil, err
	}
	return s.readWriteCount(ctx, c, wc)
}

// readWriteCount reads the hit counts of the checkpoints of wc. The caller
// holds opMu and the CPU is halted. Only the checkpoints of the count are
// used; the answer of VICE is checked, not trusted.
func (s *Session) readWriteCount(ctx context.Context, c *binmon.Client, wc *writeCount) (*WriteCounts, error) {
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	list, err := c.CheckpointList(cctx)
	if err != nil {
		return nil, err
	}
	hits := make(map[uint32]uint32, len(wc.nums))
	for _, cp := range list {
		hits[cp.Number] = cp.HitCount
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, n := range wc.nums {
		h, ok := hits[n]
		if !ok {
			return nil, fmt.Errorf("debugger: VICE lost the write checkpoint of %s", hex4(wc.start+uint16(i)))
		}
		wc.last[i] = extendHits(wc.last[i], h)
	}
	return snapshotCounts(wc), nil
}

// reinstallWriteCount sets the write count again in a new VICE, which counts
// from zero: what was counted so far is kept. The caller holds opMu and the
// CPU is halted.
func (s *Session) reinstallWriteCount(ctx context.Context, c *binmon.Client) {
	s.mu.Lock()
	wc := s.wc // its numbers were cleared by forgetInstalledLocked
	s.mu.Unlock()
	if wc == nil {
		return
	}
	if err := s.installWriteCount(ctx, c, wc); err != nil {
		s.mu.Lock()
		s.wc = nil
		s.mu.Unlock()
		s.report(fmt.Errorf("%w: %w", ErrWriteCountDropped, err))
	}
}
