package ui

import (
	"runtime"
	"testing"
	"weak"
)

// A question that was answered is not kept alive: its buttons' actions name
// the tabs and documents they were made for, and closed work must be freed
// (the project soak found 5 MB held by the tag pointers into the box).
func TestAnsweredModalIsReleased(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	wp := func() weak.Pointer[[1 << 20]byte] {
		payload := new([1 << 20]byte)
		s.showModal("first", "message", modalBtn{label: "OK", def: true, act: func() { payload[0]++ }})
		return weak.Make(payload)
	}()
	h.frame()
	s.answerModal(0)
	// Only the next question: the box before it is still in modalTags.
	s.showModal("next", "message", modalBtn{label: "OK", def: true})
	h.frame()
	s.answerModal(0)
	h.frame()
	runtime.GC()
	runtime.GC()
	if wp.Value() != nil {
		t.Fatal("an answered question still holds what its buttons captured")
	}
}
