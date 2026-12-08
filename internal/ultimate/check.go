package ultimate

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"time"
)

// ErrCheckFailed is returned by Check when the device took the test program
// but the proof that it ran (see checkAddr) did not show up in time.
var ErrCheckFailed = errors.New("ultimate: the test program was sent but did not run")

const (
	// checkAddr is a cell in the free RAM at $C000. The test program stores
	// checkMagic there; Check clears it first, so a magic value proves the
	// program ran after the reset.
	checkAddr  = 0xC000
	checkMagic = 0x5A
)

// checkPRG is the tiny program of Check: a BASIC stub "10 SYS 2061" and then
// LDA #$5A, STA $C000, RTS (back to BASIC, which prints READY.).
var checkPRG = []byte{
	0x01, 0x08, // load address $0801
	0x0b, 0x08, 0x0a, 0x00, 0x9e, '2', '0', '6', '1', 0x00, 0x00, 0x00, // 10 SYS 2061
	0xa9, checkMagic, 0x8d, 0x00, 0xc0, 0x60, // LDA #$5A, STA $C000, RTS
}

// CheckResult says how far Check got.
type CheckResult struct {
	Version string // the API version the device reported
}

// Check proves that the machine can be reset and run: it asks for the
// version, resets the machine, waits for the READY prompt, clears a cell,
// sends a tiny PRG that sets the cell, and reads the cell back. It returns
// ErrNoPrompt when the machine does not come back after the reset and
// ErrCheckFailed when the program did not run. It needs the memory calls of
// the API, so it works where the disk boot does (see docs/ultimate.md).
func (c *Client) Check(ctx context.Context) (CheckResult, error) {
	var res CheckResult
	v, err := c.Version(ctx)
	if err != nil {
		return res, err
	}
	res.Version = v
	if err := c.writeMem(ctx, screenAddr, []byte{marker}); err != nil {
		return res, err
	}
	if _, err := c.do(ctx, http.MethodPut, "/v1/machine:reset", nil, nil, ""); err != nil {
		return res, err
	}
	if err := c.waitReady(ctx, 1, true); err != nil {
		return res, err
	}
	if err := c.writeMem(ctx, checkAddr, []byte{0}); err != nil {
		return res, err
	}
	if _, err := c.upload(ctx, "/v1/runners:run_prg", nil, checkPRG); err != nil {
		return res, err
	}
	deadline := time.Now().Add(c.prompt)
	for {
		b, err := c.readMem(ctx, checkAddr, 1)
		if err != nil {
			return res, err
		}
		if bytes.Equal(b, []byte{checkMagic}) {
			return res, nil
		}
		if time.Now().Add(c.poll).After(deadline) {
			return res, ErrCheckFailed
		}
		if err := sleep(ctx, c.poll); err != nil {
			return res, err
		}
	}
}
