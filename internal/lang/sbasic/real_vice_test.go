package sbasic

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/lang/basic"
)

// TestRealVICEProceduresRun runs a compiled program with procedures,
// functions, recursion and the new blocks in a real VICE. The program checks
// its own results and writes the number of failures to VICE's debug cartridge
// ($D7FF), which ends VICE with that exit code. It opens an emulator window,
// so it runs only when asked:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/lang/sbasic -run RealVICE -v
func TestRealVICEProceduresRun(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath("x64sc")
	if err != nil {
		t.Skip("x64sc is not on PATH")
	}
	src := `' every check that fails adds one to bad
function fib(n)
  if n < 2 then return n
  return fib(n - 1) + fib(n - 2)
end function

function is_even(n)
  if n = 0 then return 1
  return is_odd(n - 1)
end function

function is_odd(n)
  if n = 0 then return 0
  return is_even(n - 1)
end function

function rev$(s$)
  local first$
  if len(s$) < 2 then return s$
  first$ = left$(s$, 1)
  return rev$(mid$(s$, 2)) + first$
end function

function grade$(p)
  select case p
    case is >= 90
      return "a"
    case 50 to 89
      return "b"
    case else
      return "c"
  end select
end function

proc check(ok)
  if not ok then bad = bad + 1
end proc

proc fill(n)
  if n = 0 then exit proc
  local i
  for i = 1 to n
    total = total + i
    if i < 3 then fill(i - 1)
  next i
end proc

bad = 0
check(fib(10) = 55)
check(is_even(10) = 1 and is_odd(7) = 1)
check(rev$("pagezero") = "orezegap")
check(grade$(95) + grade$(60) + grade$(10) = "abc")
x = 0
repeat
  x = x + 1
until x * fib(3) >= 10
check(x = 5)
total = 0
fill(4)
check(total = 11)
poke 55295, bad
`
	res, ds := Compile([]byte(src), Options{Path: "run.sbas"})
	if HasErrors(ds) {
		t.Fatalf("%v", ds)
	}
	prg, _, tds := basic.Tokenize([]byte(res.Text), basic.Options{LoadAddress: 0x0801})
	if prg == nil || basic.HasErrors(tds) {
		t.Fatalf("%v\n%s", tds, res.Text)
	}
	path := filepath.Join(t.TempDir(), "run.prg")
	if err := os.WriteFile(path, prg, 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-default", "-sounddev", "dummy", "-warp", "-debugcart",
		"-limitcycles", "100000000", "-autostartprgmode", "1", "-autostart", path)
	cmd.WaitDelay = 5 * time.Second // the run cannot outlive its context
	out, err := cmd.CombinedOutput()
	var ee *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &ee):
		t.Fatalf("VICE exit code %d (failed checks, or the program stopped)\n%s\n%s", ee.ExitCode(), res.Text, tail(out))
	default:
		t.Fatalf("%v", err)
	}
}

func tail(b []byte) string {
	if len(b) > 2000 {
		b = b[len(b)-2000:]
	}
	return string(b)
}
