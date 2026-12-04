package lsp

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Limits on what a server may send.
const (
	maxDepth     = 64  // nesting of arrays and objects
	maxMethodLen = 256 // bytes
	maxIDLen     = 128 // bytes of a string id
	maxErrorText = 1024
)

// Standard JSON-RPC error codes used here.
const (
	CodeMethodNotFound = -32601
	CodeInvalidParams  = -32602
	CodeInternal       = -32603
)

// ResponseError is the error member of a response.
type ResponseError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *ResponseError) Error() string {
	return fmt.Sprintf("lsp: server error %d: %s", e.Code, e.Message)
}

// Message is any JSON-RPC message; which one it is follows from the members
// present (see Kind).
type Message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *ResponseError  `json:"error,omitempty"`
}

// MsgKind says what a validated Message is.
type MsgKind int

// The message kinds.
const (
	KindRequest MsgKind = iota
	KindNotification
	KindResponse
)

// Kind classifies a message that ParseMessage accepted.
func (m *Message) Kind() MsgKind {
	switch {
	case m.Method != "" && len(m.ID) > 0:
		return KindRequest
	case m.Method != "":
		return KindNotification
	}
	return KindResponse
}

// ErrMessage is wrapped by every validation failure.
var ErrMessage = errors.New("lsp: invalid message")

// ParseMessage decodes and validates one message body: nesting depth, the
// "jsonrpc" version, the shape of the id and the method, and that a response
// has exactly one of result and error.
func ParseMessage(body []byte) (*Message, error) {
	if err := checkDepth(body, maxDepth); err != nil {
		return nil, err
	}
	var m Message
	if err := json.Unmarshal(body, &m); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrMessage, err)
	}
	if m.JSONRPC != "2.0" {
		return nil, fmt.Errorf("%w: jsonrpc is not 2.0", ErrMessage)
	}
	if string(m.ID) == "null" {
		m.ID = nil
		if m.Method == "" && m.Error == nil {
			return nil, fmt.Errorf("%w: null id on a result", ErrMessage)
		}
	}
	if len(m.ID) > 0 {
		if err := checkID(m.ID); err != nil {
			return nil, err
		}
	}
	if len(m.Method) > maxMethodLen {
		return nil, fmt.Errorf("%w: method too long", ErrMessage)
	}
	for i := 0; i < len(m.Method); i++ {
		if m.Method[i] < 0x20 || m.Method[i] == 0x7f {
			return nil, fmt.Errorf("%w: control character in the method", ErrMessage)
		}
	}
	if m.Method != "" {
		if len(m.Result) > 0 || m.Error != nil {
			return nil, fmt.Errorf("%w: a request with a result", ErrMessage)
		}
		return &m, nil
	}
	if (len(m.Result) > 0) == (m.Error != nil) {
		return nil, fmt.Errorf("%w: a response needs exactly one of result and error", ErrMessage)
	}
	if m.Error != nil && len(m.Error.Message) > maxErrorText {
		m.Error.Message = m.Error.Message[:maxErrorText]
	}
	return &m, nil
}

// checkID accepts a number (an integer, at most 20 characters) or a string
// of at most maxIDLen bytes.
func checkID(id json.RawMessage) error {
	if id[0] == '"' {
		var s string
		if err := json.Unmarshal(id, &s); err != nil || len(s) > maxIDLen {
			return fmt.Errorf("%w: bad id", ErrMessage)
		}
		return nil
	}
	if len(id) > 20 {
		return fmt.Errorf("%w: bad id", ErrMessage)
	}
	for i, c := range id {
		if c < '0' || c > '9' {
			if !(i == 0 && c == '-' && len(id) > 1) {
				return fmt.Errorf("%w: bad id", ErrMessage)
			}
		}
	}
	return nil
}

// checkDepth rejects documents nested deeper than max. It is a single linear
// pass that knows about strings and escapes.
func checkDepth(b []byte, max int) error {
	depth := 0
	inStr, esc := false, false
	for _, c := range b {
		switch {
		case inStr:
			switch {
			case esc:
				esc = false
			case c == '\\':
				esc = true
			case c == '"':
				inStr = false
			}
		case c == '"':
			inStr = true
		case c == '[' || c == '{':
			depth++
			if depth > max {
				return fmt.Errorf("%w: nested deeper than %d", ErrMessage, max)
			}
		case c == ']' || c == '}':
			depth--
		}
	}
	return nil
}
