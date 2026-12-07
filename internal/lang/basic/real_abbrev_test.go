package basic_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/lang/basic"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// TestRealVICEAbbreviations types every abbreviation of every BASIC V2
// keyword into a real VICE (a lower case prefix and a shifted letter, as on
// the keyboard) and compares the tokens VICE stores with those of the
// tokenizer. It opens an emulator window, so it runs only when asked:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/lang/basic/ -run RealVICEAbbreviations -v
//
// Sound is the dummy device, as in every test that starts VICE.
func TestRealVICEAbbreviations(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}

	// Each abbreviation is typed into line 1 through the keyboard buffer
	// ($0277, the count in $C6): the letters of the prefix and then the
	// shifted letter (PETSCII $C1..$DA), as on the keyboard. Line 1 is
	// replaced by every abbreviation and read back from $0801.
	type abbr struct {
		keyword string
		typed   []byte
		ours    string
	}
	var all []abbr
	for _, k := range basic.Keywords {
		if k.Text[0] < 'a' || k.Text[0] > 'z' {
			continue
		}
		for i := 1; i < len(k.Text)-1; i++ { // not the last letter: that is the whole word
			c := k.Text[i]
			if c < 'a' || c > 'z' {
				continue
			}
			typed := []byte("1 ")
			for _, p := range []byte(k.Text[:i]) {
				typed = append(typed, p-'a'+'A')
			}
			typed = append(typed, c-'a'+0xc1, '\r')
			all = append(all, abbr{k.Text, typed, k.Text[:i] + strings.ToUpper(string(c))})
		}
	}

	// The question mark is PRINT, too.
	all = append(all, abbr{"print", []byte("1 ?\r"), "?"})

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	cfg := vice.Config{Exe: exe, SoundDevice: "dummy", WarpUntilStart: true}
	sess, err := vice.Launch(ctx, cfg, vice.Program{})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Stop()
	cl := sess.Client()
	time.Sleep(4 * time.Second) // the READY prompt

	main := func(start, end uint16) []byte {
		b, err := cl.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: start, End: end})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for _, a := range all {
		if len(a.typed) > 10 {
			t.Fatalf("%s does not fit the keyboard buffer", a.ours)
		}
		if err := cl.MemorySet(ctx, binmon.MemMain, 0, 0x0277, a.typed, false); err != nil {
			t.Fatal(err)
		}
		if err := cl.MemorySet(ctx, binmon.MemMain, 0, 0x00c6, []byte{byte(len(a.typed))}, false); err != nil {
			t.Fatal(err)
		}
		if err := cl.Resume(ctx); err != nil {
			t.Fatal(err)
		}
		// A read stops the emulation, so wait with it running: the keys
		// are taken, the line is crunched and stored.
		time.Sleep(400 * time.Millisecond)
		got := lineBodies(main(0x0801, 0x0801+63))[1]

		prg, _, diags := basic.Tokenize([]byte("1 "+a.ours+"\n"), basic.Options{})
		for _, d := range diags {
			if d.Severity == basic.Error {
				t.Fatalf("tokenizer: %+v", d)
			}
		}
		if want := lineBodies(prg[2:])[1]; string(got) != string(want) {
			t.Errorf("%s: VICE %x, tokenizer %x", a.ours, got, want)
		}
	}
}

// lineBodies splits tokenized program memory into line number to body.
func lineBodies(mem []byte) map[int][]byte {
	out := map[int][]byte{}
	for i := 0; i+4 <= len(mem); {
		next := int(mem[i]) | int(mem[i+1])<<8
		if next == 0 {
			break
		}
		num := int(mem[i+2]) | int(mem[i+3])<<8
		j := i + 4
		for j < len(mem) && mem[j] != 0 {
			j++
		}
		out[num] = mem[i+4 : j]
		i = j + 1
	}
	return out
}
