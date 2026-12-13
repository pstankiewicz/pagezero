//go:build !linux && !windows

package vice

import "os/exec"

// prepare and bind are empty on macOS and the BSDs: they have no way to
// tie a child to its parent's death. The IDE must call [Shutdown] on a
// normal exit and on SIGINT/SIGTERM/SIGHUP. After a hard kill of the IDE
// (SIGKILL, a crash) the emulator keeps running with parent 1; the next
// start of the IDE or of a test run ends it with [ReapOrphans] (reap.go),
// which recognises it by the launch nonce.
func prepare(*exec.Cmd) {}

func bind(*exec.Cmd) error { return nil }
