package settings

import (
	"fmt"
	"runtime"
	"strings"

	"pagezero/internal/sdcopy"
	"pagezero/internal/teensyrom"
)

// Hardware says where programs go on real hardware other than an Ultimate:
// a TeensyROM on a serial port, a card folder, a 1541 on an OpenCBM adapter.
// It is a user setting only: a project file never names a port, a folder or a
// program.
type Hardware struct {
	// TeensyROMPort is the serial port ("/dev/cu.usbmodem1101", "COM5"); empty
	// means not set.
	TeensyROMPort string `toml:"teensyrom_port"`
	// TeensyROMStorage is where the cartridge keeps what is sent: "sd" (the
	// default) or "usb".
	TeensyROMStorage string `toml:"teensyrom_storage"`
	// SDFolder is the folder Copy to SD Card used last (the root of the
	// card); empty means ask.
	SDFolder string `toml:"sd_folder"`
	// Drive is the device number of the 1541 on the OpenCBM adapter: 8 to
	// 11; 0 means 8.
	Drive int `toml:"drive"`
}

// DriveNumber is the drive to write to (8 when not set).
func (h Hardware) DriveNumber() int {
	if h.Drive == 0 {
		return 8
	}
	return h.Drive
}

// StorageName is "sd" or "usb".
func (h Hardware) StorageName() string {
	if strings.EqualFold(h.TeensyROMStorage, "usb") {
		return "usb"
	}
	return "sd"
}

func (h Hardware) validate() error {
	if h.TeensyROMPort != "" {
		if err := checkValue(h.TeensyROMPort); err != nil {
			return fmt.Errorf("settings: hardware.teensyrom_port: %w", err)
		}
		if !teensyrom.ValidPortName(runtime.GOOS, h.TeensyROMPort) {
			return fmt.Errorf("settings: hardware.teensyrom_port %q is not a serial port name of this system", h.TeensyROMPort)
		}
	}
	switch strings.ToLower(h.TeensyROMStorage) {
	case "", "sd", "usb":
	default:
		return fmt.Errorf("settings: hardware.teensyrom_storage %q must be \"sd\" or \"usb\"", h.TeensyROMStorage)
	}
	if h.SDFolder != "" {
		if err := checkValue(h.SDFolder); err != nil {
			return fmt.Errorf("settings: hardware.sd_folder: %w", err)
		}
		if err := sdcopy.ValidFolder(runtime.GOOS, h.SDFolder); err != nil {
			return fmt.Errorf("settings: hardware.sd_folder: %w", err)
		}
	}
	if h.Drive != 0 && (h.Drive < 8 || h.Drive > 11) {
		return fmt.Errorf("settings: hardware.drive %d must be between 8 and 11", h.Drive)
	}
	return nil
}

// SetHardwareString writes a string key of [hardware] ("teensyrom_port",
// "teensyrom_storage", "sd_folder"), touching only that line. The value is
// checked like a file read would check it; an empty value is written as "".
func SetHardwareString(path, key, value string) error {
	h := Hardware{}
	switch key {
	case "teensyrom_port":
		h.TeensyROMPort = value
	case "teensyrom_storage":
		h.TeensyROMStorage = value
	case "sd_folder":
		h.SDFolder = value
	default:
		return fmt.Errorf("settings: unknown key hardware.%s", key)
	}
	if err := h.validate(); err != nil {
		return err
	}
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "hardware", key, tomlString(value)), nil
	})
}

// SetHardwareDrive writes "drive" in [hardware].
func SetHardwareDrive(path string, n int) error {
	if n < 8 || n > 11 {
		return fmt.Errorf("settings: hardware.drive %d must be between 8 and 11", n)
	}
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "hardware", "drive", fmt.Sprint(n)), nil
	})
}

// SetUltimateHost writes ultimate.host ("host" or "host:port"; empty clears
// it), touching only that line. The address is checked like a file read would
// check it.
func SetUltimateHost(path, host string) error {
	host = strings.TrimSpace(host)
	if err := (Ultimate{Host: host}).validate(); err != nil {
		return err
	}
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "ultimate", "host", tomlString(host)), nil
	})
}

// SetUltimateTimeout writes ultimate.timeout_seconds (0 means the default).
func SetUltimateTimeout(path string, seconds int) error {
	if err := (Ultimate{TimeoutSeconds: seconds}).validate(); err != nil {
		return err
	}
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "ultimate", "timeout_seconds", fmt.Sprint(seconds)), nil
	})
}
