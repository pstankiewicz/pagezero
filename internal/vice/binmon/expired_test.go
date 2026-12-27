package binmon

import (
	"context"
	"errors"
	"testing"
	"time"
)

// A call whose deadline has already passed when it is written (a caller that
// waited for a lock or was descheduled on a loaded machine) fails, but it
// writes nothing and must not end the connection: before the fix the write
// timed out at once and the client closed the connection, so the IDE took
// the monitor as lost and closed VICE.
func TestExpiredDeadlineKeepsConnection(t *testing.T) {
	addr := fakeServer(t, echoServer)
	c := dial(t, addr)
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	if err := c.Ping(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v, want a deadline error", err)
	}
	if _, err := c.CallMulti(ctx, CmdCheckpointList, nil, func(Message) bool { return true }); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("multi: got %v, want a deadline error", err)
	}
	if c.Err() != nil {
		t.Fatalf("an expired call ended the connection: %v", c.Err())
	}
	if err := c.Ping(ctxTimeout(t, 5*time.Second)); err != nil {
		t.Fatalf("the next call failed: %v", err)
	}
}

// A context cancelled before the write gets nothing sent either.
func TestCancelledContextKeepsConnection(t *testing.T) {
	addr := fakeServer(t, echoServer)
	c := dial(t, addr)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	cancel()
	if err := c.Ping(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want a cancel error", err)
	}
	if c.Err() != nil {
		t.Fatalf("a cancelled call ended the connection: %v", c.Err())
	}
	if err := c.Ping(ctxTimeout(t, 5*time.Second)); err != nil {
		t.Fatalf("the next call failed: %v", err)
	}
}
