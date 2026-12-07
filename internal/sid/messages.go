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
	var fe *FormatError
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
	case errors.Is(err, ErrNotSID):
		return l.T("sid_err_not_sid")
	case errors.As(err, &fe):
		return l.T("sid_err_malformed") + " " + MessageText(l, fe.Msg)
	case errors.Is(err, ErrMalformed):
		return l.T("sid_err_malformed")
	case errors.Is(err, ErrUnsupported):
		return l.T("sid_err_unsupported")
	case errors.Is(err, ErrNoSong):
		return l.T("sid_err_no_song")
	case errors.Is(err, ErrNotStarted):
		return l.T("sid_err_not_started")
	case errors.Is(err, ErrNoRoom):
		return l.T("sid_err_no_room")
	case errors.Is(err, ErrFrameLimit):
		return l.T("sid_err_frame_limit")
	case errors.Is(err, ErrPosition):
		return l.T("sid_err_seek")
	case errors.Is(err, ErrBadLoop):
		return l.T("sid_err_loop")
	}
	return err.Error()
}
