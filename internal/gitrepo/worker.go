package gitrepo

import (
	"context"
	"sync"
	"time"
)

// Job is one piece of work for the Worker. Run runs in the worker's
// goroutine; Done is called later, from Poll, in the caller's goroutine.
type Job struct {
	// Name says what the job does ("push"); the window shows it while the
	// job runs.
	Name string
	// Key, when not empty, makes a job that waits in the queue replace
	// another with the same key (a burst of refreshes costs one).
	Key string
	// Network marks a job that can wait on a server; it gets a longer time
	// limit and the window offers to cancel it.
	Network bool
	// Timeout overrides the time limit; 0 means LocalTimeout, or
	// NetworkTimeout for a Network job.
	Timeout time.Duration
	Run     func(ctx context.Context) (any, error)
	Done    func(v any, err error)
}

// Finished is a job that ran, with its outcome.
type Finished struct {
	Job *Job
	Val any
	Err error
}

// Worker runs jobs one at a time, off the UI goroutine: git keeps locks
// in the repository, so two jobs at once would only fail. It starts its
// goroutine when there is work and ends it when the queue is empty, so an
// idle Worker costs nothing.
type Worker struct {
	wake func()

	mu      sync.Mutex
	queue   []*Job
	running *Job
	// head is true while queue[0] is the job that runs: a keyed job never
	// replaces it (it would be dropped when the running job ends).
	head   bool
	cancel context.CancelFunc
	done   []Finished
	closed bool
}

// NewWorker returns a Worker. wake is called from the worker's goroutine
// when a job has finished; it must be safe to call from there.
func NewWorker(wake func()) *Worker { return &Worker{wake: wake} }

// Submit queues a job.
func (w *Worker) Submit(j *Job) {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	if j.Key != "" {
		from := 0
		if w.head {
			from = 1
		}
		for i := from; i < len(w.queue); i++ {
			if w.queue[i].Key == j.Key {
				w.queue[i] = j
				w.mu.Unlock()
				return
			}
		}
	}
	w.queue = append(w.queue, j)
	start := w.running == nil && len(w.queue) == 1
	if start {
		w.running = j // reserve: no second goroutine starts meanwhile
	}
	w.mu.Unlock()
	if start {
		go w.work()
	}
}

// Busy returns the job that runs now, or nil. It also counts the jobs waiting.
func (w *Worker) Busy() (running *Job, waiting int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.running == nil {
		return nil, 0
	}
	return w.running, max(len(w.queue)-1, 0)
}

// Pending reports whether a job with the key runs or waits.
func (w *Worker) Pending(key string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.running != nil && w.running.Key == key {
		return true
	}
	for _, q := range w.queue {
		if q.Key == key {
			return true
		}
	}
	return false
}

// Cancel stops the job that runs and drops the ones waiting.
func (w *Worker) Cancel() {
	w.mu.Lock()
	c := w.cancel
	// The running job stays queue[0] until it ends; the rest go.
	if len(w.queue) > 1 {
		for _, j := range w.queue[1:] {
			w.done = append(w.done, Finished{Job: j, Err: &Error{Op: j.Name, Kind: KindCanceled, Code: -1}})
		}
		w.queue = w.queue[:1]
	}

	w.mu.Unlock()
	if c != nil {
		c()
	}
	if w.wake != nil {
		w.wake()
	}
}

// Close cancels everything; later jobs are ignored.
func (w *Worker) Close() {
	w.mu.Lock()
	w.closed = true
	w.mu.Unlock()
	w.Cancel()
}

// Poll returns the jobs finished since the last call, in order.
func (w *Worker) Poll() []Finished {
	w.mu.Lock()
	defer w.mu.Unlock()
	d := w.done
	w.done = nil
	return d
}

func (w *Worker) work() {
	for {
		w.mu.Lock()
		if len(w.queue) == 0 || w.closed {
			w.queue, w.running, w.cancel, w.head = nil, nil, nil, false
			w.mu.Unlock()
			return
		}
		j := w.queue[0]
		w.running = j
		w.head = true
		ctx, cancel := context.WithCancel(context.Background())
		w.cancel = cancel
		w.mu.Unlock()

		timeout := j.Timeout
		if timeout <= 0 {
			timeout = LocalTimeout
			if j.Network {
				timeout = NetworkTimeout
			}
		}
		tctx, tcancel := context.WithTimeout(ctx, timeout)
		var v any
		var err error
		func() {
			defer func() {
				if r := recover(); r != nil {
					err = &Error{Op: j.Name, Code: -1, Msg: "internal error"}
				}
			}()
			v, err = j.Run(tctx)
		}()
		tcancel()
		cancel()

		w.mu.Lock()
		if len(w.queue) > 0 {
			w.queue = w.queue[1:]
		}
		w.head = false
		w.cancel = nil
		w.done = append(w.done, Finished{Job: j, Val: v, Err: err})
		w.mu.Unlock()
		if w.wake != nil {
			w.wake()
		}
	}
}
