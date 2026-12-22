package vice

import (
	"testing"
	"time"
)

const goodNonce = "pz-0123456789abcdef"

func TestIsOrphanVICE(t *testing.T) {
	cases := []struct {
		name string
		p    reapProc
		want bool
	}{
		{"orphan", reapProc{500, 1, "/opt/homebrew/bin/x64sc -netplayserver " + goodNonce + " -binarymonitor"}, true},
		{"space in path", reapProc{500, 1, "/Applications/VICE 3.10/bin/xvic -netplayserver " + goodNonce}, true},
		{"nonce last", reapProc{500, 1, "/usr/bin/x128 -netplayserver " + goodNonce}, true},
		{"live parent", reapProc{500, 4242, "/opt/homebrew/bin/x64sc -netplayserver " + goodNonce}, false},
		{"pid 1", reapProc{1, 1, "/opt/homebrew/bin/x64sc -netplayserver " + goodNonce}, false},
		{"no option", reapProc{500, 1, "/opt/homebrew/bin/x64sc -binarymonitor"}, false},
		{"not a vice", reapProc{500, 1, "/bin/sleep -netplayserver " + goodNonce}, false},
		{"vice-like name", reapProc{500, 1, "/tmp/x64sc-evil -netplayserver " + goodNonce}, false},
		{"upper hex", reapProc{500, 1, "/usr/bin/x64sc -netplayserver pz-0123456789ABCDEF"}, false},
		{"short nonce", reapProc{500, 1, "/usr/bin/x64sc -netplayserver pz-0123456789abcde"}, false},
		{"long nonce", reapProc{500, 1, "/usr/bin/x64sc -netplayserver pz-0123456789abcdef0"}, false},
		{"other prefix", reapProc{500, 1, "/usr/bin/x64sc -netplayserver xx-0123456789abcdef"}, false},
		{"option first", reapProc{500, 1, "-netplayserver " + goodNonce}, false},
		{"only exe arg", reapProc{500, 1, "/bin/sh -c x64sc -netplayserver " + goodNonce}, false},
		{"empty", reapProc{500, 1, ""}, false},
	}
	for _, c := range cases {
		if got := isOrphanVICE(c.p); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestParsePS(t *testing.T) {
	out := "  PID  PPID COMMAND\n" + // header: skipped
		"    1     0 /sbin/launchd\n" +
		"  500     1 /opt/homebrew/bin/x64sc -netplayserver " + goodNonce + "\r\n" +
		"99999999999 1 too long a number\n" +
		"abc 1 x\n" +
		" 77 1\n" +
		"\n"
	got := parsePS(out)
	if len(got) != 3 || got[1].pid != 500 || got[1].ppid != 1 ||
		got[1].command != "/opt/homebrew/bin/x64sc -netplayserver "+goodNonce {
		t.Fatalf("parsePS = %+v", got)
	}
	if !isOrphanVICE(got[1]) || isOrphanVICE(got[0]) {
		t.Error("matching after parse is wrong")
	}
}

func TestReapWith(t *testing.T) {
	orphan := reapProc{500, 1, "/usr/bin/x64sc -netplayserver " + goodNonce}
	alive := reapProc{501, 4242, "/usr/bin/x64sc -netplayserver pz-fedcba9876543210"}
	other := reapProc{502, 1, "/bin/sleep 100"}
	type sig struct {
		pid   int
		force bool
	}

	t.Run("stubborn", func(t *testing.T) {
		var sent []sig
		slept := time.Duration(0)
		n := reapWith(func() []reapProc { return []reapProc{orphan, alive, other} },
			func(pid int, f bool) { sent = append(sent, sig{pid, f}) },
			time.Second, func(d time.Duration) { slept = d })
		if n != 1 || slept != time.Second || len(sent) != 2 ||
			sent[0] != (sig{500, false}) || sent[1] != (sig{500, true}) {
			t.Fatalf("n=%d slept=%v sent=%v", n, slept, sent)
		}
	})
	t.Run("exits on term", func(t *testing.T) {
		var sent []sig
		calls := 0
		reapWith(func() []reapProc {
			calls++
			if calls == 1 {
				return []reapProc{orphan}
			}
			return nil
		}, func(pid int, f bool) { sent = append(sent, sig{pid, f}) }, 0, func(time.Duration) {})
		if len(sent) != 1 || sent[0].force {
			t.Fatalf("sent=%v", sent)
		}
	})
	t.Run("reused pid", func(t *testing.T) {
		var sent []sig
		calls := 0
		reapWith(func() []reapProc {
			calls++
			if calls == 1 {
				return []reapProc{orphan}
			}
			return []reapProc{{500, 77, "/bin/vim"}} // pid reused
		}, func(pid int, f bool) { sent = append(sent, sig{pid, f}) }, 0, func(time.Duration) {})
		if len(sent) != 1 || sent[0].force {
			t.Fatalf("sent=%v", sent)
		}
	})
	t.Run("nothing", func(t *testing.T) {
		n := reapWith(func() []reapProc { return []reapProc{alive, other} },
			func(int, bool) { t.Fatal("kill called") }, 0,
			func(time.Duration) { t.Fatal("slept") })
		if n != 0 {
			t.Fatal(n)
		}
	})
}

// Audit 52, A52-R1: an xmega65 of a MEGA65 debug run carries PageZero's
// socket folder in -uartmon and is reaped; a user's own Xemu is not.
func TestIsOrphanXemu(t *testing.T) {
	const sock = " -uartmon /var/folders/ab/T/pzm65-1234567/mon"
	cases := []struct {
		name string
		p    reapProc
		want bool
	}{
		{"debug orphan", reapProc{600, 1, "/Applications/Xemu/xmega65 -besure -fastboot -useinitrom -prg /p/a.prg" + sock}, true},
		{"socket then option", reapProc{600, 1, "/usr/bin/xemu-xmega65 -besure -fastboot -prg /p/a.prg" + sock + " -nosound"}, true},
		{"space in tmp", reapProc{600, 1, "/opt/xmega65 -besure -prg /p/a.prg -uartmon /tmp/my dir/pzm65-42/mon"}, true},
		{"live parent", reapProc{600, 4242, "/opt/xmega65 -besure -prg /p/a.prg" + sock}, false},
		{"plain run", reapProc{600, 1, "/opt/xmega65 -besure -fastboot -prg /p/a.prg"}, false},
		{"user's uartmon", reapProc{600, 1, "/opt/xmega65 -besure -uartmon :4510"}, false},
		{"user's socket", reapProc{600, 1, "/opt/xmega65 -besure -uartmon /tmp/xemu/mon"}, false},
		{"no besure", reapProc{600, 1, "/opt/xmega65 -fastboot" + sock}, false},
		{"other program", reapProc{600, 1, "/opt/x16emu -besure" + sock}, false},
		{"letters in folder", reapProc{600, 1, "/opt/xmega65 -besure -uartmon /tmp/pzm65-12a/mon"}, false},
		{"mon prefix", reapProc{600, 1, "/opt/xmega65 -besure -uartmon /tmp/pzm65-12/monitor"}, false},
		{"relative", reapProc{600, 1, "/opt/xmega65 -besure -uartmon pzm65-12/mon"}, false},
	}
	for _, c := range cases {
		if got := isOrphan(c.p); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
