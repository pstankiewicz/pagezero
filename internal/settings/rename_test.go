package settings

import (
	"errors"
	"testing"
)

func TestRenameRetryOnlyWhenBusy(t *testing.T) {
	busy := errors.New("busy")
	oldR, oldB, oldW := renameFile, renameBusyF, renameWait
	t.Cleanup(func() { renameFile, renameBusyF, renameWait = oldR, oldB, oldW })
	renameWait = 0
	renameBusyF = func(err error) bool { return err == busy }

	calls := 0
	renameFile = func(string, string) error {
		calls++
		if calls < 3 {
			return busy
		}
		return nil
	}
	if err := renameRetry("a", "b"); err != nil || calls != 3 {
		t.Fatalf("busy twice: err %v after %d calls", err, calls)
	}

	calls = 0
	renameFile = func(string, string) error { calls++; return busy }
	if err := renameRetry("a", "b"); err != busy || calls != 3 {
		t.Fatalf("always busy: err %v after %d calls", err, calls)
	}

	calls = 0
	other := errors.New("other")
	renameFile = func(string, string) error { calls++; return other }
	if err := renameRetry("a", "b"); err != other || calls != 1 {
		t.Fatalf("other error: err %v after %d calls", err, calls)
	}
}
