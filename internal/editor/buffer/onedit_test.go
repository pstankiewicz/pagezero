package buffer

import "testing"

func TestOnEditReportsLines(t *testing.T) {
	b := New([]byte("one\ntwo\nthree\n"))
	var got []Edit
	b.SetOnEdit(func(e Edit) { got = append(got, e) })

	// Enter in the middle of a line.
	if _, err := b.Edit(5, 5, []byte("\n"), Other); err != nil {
		t.Fatal(err)
	}
	// Enter at the start of a line pushes it down.
	if _, err := b.Edit(0, 0, []byte("\n"), Other); err != nil {
		t.Fatal(err)
	}
	// Deleting across two lines.
	if _, err := b.Edit(2, 6, nil, Other); err != nil {
		t.Fatal(err)
	}
	// Typing a letter reports nothing: no line moved.
	if _, err := b.Edit(0, 0, []byte("x"), Typing); err != nil {
		t.Fatal(err)
	}
	want := []Edit{
		{Line: 1, Col: 1, Inserted: 1},
		{Line: 0, Col: 0, Inserted: 1, LineStart: true},
		{Line: 1, Col: 1, Removed: 1},
	}
	if len(got) != len(want) {
		t.Fatalf("reported %+v", got)
	}
	for i := range want {
		got[i].Start, got[i].Deleted, got[i].Added = 0, 0, 0 // checked in TestEditReportsBytes
		if got[i] != want[i] {
			t.Errorf("edit %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	// Undo reports the reverse change.
	got = nil
	b.Undo() // typing x: nothing moves
	b.Undo() // the deletion comes back
	if len(got) != 1 || got[0].Inserted != 1 {
		t.Fatalf("undo reported %+v", got)
	}
}

func TestEditReportsBytes(t *testing.T) {
	b := New([]byte("hello world"))
	var got []Edit
	b.AddOnChange(func(e Edit) { got = append(got, e) })
	if _, err := b.Edit(6, 11, []byte("go"), Other); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Start != 6 || got[0].Deleted != 5 || got[0].Added != 2 {
		t.Fatalf("reported %+v", got)
	}
}
