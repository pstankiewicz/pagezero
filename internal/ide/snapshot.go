package ide

import (
	"context"

	"pagezero/internal/snapshot"
)

// VICE snapshots: the state of the whole machine saved to a file in the
// project (see package snapshot) and restored later, "go back to the moment
// before the bug". The files are written and read by VICE through the binary
// monitor's dump and undump commands.

// snapshotTimeout bounds a dump or an undump: VICE writes the 64 KiB of RAM
// and the state of every chip, which takes a moment even on a slow disk.
const snapshotTimeout = 4 * callTimeout

// SaveSnapshot saves the state of the running emulator into the store of the
// project, in the background. An empty name becomes the date and time. The
// outcome is KindSnapshotSaved or KindSnapshotFailed. It returns ErrBusy
// while a job is running and ErrNoSession without an emulator.
func (c *Controller) SaveSnapshot(st *snapshot.Store, name, note string) error {
	return c.snapshotJob(func(ctx context.Context, l *live) func(*Status) {
		p, err := st.Begin(name, note, l.job.Target)
		if err != nil {
			return failSnapshot(err)
		}
		if err := c.dump(ctx, l, p.Path); err != nil {
			st.Abort(p)
			return failSnapshot(err)
		}
		e, err := st.Commit(p)
		if err != nil {
			st.Abort(p)
			return failSnapshot(err)
		}
		return func(s *Status) { s.Kind = KindSnapshotSaved; s.Snapshot = e.Name }
	})
}

// RestoreSnapshot puts the emulator back into the state of a snapshot, in the
// background. The program runs on from there (the debugger stays attached and
// keeps its breakpoints). The outcome is KindSnapshotRestored or
// KindSnapshotFailed.
func (c *Controller) RestoreSnapshot(st *snapshot.Store, id string) error {
	return c.snapshotJob(func(ctx context.Context, l *live) func(*Status) {
		path, err := st.Path(id)
		if err != nil {
			return failSnapshot(err)
		}
		name := id
		if list, err := st.List(); err == nil {
			for _, e := range list {
				if e.ID == id {
					name = e.Name
				}
			}
		}
		if err := c.undump(ctx, l, path); err != nil {
			return failSnapshot(err)
		}
		return func(s *Status) { s.Kind = KindSnapshotRestored; s.Snapshot = name }
	})
}

func failSnapshot(err error) func(*Status) {
	return func(s *Status) { s.Kind = KindSnapshotFailed; s.Err = err }
}

// snapshotJob runs f on the running emulator as the one job of the controller.
func (c *Controller) snapshotJob(f func(ctx context.Context, l *live) func(*Status)) error {
	c.mu.Lock()
	if c.busy || c.shut {
		c.mu.Unlock()
		return ErrBusy
	}
	l := c.sess
	if l == nil {
		c.mu.Unlock()
		return ErrNoSession
	}
	c.busy = true
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.mu.Unlock()
	go c.goDo(cancel, func() func(*Status) {
		sctx, scancel := context.WithTimeout(ctx, snapshotTimeout)
		defer scancel()
		return f(sctx, l)
	})
	return nil
}

func (c *Controller) dump(ctx context.Context, l *live, path string) error {
	if l.dbg != nil {
		return l.dbg.sess.SaveSnapshot(ctx, path)
	}
	cl, err := monitorOf(l.sess)
	if err != nil {
		return err
	}
	c.mon.Lock()
	defer c.mon.Unlock()
	defer func() { _ = cl.Resume(context.WithoutCancel(ctx)) }()
	return cl.Dump(ctx, path, false, true)
}

func (c *Controller) undump(ctx context.Context, l *live, path string) error {
	if l.dbg != nil {
		err := l.dbg.sess.LoadSnapshot(ctx, path)
		l.dbg.mu.Lock()
		l.dbg.gen++ // what the panels show is stale
		l.dbg.mu.Unlock()
		l.dbg.notify()
		return err
	}
	cl, err := monitorOf(l.sess)
	if err != nil {
		return err
	}
	c.mon.Lock()
	defer c.mon.Unlock()
	defer func() { _ = cl.Resume(context.WithoutCancel(ctx)) }()
	return cl.Undump(ctx, path)
}
