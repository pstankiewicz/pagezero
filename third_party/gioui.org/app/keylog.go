// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"fmt"
	"os"
	"sync"
	"unicode"

	"gioui.org/io/key"
)

// PageZero: PAGEZERO_KEYLOG=1 writes what the system hands the window for
// each key (the characters, the modifiers and the path the key took) to
// stderr, so a key that does nothing can be reported with real data. Off by
// default; it stops after keyLogMax lines so it cannot fill a log. Plain
// printable characters are never written (see keyLogChars), so a log sent
// after typing a password does not contain it.
const keyLogMax = 400

var keyLog = struct {
	mu   sync.Mutex
	on   bool
	n    int
	w    func(string)
	once sync.Once
}{w: func(s string) { fmt.Fprint(os.Stderr, s) }}

// keyLogf logs one line when PAGEZERO_KEYLOG is set to 1.
func keyLogf(format string, args ...any) {
	keyLog.once.Do(func() { keyLog.on = os.Getenv("PAGEZERO_KEYLOG") == "1" })
	if !keyLog.on {
		return
	}
	keyLog.mu.Lock()
	defer keyLog.mu.Unlock()
	if keyLog.n >= keyLogMax {
		return
	}
	keyLog.n++
	line := fmt.Sprintf("pagezero keylog: "+format+"\n", args...)
	if keyLog.n == keyLogMax {
		line += "pagezero keylog: limit reached, no more lines\n"
	}
	keyLog.w(line)
}

// keyLogChars returns what a key log line may say about the characters of a
// key: the characters themselves when a shortcut modifier (Ctrl, Cmd, Alt) is
// held or when any of them is not printable (named and function keys), and
// "<char>" for plain typing, which may be a password.
func keyLogChars(s string, mods key.Modifiers) string {
	if s == "" {
		return ""
	}
	if mods.Contain(key.ModCtrl) || mods.Contain(key.ModCommand) || mods.Contain(key.ModAlt) {
		return fmt.Sprintf("%q", s)
	}
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return fmt.Sprintf("%q", s)
		}
	}
	return "<char>"
}
