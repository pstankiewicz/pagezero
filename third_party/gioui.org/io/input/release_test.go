// SPDX-License-Identifier: Unlicense OR MIT

package input

import (
	"image"
	"runtime"
	"testing"
	"weak"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"
)

// A tag that is gone from the frame is not kept by the router's reused
// arrays (PageZero: a closed editor was held past the length of the key
// filters and the focus order until a later frame reused the slot).
func TestRouterReleasesOldTags(t *testing.T) {
	type widget struct{ payload [1 << 16]byte }
	r := new(Router)
	keep := new(widget)
	frame := func(tags ...*widget) {
		ops := new(op.Ops)
		var fs []event.Filter
		for i, tag := range tags {
			fs = append(fs,
				key.FocusFilter{Target: tag},
				key.Filter{Focus: tag, Name: "A"},
				key.Filter{Focus: tag, Name: "B", Required: key.ModCtrl},
				pointer.Filter{Target: tag, Kinds: pointer.Press},
			)
			area := clip.Rect(image.Rect(0, i*10, 100, i*10+10)).Push(ops)
			event.Op(ops, tag)
			area.Pop()
		}
		// One call for all: the scratch arrays grow to their size.
		for {
			if _, ok := r.Event(fs...); !ok {
				break
			}
		}
		r.Frame(ops)
	}
	gone := func() []weak.Pointer[widget] {
		a, b := new(widget), new(widget)
		frame(keep, a, b)
		frame(keep, a, b)
		// Focus and key events: the state changes name the widgets.
		r.Source().Execute(key.FocusCmd{Tag: a})
		frame(keep, a, b)
		r.Queue(key.Event{Name: "A"}, key.Event{Name: "B", Modifiers: key.ModCtrl}, key.Event{Name: "A"})
		frame(keep, a, b)
		return []weak.Pointer[widget]{weak.Make(a), weak.Make(b)}
	}()
	frame(keep)
	frame(keep)
	runtime.GC()
	runtime.GC()
	for i, w := range gone {
		if w.Value() != nil {
			t.Errorf("widget %d left the frame but the router still holds it", i)
		}
	}
	runtime.KeepAlive(r)
	runtime.KeepAlive(keep)
}
