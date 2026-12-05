package sid

import (
	"pagezero/internal/i18n"
)

// Message is a message of the parser that a user interface can show in its
// language: an ID and the values the text puts in (hex strings for addresses),
// and the English text.
type Message struct {
	ID   string
	Args []any
	Text string
}

// FormatError is a damaged file: it matches ErrMalformed, says what is wrong
// in English (Error) and carries the Message to translate.
type FormatError struct{ Msg Message }

func (e *FormatError) Error() string { return ErrMalformed.Error() + ": " + e.Msg.Text }
func (e *FormatError) Unwrap() error { return ErrMalformed }

// MessageText is the text of a message in the language of the localizer. An
// ID it does not know gives the English text. The values are named A, B and C
// in the texts; a value that is itself a message or a FormatError is
// translated too.
func MessageText(l *i18n.Localizer, m Message) string {
	a := map[string]any{}
	for i, v := range m.Args {
		name := string(rune('A' + i))
		switch x := v.(type) {
		case Message:
			v = MessageText(l, x)
		case *FormatError:
			v = MessageText(l, x.Msg)
		case error:
			v = x.Error()
		}
		a[name] = v
	}
	switch m.ID {
	case "file_limit":
		return l.TF("sid_m_file_limit", a)
	case "short_header":
		return l.TF("sid_m_short_header", a)
	case "version":
		return l.TF("sid_m_version", a)
	case "rsid_version":
		return l.TF("sid_m_rsid_version", a)
	case "short_header_v":
		return l.TF("sid_m_short_header_v", a)
	case "data_offset":
		return l.TF("sid_m_data_offset", a)
	case "songs":
		return l.TF("sid_m_songs", a)
	case "rsid_mus":
		return l.TF("sid_m_rsid_mus", a)
	case "short_lengths":
		return l.TF("sid_m_short_lengths", a)
	case "no_load":
		return l.TF("sid_m_no_load", a)
	case "no_data":
		return l.TF("sid_m_no_data", a)
	case "data_size":
		return l.TF("sid_m_data_size", a)
	case "data_end":
		return l.TF("sid_m_data_end", a)
	case "rsid_load":
		return l.TF("sid_m_rsid_load", a)
	case "rsid_init":
		return l.TF("sid_m_rsid_init", a)
	case "cfg_reserved":
		return l.TF("sid_m_cfg_reserved", a)
	case "cfg_fit":
		return l.TF("sid_m_cfg_fit", a)
	case "fm_overlap":
		return l.TF("sid_m_fm_overlap", a)
	case "mus_sizes":
		return l.TF("sid_m_mus_sizes", a)
	case "mus_voice_size":
		return l.TF("sid_m_mus_voice_size", a)
	case "mus_voice_end":
		return l.TF("sid_m_mus_voice_end", a)
	case "mus_limit":
		return l.TF("sid_m_mus_limit", a)
	case "mus_short":
		return l.TF("sid_m_mus_short", a)
	case "mus_second_short":
		return l.TF("sid_m_mus_second_short", a)
	case "bcd":
		return l.TF("sid_m_bcd", a)
	case "w_offset":
		return l.TF("sid_m_w_offset", a)
	case "w_start":
		return l.TF("sid_m_w_start", a)
	case "w_flags":
		return l.TF("sid_m_w_flags", a)
	case "w_pages":
		return l.TF("sid_m_w_pages", a)
	case "w_lengths":
		return l.TF("sid_m_w_lengths", a)
	case "w_rsid_play":
		return l.TF("sid_m_w_rsid_play", a)
	case "w_sid_byte":
		return l.TF("sid_m_w_sid_byte", a)
	case "w_sid_repeat":
		return l.TF("sid_m_w_sid_repeat", a)
	case "w_multi":
		return l.TF("sid_m_w_multi", a)
	}
	return m.Text
}

// MessageIDs lists the IDs MessageText translates, for the test that every
// message the parsers can make is in it.
var MessageIDs = []string{
	"file_limit",
	"short_header",
	"version",
	"rsid_version",
	"short_header_v",
	"data_offset",
	"songs",
	"rsid_mus",
	"short_lengths",
	"no_load",
	"no_data",
	"data_size",
	"data_end",
	"rsid_load",
	"rsid_init",
	"cfg_reserved",
	"cfg_fit",
	"fm_overlap",
	"mus_sizes",
	"mus_voice_size",
	"mus_voice_end",
	"mus_limit",
	"mus_short",
	"mus_second_short",
	"bcd",
	"w_offset",
	"w_start",
	"w_flags",
	"w_pages",
	"w_lengths",
	"w_rsid_play",
	"w_sid_byte",
	"w_sid_repeat",
	"w_multi",
}
