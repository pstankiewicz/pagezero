package addrref

import "testing"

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
