package addrref

import "testing"

// reason resolves the use at "|" and returns the detail of the answer: "" when
// the value is known.
func reason(t *testing.T, src string) string {
	t.Helper()
	refs := resolve(t, LangBasic, src, testEnv())
	if len(refs) == 0 {
		t.Fatalf("no reference in %q", src)
	}
	if refs[0].Known {
		return ""
	}
	if refs[0].Why != WhyVariable {
		t.Fatalf("%q: why %q, want a variable", src, refs[0].Why)
	}
	return refs[0].Detail
}

// The value of a BASIC variable is used only when every way to run the use
// passes the assignment: text order is not enough.
func TestBasicRunOrder(t *testing.T) {
	v := func(detail string) want { return want{addr: -1, why: WhyVariable, strong: true} }
	known := want{addr: 0xD000, strong: true}

	check(t, "straight", LangBasic, "10 V=53248\n20 A=1\n30 POKE |V,0\n", known)
	check(t, "same line", LangBasic, "10 V=53248:POKE |V,0\n", known)
	// A jump from before the assignment into the lines after it skips it.
	check(t, "goto over", LangBasic, "10 GOTO 30\n20 V=53248\n30 POKE |V,0\n", v(""))
	check(t, "gosub into", LangBasic, "5 GOSUB 100\n10 V=53248\n20 END\n100 POKE |V,0\n110 RETURN\n", v(""))
	check(t, "on goto", LangBasic, "5 ON A GOTO 30,40\n10 V=53248\n30 A=1\n40 POKE |V,0\n", v(""))
	check(t, "then number", LangBasic, "5 IF A THEN 40\n10 V=53248\n20 A=1\n40 POKE |V,0\n", v(""))
	// The jump is from the lines between: the assignment ran first.
	check(t, "gosub after", LangBasic, "10 V=53248\n20 GOSUB 100\n30 END\n100 POKE |V,0\n110 RETURN\n", known)
	check(t, "loop inside", LangBasic, "10 V=53248\n20 A=A+1\n30 IF A<3 THEN 20\n40 POKE |V,0\n", known)
	// A jump to a line before the assignment, or after the use, does not matter.
	check(t, "back before", LangBasic, "5 A=1\n10 V=53248\n20 IF A THEN 5\n30 POKE |V,0\n", known)
	check(t, "to after", LangBasic, "10 V=53248\n20 POKE |V,0\n30 GOTO 50\n50 END\n", known)
	// An assignment that only runs under an IF.
	check(t, "conditional", LangBasic, "10 IF A THEN V=53248\n20 POKE |V,0\n", v(""))
	check(t, "after if on the line", LangBasic, "10 IF A THEN 30:V=53248\n20 POKE |V,0\n30 END\n", v(""))
	check(t, "if before on another line", LangBasic, "10 IF A THEN 30\n15 V=53248\n20 POKE |V,0\n30 END\n", known)
	// A chain: each step is checked.
	check(t, "chain skipped", LangBasic, "10 V=53248\n15 GOTO 30\n20 B=V+32\n30 POKE |B,0\n", v(""))
	check(t, "chain", LangBasic, "10 V=53248\n20 B=V+32\n30 POKE |B,0\n", want{addr: 0xD020, strong: true})
}

func TestStructuredBasicVariablesAreNotFollowed(t *testing.T) {
	check(t, "variable", LangSBasic, "v = $d020\npoke |v, 5\n", want{addr: -1, why: WhyVariable, strong: true})
	check(t, "const", LangSBasic, "const v = $d020\npoke |v, 5\n", want{addr: 0xD020, strong: true})
}

// A jump typed in direct mode (a line without a number) is not part of the run
// of the program: it can land on any line, so it skips the assignment. It is
// reported as "direct", also when it stands between the two lines.
func TestBasicDirectModeJump(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"direct goto over", "10 V=53248\nGOTO 30\n30 POKE |V,0\n", "direct"},
		{"direct goto before", "GOTO 30\n10 V=53248\n30 POKE |V,0\n", "direct"},
		{"direct goto after", "10 V=53248\n30 POKE |V,0\nGOTO 30\n", "direct"},
		{"direct run", "10 V=53248\nRUN 30\n30 POKE |V,0\n", "direct"},
		{"direct gosub to the assignment", "10 V=53248\n30 POKE |V,0\nGOSUB 10\n", ""},
		{"direct goto before the assignment", "10 A=1\nGOTO 10\n20 V=53248\n30 POKE |V,0\n", ""},
		{"direct goto without target", "10 V=53248\nGOTO 99\n30 POKE |V,0\n", ""},
		// A numbered jump from outside is still a "runorder" one, and wins.
		{"both", "5 GOTO 30\n10 V=53248\nGOTO 30\n30 POKE |V,0\n", "runorder"},
		{"no direct line", "10 V=53248\n30 POKE |V,0\n", ""},
	}
	for _, c := range cases {
		if got := reason(t, c.src); got != c.want {
			t.Errorf("%s: reason %q, want %q", c.name, got, c.want)
		}
	}
}

// A LOAD between the assignment and the use replaces the program and may
// overwrite the variables.
func TestBasicLoadBetween(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"load between", "10 V=53248\n20 LOAD \"X\",8\n30 POKE |V,0\n", "load"},
		{"load on the line", "10 V=53248:LOAD \"X\",8:POKE |V,0\n", "load"},
		{"load after", "10 V=53248\n20 POKE |V,0\n30 LOAD \"X\",8\n", ""},
		{"load before", "10 LOAD \"X\",8\n20 V=53248\n30 POKE |V,0\n", ""},
		{"load behind then", "10 V=53248\n20 IF A THEN LOAD \"X\",8\n30 POKE |V,0\n", "load"},
		{"load in a routine", "10 V=53248\n20 GOSUB 100\n30 POKE |V,0\n40 END\n100 LOAD \"X\",8\n110 RETURN\n", "load"},
		{"routine without load", "10 V=53248\n20 GOSUB 100\n30 POKE |V,0\n40 END\n100 A=1\n110 RETURN\n", ""},
		{"unnumbered load", "10 V=53248\nLOAD \"X\",8\n30 POKE |V,0\n", ""},
	}
	for _, c := range cases {
		if got := reason(t, c.src); got != c.want {
			t.Errorf("%s: reason %q, want %q", c.name, got, c.want)
		}
	}
}

// A POKE between the assignment and the use may overwrite a variable when its
// address is not known or is in the memory of the program and its variables.
func TestBasicPokeIntoVariableSpace(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"vic register", "10 V=53248\n20 POKE 53280,0\n30 POKE |V,0\n", ""},
		{"screen", "10 V=53248\n20 POKE 1024,1\n30 POKE |V,0\n", ""},
		{"sprite pointer", "10 V=53248\n20 POKE 2040,13\n30 POKE |V,0\n", ""},
		{"code area", "10 V=53248\n20 POKE 49152,96\n30 POKE |V,0\n", ""},
		{"basic ram", "10 V=53248\n20 POKE 8192,255\n30 POKE |V,0\n", "poke"},
		{"start of basic", "10 V=53248\n20 POKE 2049,0\n30 POKE |V,0\n", "poke"},
		{"top of basic", "10 V=53248\n20 POKE 40959,0\n30 POKE |V,0\n", "poke"},
		{"above basic", "10 V=53248\n20 POKE 40960,0\n30 POKE |V,0\n", ""},
		{"pointer", "10 V=53248\n20 POKE 55,0\n30 POKE |V,0\n", "poke"},
		{"other zero page", "10 V=53248\n20 POKE 251,0\n30 POKE |V,0\n", ""},
		{"unknown address", "10 V=53248\n20 POKE A,0\n30 POKE |V,0\n", "poke"},
		{"address from a constant", "10 V=53248\n15 B=8192\n20 POKE B,0\n30 POKE |V,0\n", "poke"},
		{"address from a safe constant", "10 V=53248\n15 B=53280\n20 POKE B,0\n30 POKE |V,0\n", ""},
		{"the use is the poke", "10 V=53248\n20 POKE |V,0\n", ""},
		{"after the use", "10 V=53248\n20 POKE |V,0\n30 POKE A,0\n", ""},
		{"before the assignment", "5 POKE A,0\n10 V=53248\n20 POKE |V,0\n", ""},
		{"poke in a routine", "10 V=53248\n20 GOSUB 100\n30 POKE |V,0\n40 END\n100 POKE 8192,1\n110 RETURN\n", "poke"},
		{"safe poke in a routine", "10 V=53248\n20 GOSUB 100\n30 POKE |V,0\n40 END\n100 POKE 53281,1\n110 RETURN\n", ""},
		{"address chain", "10 V=53248\n20 POKE V+32,1\n30 POKE |V,0\n", ""},
		{"expression in the address", "10 V=53248\n20 POKE (8192+1),1\n30 POKE |V,0\n", "poke"},
		{"comma inside brackets", "10 V=53248\n20 POKE PEEK(56),1\n30 POKE |V,0\n", "poke"},
	}
	for _, c := range cases {
		if got := reason(t, c.src); got != c.want {
			t.Errorf("%s: reason %q, want %q", c.name, got, c.want)
		}
	}
}

// Many POKEs between an assignment and a use are answered within the budget.
func TestBasicEventsAreBounded(t *testing.T) {
	var b []byte
	b = append(b, "10 V=53248\n"...)
	for i := 0; i < 3000; i++ {
		b = append(b, []byte(itoa(20+i)+" POKE A"+itoa(i%7)+",0\n")...)
	}
	b = append(b, "9000 POKE |V,0\n"...)
	if got := reason(t, string(b)); got != "poke" {
		t.Errorf("reason %q, want poke", got)
	}
}
