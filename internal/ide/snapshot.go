package ide

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"

	"pagezero/internal/build"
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
		p.Entry.Build = c.buildStampOf(l)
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

// BuildStamp identifies the program the running emulator was started from (a
// fingerprint of the build output, taken when it was started or last
// patched, not of the file on disk now); "" without a session or when it
// could not be read. A snapshot keeps it, so a restore can say it was taken with another
// build.
func (c *Controller) BuildStamp() string {
	c.mu.Lock()
	l := c.sess
	c.mu.Unlock()
	if l == nil {
		return ""
	}
	return c.buildStampOf(l)
}

func (c *Controller) buildStampOf(l *live) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return l.stamp
}

// stampOfResult is the stamp of the output of a build, taken when the
// emulator starts running it.
func stampOfResult(res *build.Result) string {
	if res == nil || res.Output == "" {
		return ""
	}
	return fileStamp(res.Output)
}

// stampLimit is the most of a file the stamp reads (a disk image is 170 KiB,
// a cartridge up to a few MiB); a bigger one is stamped by size and time.
const stampLimit = 8 << 20

func fileStamp(path string) string {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return ""
	}
	if fi.Size() > stampLimit {
		return fmt.Sprintf("s%d-%d", fi.Size(), fi.ModTime().UnixNano())
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, stampLimit)); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil)[:12])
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
