package lsp

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
)

// Limits of the framing layer.
const (
	// MaxHeaderBytes bounds all header lines of one message together.
	MaxHeaderBytes = 8 << 10
	// MaxMessage bounds the body of one message, in both directions.
	MaxMessage = 16 << 20
	// readerSize is the buffer of the reader; it must exceed MaxHeaderBytes
	// so a line is never cut by the buffer before the cap above applies.
	readerSize = 16 << 10
)

// Errors of the framing layer. After any of them the stream cannot be
// trusted any more: the caller drops the connection.
var (
	ErrFrame    = errors.New("lsp: malformed message frame")
	ErrTooLarge = errors.New("lsp: message too large")
)

// NewReader returns a reader suitable for ReadFrame.
func NewReader(r io.Reader) *bufio.Reader { return bufio.NewReaderSize(r, readerSize) }

// ReadFrame reads one message body. It parses the header by hand: lines of
// "Name: value" ended by CRLF (a bare LF is tolerated), then an empty line.
// Content-Length is required, must be digits only and at most MaxMessage;
// other headers (Content-Type) are ignored. io.EOF is returned only at a
// message boundary.
func ReadFrame(r *bufio.Reader) ([]byte, error) {
	length := -1
	total := 0
	first := true
	for {
		line, err := r.ReadSlice('\n')
		total += len(line)
		if err == bufio.ErrBufferFull || total > MaxHeaderBytes {
			return nil, fmt.Errorf("%w: header longer than %d bytes", ErrFrame, MaxHeaderBytes)
		}
		if err != nil {
			if err == io.EOF && first && len(line) == 0 {
				return nil, io.EOF
			}
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return nil, err
		}
		first = false
		line = bytes.TrimSuffix(line, []byte("\n"))
		line = bytes.TrimSuffix(line, []byte("\r"))
		if len(line) == 0 {
			break
		}
		colon := bytes.IndexByte(line, ':')
		if colon <= 0 {
			return nil, fmt.Errorf("%w: header line without a name", ErrFrame)
		}
		name, value := line[:colon], bytes.Trim(line[colon+1:], " \t")
		if !bytes.EqualFold(name, []byte("Content-Length")) {
			continue
		}
		n, err := parseLength(value)
		if err != nil {
			return nil, err
		}
		if length >= 0 && length != n {
			return nil, fmt.Errorf("%w: two different Content-Length values", ErrFrame)
		}
		length = n
	}
	if length < 0 {
		return nil, fmt.Errorf("%w: no Content-Length", ErrFrame)
	}
	var body bytes.Buffer
	body.Grow(min(length, 64<<10)) // grows with the data that really arrives
	if _, err := io.CopyN(&body, r, int64(length)); err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return nil, err
	}
	return body.Bytes(), nil
}

func parseLength(v []byte) (int, error) {
	if len(v) == 0 || len(v) > 10 {
		return 0, fmt.Errorf("%w: bad Content-Length", ErrFrame)
	}
	for _, c := range v {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("%w: bad Content-Length", ErrFrame)
		}
	}
	n, err := strconv.Atoi(string(v))
	if err != nil {
		return 0, fmt.Errorf("%w: bad Content-Length", ErrFrame)
	}
	if n > MaxMessage {
		return 0, fmt.Errorf("%w: %d bytes", ErrTooLarge, n)
	}
	return n, nil
}

// WriteFrame writes one message body with its header, in a single Write.
func WriteFrame(w io.Writer, body []byte) error {
	if len(body) > MaxMessage {
		return ErrTooLarge
	}
	buf := make([]byte, 0, len(body)+40)
	buf = append(buf, "Content-Length: "...)
	buf = strconv.AppendInt(buf, int64(len(body)), 10)
	buf = append(buf, "\r\n\r\n"...)
	buf = append(buf, body...)
	_, err := w.Write(buf)
	return err
}
