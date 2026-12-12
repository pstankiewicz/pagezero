// Package binmon is a client for the VICE binary monitor (API version 2,
// VICE 3.6 and later), reached over TCP on 127.0.0.1.
//
// Framing, little endian throughout:
//
//	request:  STX, API version, body length u32, request id u32, command u8, body
//	response: STX, API version, body length u32, type u8, error u8, request id u32, body
//
// Events (a stop, a resume, a checkpoint hit) use the response layout with
// request id [EventID]. Everything a peer sends is validated: the start byte,
// the API version and the body length (see [MaxBody]) are checked before any
// body is read, and unknown response types are passed on rather than refused.
//
// The client only knows the commands the launcher needs (ping, resume, quit,
// autostart). The debugger commands plug in through [Client.Call] together
// with the command constants and encoders of this package.
package binmon

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Wire constants.
const (
	stx = 0x02

	// APIVersion is the only protocol version this client speaks.
	APIVersion = 0x02

	// EventID is the request id VICE puts on unsolicited messages.
	EventID uint32 = 0xFFFFFFFF

	requestHeaderLen  = 11
	responseHeaderLen = 12

	// MaxBody bounds the body of a message in either direction. The largest
	// legitimate body is a 64 KiB memory dump plus a short header; anything
	// above this is a corrupt or hostile length field.
	MaxBody = 1 << 20
)

// Command is the command byte of a request; for a response it is the type.
type Command uint8

// Commands of the API (VICE manual, "Binary monitor").
const (
	CmdMemoryGet           Command = 0x01
	CmdMemorySet           Command = 0x02
	CmdCheckpointGet       Command = 0x11
	CmdCheckpointSet       Command = 0x12
	CmdCheckpointDelete    Command = 0x13
	CmdCheckpointList      Command = 0x14
	CmdCheckpointToggle    Command = 0x15
	CmdConditionSet        Command = 0x22
	CmdRegistersGet        Command = 0x31
	CmdRegistersSet        Command = 0x32
	CmdDump                Command = 0x41
	CmdUndump              Command = 0x42
	CmdResourceGet         Command = 0x51
	CmdResourceSet         Command = 0x52
	CmdAdvanceInstructions Command = 0x71
	CmdKeyboardFeed        Command = 0x72
	CmdExecuteUntilReturn  Command = 0x73
	CmdPing                Command = 0x81
	CmdBanksAvailable      Command = 0x82
	CmdRegistersAvailable  Command = 0x83
	CmdDisplayGet          Command = 0x84
	CmdViceInfo            Command = 0x85
	CmdExit                Command = 0xAA // resume the emulation
	CmdQuit                Command = 0xBB
	CmdReset               Command = 0xCC
	CmdAutostart           Command = 0xDD
)

// Event types, sent with request id [EventID].
const (
	EvCheckpointInfo uint8 = 0x11 // a checkpoint was hit (or described)
	EvRegisters      uint8 = 0x31 // registers, sent when the CPU stops
	EvJam            uint8 = 0x61
	EvStopped        uint8 = 0x62
	EvResumed        uint8 = 0x63
)

// Error codes VICE puts in a response.
const (
	ErrCodeOK               uint8 = 0x00
	ErrCodeNoObject         uint8 = 0x01
	ErrCodeInvalidMemspace  uint8 = 0x02
	ErrCodeInvalidLength    uint8 = 0x80
	ErrCodeInvalidParameter uint8 = 0x81
	ErrCodeBadAPIVersion    uint8 = 0x82
	ErrCodeUnknownCommand   uint8 = 0x83
	ErrCodeGeneral          uint8 = 0x8F
)

// Message is one response or event received from VICE.
type Message struct {
	Type      uint8
	Error     uint8
	RequestID uint32
	Body      []byte
}

// IsEvent reports whether m is unsolicited.
func (m Message) IsEvent() bool { return m.RequestID == EventID }

// Protocol errors from decoding.
var (
	ErrBadStart   = errors.New("binmon: bad start byte")
	ErrBadVersion = errors.New("binmon: unsupported API version")
	ErrBodyTooBig = errors.New("binmon: message body too large")
)

// EncodeRequest returns the wire form of a request.
func EncodeRequest(id uint32, cmd Command, body []byte) ([]byte, error) {
	if len(body) > MaxBody {
		return nil, fmt.Errorf("%w: %d bytes", ErrBodyTooBig, len(body))
	}
	buf := make([]byte, requestHeaderLen+len(body))
	buf[0] = stx
	buf[1] = APIVersion
	binary.LittleEndian.PutUint32(buf[2:], uint32(len(body)))
	binary.LittleEndian.PutUint32(buf[6:], id)
	buf[10] = byte(cmd)
	copy(buf[requestHeaderLen:], body)
	return buf, nil
}

// ReadMessage reads exactly one response or event from r. It never
// allocates more than the data actually delivered (up to [MaxBody]): a
// peer that announces a large body and stalls costs nothing. io.EOF is
// returned only when the stream ends before the first byte of a message;
// a stream cut inside a message gives io.ErrUnexpectedEOF.
func ReadMessage(r io.Reader) (Message, error) {
	var h [responseHeaderLen]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return Message{}, err
	}
	if h[0] != stx {
		return Message{}, fmt.Errorf("%w: %#02x", ErrBadStart, h[0])
	}
	if h[1] != APIVersion {
		return Message{}, fmt.Errorf("%w: %d", ErrBadVersion, h[1])
	}
	n := binary.LittleEndian.Uint32(h[2:6])
	if n > MaxBody {
		return Message{}, fmt.Errorf("%w: %d bytes", ErrBodyTooBig, n)
	}
	m := Message{
		Type:      h[6],
		Error:     h[7],
		RequestID: binary.LittleEndian.Uint32(h[8:12]),
	}
	if n > 0 {
		// ReadAll grows with the data it gets, unlike make([]byte, n).
		body, err := io.ReadAll(io.LimitReader(r, int64(n)))
		if err != nil {
			return Message{}, err
		}
		if len(body) != int(n) {
			return Message{}, io.ErrUnexpectedEOF
		}
		m.Body = body
	}
	return m, nil
}

// ParseStop decodes the body of a stopped, resumed or jam event: the PC.
func ParseStop(body []byte) (pc uint16, err error) {
	if len(body) < 2 {
		return 0, fmt.Errorf("binmon: stop event body is %d bytes, want at least 2", len(body))
	}
	return binary.LittleEndian.Uint16(body), nil
}

// AutostartBody encodes the body of [CmdAutostart]: run after loading,
// the number of the file inside a disk image (VICE counts from 1; 0 and 1
// both mean the first file, checked against x64sc 3.10), and the file
// name as VICE sees it on its own machine.
func AutostartBody(path string, run bool, index uint16) ([]byte, error) {
	if len(path) == 0 || len(path) > 255 {
		return nil, fmt.Errorf("binmon: autostart path is %d bytes, want 1..255", len(path))
	}
	b := make([]byte, 4+len(path))
	if run {
		b[0] = 1
	}
	binary.LittleEndian.PutUint16(b[1:], index)
	b[3] = byte(len(path))
	copy(b[4:], path)
	return b, nil
}

// CommandError is a response whose error code is not zero.
type CommandError struct {
	Command Command
	Code    uint8
}

func (e *CommandError) Error() string {
	name := "error"
	switch e.Code {
	case ErrCodeNoObject:
		name = "object does not exist"
	case ErrCodeInvalidMemspace:
		name = "invalid memory space"
	case ErrCodeInvalidLength:
		name = "invalid command length"
	case ErrCodeInvalidParameter:
		name = "invalid parameter"
	case ErrCodeBadAPIVersion:
		name = "bad API version"
	case ErrCodeUnknownCommand:
		name = "unknown command"
	case ErrCodeGeneral:
		name = "general failure"
	}
	return fmt.Sprintf("binmon: VICE refused command %#02x: %s (code %#02x)", uint8(e.Command), name, e.Code)
}
