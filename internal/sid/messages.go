package sid

import (
	"errors"
	"fmt"

	"pagezero/internal/i18n"
)

// ErrorText turns an error of this package into a message in the language of
// the localizer, for the user interface to show. An error it does not know is
// shown as it is.
func ErrorText(l *i18n.Localizer, err error) string {
	var jam *JamError
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrNoBASICROM):
		return l.T("sid_err_no_basic_rom")
	case errors.Is(err, ErrBASICStart):
		return l.TF("sid_err_basic_start", map[string]any{"Detail": err.Error()})
	case errors.As(err, &jam):
		return l.TF("sid_err_jam", map[string]any{"PC": fmt.Sprintf("%04X", jam.PC), "Frame": jam.Frame})
	case errors.Is(err, ErrNoChip):
		return l.T("sid_err_no_chip")
	}
	return err.Error()
}
