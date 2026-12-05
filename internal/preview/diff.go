package preview

import (
	"context"
	"errors"
	"sync"
	"time"

	"pagezero/internal/toolchain"
)

// External returns the providers that run another program, for the tools of
// the user's settings. The service builds them on demand (Refresh), or on
// every edit once the folder is trusted.
func External(t ToolSource) []Provider {
	return []Provider{C{Tools: t}, Prog8{Tools: t}, MoSpeed{Tools: t}}
}

// CompilerResult is what one compiler made of the file.
type CompilerResult struct {
	Kind  toolchain.Kind
	Funcs []FuncStat
	// Total is the sum over the functions.
	Total FuncStat
	// Err is why there are no figures: the compiler is not set up, it timed
	// out, or its output could not be read.
	Err error
	// Errors is the number of compile errors; the figures of such a run are
	// empty.
	Errors int
	Diags  []string
}

// Cell is one compiler's figures for one function.
type Cell struct {
	Present   bool
	Bytes     int
	MinCycles int
	MaxCycles int
}

// DiffRow is one function across the compilers, in the order of
// DiffTable.Kinds.
type DiffRow struct {
	Name  string
	Cells []Cell
}

// DiffTable is the function size and cycles of the compilers side by side.
type DiffTable struct {
	Kinds []toolchain.Kind
	Rows  []DiffRow
	// Totals has one cell per compiler: the sum over all its functions.
	Totals []Cell
	// Failed lists the compilers without figures, with the reason.
	Failed map[toolchain.Kind]error
}

// MaxDiffRows caps the rows of a table.
const MaxDiffRows = 2000

// MakeDiff builds the table of the results. The rows are the functions in
// the order they first appear, compiler by compiler, so the functions of the
// first compiler come in its address order.
func MakeDiff(results []CompilerResult) DiffTable {
	t := DiffTable{Failed: map[toolchain.Kind]error{}}
	idx := map[string]int{}
	for ci, r := range results {
		t.Kinds = append(t.Kinds, r.Kind)
		t.Totals = append(t.Totals, Cell{Present: r.Err == nil && r.Errors == 0, Bytes: r.Total.Bytes, MinCycles: r.Total.MinCycles, MaxCycles: r.Total.MaxCycles})
		switch {
		case r.Err != nil:
			t.Failed[r.Kind] = r.Err
			continue
		case r.Errors > 0:
			t.Failed[r.Kind] = errors.New("compile errors")
			continue
		}
		for _, f := range r.Funcs {
			i, ok := idx[f.Name]
			if !ok {
				if len(t.Rows) >= MaxDiffRows {
					continue
				}
				i = len(t.Rows)
				idx[f.Name] = i
				t.Rows = append(t.Rows, DiffRow{Name: f.Name, Cells: make([]Cell, len(results))})
			}
			t.Rows[i].Cells[ci] = Cell{Present: true, Bytes: f.Bytes, MinCycles: f.MinCycles, MaxCycles: f.MaxCycles}
		}
	}
	return t
}

// Compare previews the file with each compiler in turn and returns the
// figures per compiler. A compiler that is not set up, fails or times out
// gets an Err; the others still give their figures. It returns early with
// ctx.Err() when ctx is done.
func (c C) Compare(ctx context.Context, req Request, kinds []toolchain.Kind) ([]CompilerResult, error) {
	out := make([]CompilerResult, 0, len(kinds))
	for _, k := range kinds {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		r := CompilerResult{Kind: k}
		l, err := c.BuildWith(ctx, req, k)
		switch {
		case err != nil && ctx.Err() != nil:
			return nil, ctx.Err()
		case err != nil:
			r.Err = err
		default:
			r.Errors, r.Diags, r.Funcs = l.Errors, l.Diags, l.Funcs
			for _, f := range l.Funcs {
				r.Total.Bytes += f.Bytes
				r.Total.MinCycles += f.MinCycles
				r.Total.MaxCycles += f.MaxCycles
			}
		}
		out = append(out, r)
	}
	return out, nil
}

// DiffOutcome is the result of one comparison.
type DiffOutcome struct {
	Seq     uint64
	Entry   string
	Table   DiffTable
	Results []CompilerResult
	Err     error
	Elapsed time.Duration
}

// Differ runs the comparison of compilers off the UI goroutine, one at a
// time: a new Start cancels the run in progress. It starts nothing by
// itself, so a hidden or idle panel costs nothing.
type Differ struct {
	c    C
	wake func()

	mu     sync.Mutex
	seq    uint64
	cancel context.CancelFunc
	out    *DiffOutcome
	closed bool
}

// NewDiffer makes a Differ; wake (may be nil) is called when an outcome is
// ready and must not block.
func NewDiffer(c C, wake func()) *Differ { return &Differ{c: c, wake: wake} }

// Start compares the compilers that are set up, or kinds when it is not
// empty.
func (d *Differ) Start(req Request, kinds []toolchain.Kind) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return
	}
	if d.cancel != nil {
		d.cancel()
	}
	d.seq++
	seq := d.seq
	d.out = nil
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	if len(kinds) == 0 {
		kinds = []toolchain.Kind{toolchain.CC65, toolchain.Oscar64, toolchain.LLVMMOS}
	}
	go func() {
		start := time.Now()
		var res []CompilerResult
		var err error
		func() {
			defer func() {
				if r := recover(); r != nil {
					err = errors.New("preview: comparison failed")
				}
			}()
			res, err = d.c.Compare(ctx, req, kinds)
		}()
		d.mu.Lock()
		cur := seq == d.seq && !d.closed && ctx.Err() == nil
		if cur {
			d.out = &DiffOutcome{Seq: seq, Entry: req.Entry, Results: res, Table: MakeDiff(res), Err: err, Elapsed: time.Since(start)}
			d.cancel = nil
		}
		d.mu.Unlock()
		cancel()
		if cur && d.wake != nil {
			d.wake()
		}
	}()
}

// Running reports whether a comparison is in progress.
func (d *Differ) Running() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.cancel != nil
}

// Take returns the outcome made since the last Take, if any.
func (d *Differ) Take() (DiffOutcome, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.out == nil {
		return DiffOutcome{}, false
	}
	o := *d.out
	d.out = nil
	return o, true
}

// Stop cancels the run in progress and drops its outcome.
func (d *Differ) Stop() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.seq++
	d.out = nil
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
}

// Close stops the Differ for good.
func (d *Differ) Close() {
	d.Stop()
	d.mu.Lock()
	d.closed = true
	d.mu.Unlock()
}
