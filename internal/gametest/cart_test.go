package gametest

import "testing"

func TestCheckStartCart(t *testing.T) {
	cart := Env{Cartridge: "/x/game.crt"}
	if err := checkStart(cart, nil, "", ""); err != nil {
		t.Fatal(err)
	}
	if checkStart(cart, nil, "", "$0801") == nil {
		t.Error("entry with a cartridge")
	}
	both := Env{Cartridge: "/x/game.crt", Disk8: "/x/a.d64", NoDrive8: true}
	if checkStart(both, nil, "", "") == nil {
		t.Error("disk with no drive")
	}
	if err := checkStart(Env{}, []byte{1, 8, 0x4c, 0, 8}, "", "$0800"); err != nil {
		t.Errorf("PRG: %v", err)
	}
	if checkStart(Env{}, []byte{1}, "", "") == nil {
		t.Error("a short PRG")
	}
}
