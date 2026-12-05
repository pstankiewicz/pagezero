package sid

import "testing"

// BenchmarkEngineFrame measures one frame of the tone tune with reSIDfp (sinc
// resampling). A frame is 20 ms of sound, so ns/op divided by 20e6 is the
// share of one core a real-time player needs.
func BenchmarkEngineFrame(b *testing.B) {
	if !Available() {
		b.Skip("built without cgo")
	}
	tune, err := Parse(toneTune().bytes())
	if err != nil {
		b.Fatal(err)
	}
	e, err := NewEngine(tune, Config{})
	if err != nil {
		b.Fatal(err)
	}
	defer e.Close()
	if err := e.Start(1); err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		if _, err := e.RunFrame(); err != nil {
			b.Fatal(err)
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := e.RunFrame(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkEngineFrameScope is BenchmarkEngineFrame with the oscilloscope
// attached: the cost of the three extra chips per SID.
func BenchmarkEngineFrameScope(b *testing.B) {
	if !Available() {
		b.Skip("built without cgo")
	}
	tune, err := Parse(toneTune().bytes())
	if err != nil {
		b.Fatal(err)
	}
	e, err := NewEngine(tune, Config{})
	if err != nil {
		b.Fatal(err)
	}
	defer e.Close()
	if err := e.Start(1); err != nil {
		b.Fatal(err)
	}
	if err := e.AttachScope(); err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		if _, err := e.RunFrame(); err != nil {
			b.Fatal(err)
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := e.RunFrame(); err != nil {
			b.Fatal(err)
		}
	}
}
