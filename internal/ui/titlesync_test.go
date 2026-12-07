package ui

import "testing"

func TestTitleSyncWaitsForFocus(t *testing.T) {
	ts := newTitleSync("a")
	if _, ok := ts.Want("a"); ok {
		t.Fatal("unchanged title applied")
	}
	if _, ok := ts.Want("b"); ok {
		t.Fatal("title applied while unfocused")
	}
	if _, ok := ts.Want("c"); ok {
		t.Fatal("title applied while unfocused")
	}
	if got, ok := ts.Focus(true); !ok || got != "c" {
		t.Fatalf("focus gain gave %q, %v; want the newest title c", got, ok)
	}
	if _, ok := ts.Focus(true); ok {
		t.Fatal("title applied twice")
	}
	if got, ok := ts.Want("d"); !ok || got != "d" {
		t.Fatalf("focused change gave %q, %v", got, ok)
	}
	if _, ok := ts.Focus(false); ok {
		t.Fatal("focus loss applied a title")
	}
	if _, ok := ts.Want("e"); ok {
		t.Fatal("title applied after focus loss")
	}
	if got, ok := ts.Want("d"); ok {
		t.Fatalf("title back to the applied one gave %q", got)
	}
	if _, ok := ts.Focus(true); ok {
		t.Fatal("nothing pending after returning to the applied title")
	}
}
