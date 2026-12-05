package basicload

import "testing"

func TestIsReady(t *testing.T) {
	screen := make([]byte, 1000)
	for i := range screen {
		screen[i] = 0x20
	}
	copy(screen[80:], readyText) // READY. in row 2
	if !IsReady(screen, 0) {
		t.Error("the prompt is not seen")
	}
	if IsReady(screen, 3) {
		t.Error("a typed key is not the prompt")
	}
	copy(screen[80:], make([]byte, len(readyText)))
	if IsReady(screen, 0) {
		t.Error("no READY. on the screen")
	}
	// the text may start anywhere in a row, but a row is 40 characters
	screen = make([]byte, 1000)
	copy(screen[37:], readyText) // wraps over the end of row 0: not a word
	if IsReady(screen, 0) {
		t.Error("a word across two rows")
	}
	if IsReady(nil, 0) {
		t.Error("empty screen")
	}
}

func TestIdle(t *testing.T) {
	waiting := []uint16{0xE5CD, 0xE5CF, 0xE5D1, 0xE5CD, 0xEA31, 0xE5CF, 0xE5D3, 0xE5CD}
	if !Idle(waiting) {
		t.Error("a machine that waits for a key is idle")
	}
	running := []uint16{0xA7E1, 0xB79E, 0xA560, 0xE5CD, 0xAD8A, 0xA7E1, 0xB79E, 0xA560}
	if Idle(running) {
		t.Error("a running program is not idle")
	}
	if Idle(waiting[:3]) {
		t.Error("too few samples")
	}
}
