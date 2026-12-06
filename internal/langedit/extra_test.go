package langedit

import "testing"

func TestCompletionOffersProjectSymbols(t *testing.T) {
	env := Env{Suffix: ".asm", Extra: func() []Item {
		return []Item{{Label: "util_init", Detail: "label · lib/util.asm", Insert: "util_init"}, {Label: "mine", Insert: "mine"}}
	}}
	src := "mine nop\n jsr ut"
	c, ok := For("asm", env).Complete(buf(src), len(src))
	if !ok {
		t.Fatal("no completion")
	}
	var util, mine int
	for _, it := range c.Items {
		switch it.Label {
		case "util_init":
			util++
		case "mine":
			mine++
		}
	}
	if util != 1 {
		t.Errorf("the project symbol is offered %d times", util)
	}
	if mine != 1 {
		t.Errorf("a label of the file is offered %d times (the project copy must not repeat it)", mine)
	}

	src = "start:\nsub draw\nend sub\ngoto st"
	c, _ = For("sbasic", env).Complete(buf(src), len(src))
	n := 0
	for _, it := range c.Items {
		if it.Label == "util_init" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("structured BASIC offers the project symbol %d times", n)
	}
}
