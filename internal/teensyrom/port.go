package teensyrom

import (
	"errors"
	"strings"
)

// ErrBadPort is returned for a port name that is not a serial port of this
// system.
var ErrBadPort = errors.New("teensyrom: not a serial port name")

// ValidPortName reports whether name looks like a serial port of the given
// OS ("windows", "darwin", "linux"): COM1 to COM256 on Windows (also in the
// \\.\COMn form), a device under /dev/ elsewhere. It checks the shape only.
func ValidPortName(goos, name string) bool {
	if name == "" || len(name) > 128 || strings.ContainsAny(name, "\x00\r\n\t ") {
		return false
	}
	if goos == "windows" {
		n := strings.TrimPrefix(name, `\\.\`)
		if len(n) < 4 || len(n) > 6 || !strings.EqualFold(n[:3], "COM") {
			return false
		}
		v := 0
		for _, r := range n[3:] {
			if r < '0' || r > '9' {
				return false
			}
			v = v*10 + int(r-'0')
		}
		return v >= 1 && v <= 256 && n[3] != '0'
	}
	if !strings.HasPrefix(name, "/dev/") || strings.Contains(name, "..") {
		return false
	}
	return len(name) > len("/dev/")
}
