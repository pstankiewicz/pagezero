package settings

import (
	"errors"
	"syscall"
)

// renameBusy reports whether err is a sharing violation, a lock violation or
// an access denied: another program holds the target for a moment.
func renameBusy(err error) bool {
	var en syscall.Errno
	if !errors.As(err, &en) {
		return false
	}
	switch en {
	case 5, 32, 33: // ERROR_ACCESS_DENIED, ERROR_SHARING_VIOLATION, ERROR_LOCK_VIOLATION
		return true
	}
	return false
}
