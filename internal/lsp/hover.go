package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// hiddenCode reports a diagnostic that is not shown: cc65's c64.h declares
// its drivers as arrays of void ("extern void c64_..._drv[];"), which cc65
// accepts and clang rejects, in a header the user does not edit. The plugin
// hides the same error with a .clangd file; PageZero writes none into a
// project.
func hiddenCode(code, message string) bool {
	return code == "array_incomplete_or_sizeless_type" && strings.HasPrefix(message, "In included file")
}

// maxHover bounds the text of a hover answer.
const maxHover = 8 << 10

// Hover asks for the documentation of the symbol at a byte offset of the text
// last given with Open or SetText. done is called once, from another
// goroutine, with plain text ("" when the server has nothing) or an error;
// it is not called when Hover itself returns an error.
func (m *Manager) Hover(path string, offset int, done func(string, error)) error {
	m.mu.Lock()
	d := m.docs[PathKey(path)]
	if d == nil || m.cl == nil || !d.sent {
		m.mu.Unlock()
		return ErrNotReady
	}
	m.flushLocked()
	cl, uri := m.cl, d.uri
	pos := d.idx.Position(offset)
	m.mu.Unlock()
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done("", fmt.Errorf("lsp: internal error: %v", r))
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), m.cfg.RequestTimeout)
		defer cancel()
		var raw json.RawMessage
		err := cl.Call(ctx, "textDocument/hover", map[string]any{
			"textDocument": map[string]any{"uri": uri},
			"position":     pos,
		}, &raw)
		m.mu.Lock()
		switch {
		case err == nil:
			m.timeouts = 0
		case errors.Is(err, ErrTimeout):
			if m.timeouts++; m.timeouts >= 2 && m.cl == cl {
				cl.Close() // hung: the supervisor starts it again
			}
		}
		m.mu.Unlock()
		if err != nil {
			done("", err)
			return
		}
		done(ParseHover(raw), nil)
	}()
	return nil
}

// ParseHover reads the result of textDocument/hover (null, or contents as a
// string, a MarkupContent, a MarkedString or a list of them) into plain text:
// code fences are dropped and the length is capped. It never fails.
func ParseHover(raw json.RawMessage) string {
	if len(raw) == 0 || len(raw) > 4*maxHover {
		return ""
	}
	var h struct {
		Contents json.RawMessage `json:"contents"`
	}
	if json.Unmarshal(raw, &h) != nil {
		return ""
	}
	var parts []string
	var add func(r json.RawMessage, depth int)
	add = func(r json.RawMessage, depth int) {
		if len(r) == 0 || depth > 2 {
			return
		}
		switch r[0] {
		case '"':
			var s string
			if json.Unmarshal(r, &s) == nil {
				parts = append(parts, s)
			}
		case '{':
			var o struct {
				Value string `json:"value"`
			}
			if json.Unmarshal(r, &o) == nil {
				parts = append(parts, o.Value)
			}
		case '[':
			var l []json.RawMessage
			if json.Unmarshal(r, &l) == nil {
				for i, x := range l {
					if i >= 8 {
						break
					}
					add(x, depth+1)
				}
			}
		}
	}
	add(h.Contents, 0)
	var b strings.Builder
	for _, p := range parts {
		for _, ln := range strings.Split(strings.ReplaceAll(p, "\r", ""), "\n") {
			if strings.HasPrefix(strings.TrimSpace(ln), "```") {
				continue
			}
			b.WriteString(ln)
			b.WriteByte('\n')
		}
		b.WriteByte('\n')
	}
	s := strings.TrimSpace(b.String())
	if len(s) > maxHover {
		s = s[:maxHover]
	}
	return strings.ToValidUTF8(s, "?")
}
