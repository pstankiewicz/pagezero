//go:build !linux && !darwin && !windows

package teensyrom

import "errors"

// Open is not available on this system.
func Open(string) (Port, error) {
	return nil, errors.New("teensyrom: serial ports are not supported on this system")
}

// ListPorts finds nothing on this system.
func ListPorts() []string { return nil }
