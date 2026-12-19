// Package dapserver is PageZero's Debug Adapter Protocol server: pagezero dap
// lets VS Code, Neovim (nvim-dap), Zed, Helix and other editors debug a
// PageZero project in VICE, over standard input and output.
//
// The protocol is written by hand (Content-Length framing, JSON bodies). The
// debugging itself is not done here: the server drives the same
// ide.Controller and ide.Debug the window and the MCP server use, so
// breakpoints, conditions, logpoints, stepping, the call stack and the C
// locals behave as in the IDE. There is no network listener. Every message is
// capped, every path is checked against the project folder, and a launch
// needs a trusted folder.
//
// Standard output carries the protocol and nothing else; messages for the
// person who started the server go to standard error.
package dapserver

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
)

// MaxMessage is the longest message body the server reads. A longer one is
// read to its end and dropped, with an error to the client.
const MaxMessage = 1 << 20

// maxDrop is the longest body that is skipped; a longer announcement means
// the stream cannot be trusted any more and the server ends.
const maxDrop = 64 << 20

// maxHeaderLine bounds one header line.
const maxHeaderLine = 1024

// errTooBig reports a message that was dropped for its size.
var errTooBig = errors.New("dap: message too long")

// readMessage reads one framed message. It returns errTooBig (after skipping
// the body) for a body above MaxMessage, io.EOF at the end of the input, and
// another error for a stream that is not DAP.
func readMessage(r *bufio.Reader) ([]byte, error) {
	length := -1
	for {
		line, err := readHeaderLine(r)
		if err != nil {
			if errors.Is(err, io.EOF) && length < 0 && line == "" {
				return nil, io.EOF
			}
			return nil, err
		}
		if line == "" {
			break // the empty line ends the header
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			return nil, fmt.Errorf("dap: bad header line %q", clip(line))
		}
		if strings.EqualFold(strings.TrimSpace(name), "Content-Length") {
			n, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil || n < 0 {
				return nil, fmt.Errorf("dap: bad Content-Length %q", clip(value))
			}
			length = n
		}
	}
	if length < 0 {
		return nil, errors.New("dap: header without Content-Length")
	}
	if length > MaxMessage {
		if length > maxDrop {
			return nil, fmt.Errorf("dap: Content-Length %d is far too long", length)
		}
		if _, err := io.CopyN(io.Discard, r, int64(length)); err != nil {
			return nil, err
		}
		return nil, errTooBig
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(r, body); err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
			return nil, io.ErrUnexpectedEOF
		}
		return nil, err
	}
	return body, nil
}

// readHeaderLine reads one header line without its line break (CRLF or LF).
func readHeaderLine(r *bufio.Reader) (string, error) {
	var b []byte
	for {
		c, err := r.ReadByte()
		if err != nil {
			return string(b), err
		}
		if c == '\n' {
			return string(bytes.TrimRight(b, "\r")), nil
		}
		if len(b) >= maxHeaderLine {
			return "", errors.New("dap: header line too long")
		}
		b = append(b, c)
	}
}

func clip(s string) string {
	if len(s) > 60 {
		s = s[:60] + "..."
	}
	return strings.Map(func(r rune) rune {
		if r < 0x20 {
			return ' '
		}
		return r
	}, s)
}

// writer sends messages, from any goroutine, with the running seq number.
type writer struct {
	mu  sync.Mutex
	w   io.Writer
	seq int
}

// send writes one message; build gets the seq of the message.
func (w *writer) send(build func(seq int) map[string]any) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.seq++
	b, err := json.Marshal(build(w.seq))
	if err != nil {
		b = []byte(fmt.Sprintf(`{"seq":%d,"type":"event","event":"output","body":{"category":"stderr","output":"internal error\n"}}`, w.seq))
	}
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "Content-Length: %d\r\n\r\n", len(b))
	buf.Write(b)
	_, _ = w.w.Write(buf.Bytes()) // a closed pipe ends the server through its input
}

func (w *writer) event(name string, body map[string]any) {
	w.send(func(seq int) map[string]any {
		m := map[string]any{"seq": seq, "type": "event", "event": name}
		if body != nil {
			m["body"] = body
		}
		return m
	})
}

func (w *writer) respond(req *request, body any, err error) {
	w.send(func(seq int) map[string]any {
		m := map[string]any{"seq": seq, "type": "response", "request_seq": req.Seq, "command": req.Command, "success": err == nil}
		if err != nil {
			m["message"] = err.Error()
			m["body"] = map[string]any{"error": map[string]any{"id": 1, "format": err.Error()}}
		} else if body != nil {
			m["body"] = body
		}
		return m
	})
}
