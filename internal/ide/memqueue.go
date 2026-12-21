package ide

import "errors"

// ErrWritesBusy is returned for a memory write that does not fit in the
// queue: the emulator has not taken the earlier ones yet.
var ErrWritesBusy = errors.New("ide: the emulator is busy; earlier memory writes are still waiting")

// Bounds of a queue of memory writes. A write waits while VICE is slow or the
// CPU is held by a long job (a measurement, a profile read); a sprite drag
// with live edit makes one write per change.
const (
	maxMemJobs  = 256
	maxMemBytes = 1 << 20
)

// memQueue holds the memory writes waiting for the emulator, in order. A new
// write is merged into a waiting one when that keeps the result the same:
// the newest waiting write that overlaps it or touches it takes its bytes
// (the new bytes win), as no later waiting write touches the range. So a run
// of edits of the same bytes keeps one job and the last values.
type memQueue struct {
	jobs  []memJob
	bytes int
}

// add queues a write, merged when it can be. It refuses the write with
// ErrWritesBusy when the queue is full.
func (q *memQueue) add(addr uint16, data []byte) error {
	lo, hi := int(addr), int(addr)+len(data) // [lo, hi)
	for i := len(q.jobs) - 1; i >= 0; i-- {
		j := &q.jobs[i]
		jlo, jhi := int(j.addr), int(j.addr)+len(j.data)
		if hi < jlo || lo > jhi {
			continue // apart: the order of the two does not matter
		}
		nlo, nhi := min(lo, jlo), max(hi, jhi)
		if q.bytes-len(j.data)+(nhi-nlo) > maxMemBytes {
			return ErrWritesBusy
		}
		merged := j.data
		if nlo != jlo || nhi != jhi {
			merged = make([]byte, nhi-nlo)
			copy(merged[jlo-nlo:], j.data)
		}
		copy(merged[lo-nlo:], data)
		q.bytes += len(merged) - len(j.data)
		j.addr, j.data = uint16(nlo), merged
		return nil
	}
	if len(q.jobs) >= maxMemJobs || q.bytes+len(data) > maxMemBytes {
		return ErrWritesBusy
	}
	q.jobs = append(q.jobs, memJob{addr: addr, data: append([]byte(nil), data...)})
	q.bytes += len(data)
	return nil
}

// next takes the oldest write; ok is false when none waits.
func (q *memQueue) next() (memJob, bool) {
	if len(q.jobs) == 0 {
		return memJob{}, false
	}
	j := q.jobs[0]
	q.jobs[0] = memJob{}
	q.jobs = q.jobs[1:]
	q.bytes -= len(j.data)
	if len(q.jobs) == 0 {
		q.jobs = nil // let the backing array go
	}
	return j, true
}

// len is the number of waiting writes.
func (q *memQueue) len() int { return len(q.jobs) }
