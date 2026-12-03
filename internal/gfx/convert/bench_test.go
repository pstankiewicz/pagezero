package convert

import "testing"

func BenchmarkMulticolourBitmapFSFullSearch(b *testing.B) {
	img := noiseImage(320, 200, 1)
	o := Options{Dither: DitherFloydSteinberg}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := ConvertMulticolourBitmap(bg, img, o); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMulticolourBitmapExhaustive(b *testing.B) {
	img := noiseImage(320, 200, 1)
	o := Options{Dither: DitherFloydSteinberg, Exhaustive: true}
	for i := 0; i < b.N; i++ {
		if _, err := ConvertMulticolourBitmap(bg, img, o); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkHiresBitmapFS(b *testing.B) {
	img := noiseImage(320, 200, 1)
	o := Options{Dither: DitherFloydSteinberg}
	for i := 0; i < b.N; i++ {
		if _, err := ConvertHiresBitmap(bg, img, o); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMulticolourSprite(b *testing.B) {
	img := noiseImage(64, 64, 1)
	for i := 0; i < b.N; i++ {
		if _, err := ConvertMulticolourSprite(bg, img, Options{Dither: DitherFloydSteinberg}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkText(b *testing.B) {
	img := noiseImage(320, 200, 1)
	o := Options{Charset: testCharset()}
	for i := 0; i < b.N; i++ {
		if _, err := ConvertText(bg, img, o); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMulticolourText(b *testing.B) {
	img := noiseImage(320, 200, 1)
	o := Options{Charset: testCharset()}
	for i := 0; i < b.N; i++ {
		if _, err := ConvertMulticolourText(bg, img, o); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDecodeAndScale4096(b *testing.B) {
	img := noiseImage(2048, 2048, 1)
	for i := 0; i < b.N; i++ {
		if _, err := Scale(img, 160, 200, 320, ScaleOptions{Fit: FitCover}); err != nil {
			b.Fatal(err)
		}
	}
}
