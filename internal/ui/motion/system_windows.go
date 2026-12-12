//go:build windows

package motion

import (
	"syscall"
	"unsafe"
)

var spi = syscall.NewLazyDLL("user32.dll").NewProc("SystemParametersInfoW")

// spiGetClientAreaAnimation is SPI_GETCLIENTAREAANIMATION: off when
// "Animation effects" is turned off in Settings > Accessibility.
const spiGetClientAreaAnimation = 0x1042

// SystemReduced reports whether the system asks for less motion (Windows:
// Accessibility > Visual effects > Animation effects is off).
func SystemReduced() bool {
	if spi.Find() != nil {
		return false
	}
	var on int32 = 1
	r, _, _ := spi.Call(spiGetClientAreaAnimation, 0, uintptr(unsafe.Pointer(&on)), 0)
	return r != 0 && on == 0
}
