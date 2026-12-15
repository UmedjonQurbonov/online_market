package images

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand/v2"
	"testing"
)

// photo похожа на снимок: плавные переходы и шум матрицы. Чистый шум
// кодируется хуже любой фотографии, однотонная заливка - лучше.
func photo(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	r := rand.New(rand.NewPCG(1, 2))
	for y := range h {
		for x := range w {
			n := uint8(r.IntN(24))
			img.Set(x, y, color.RGBA{uint8(x*255/w)/2 + n, uint8(y*255/h)/2 + n, uint8((x+y)*255/(w+h)) + n/2, 255})
		}
	}
	return img
}

func jpegOf(t testing.TB, img image.Image, quality int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func BenchmarkProcess12MP(b *testing.B) { benchmarkProcess(b, 4000, 3000, 90) }

// Наибольший допустимый снимок (MaxPixels).
// Качество ниже, чтобы файл уложился в MaxBytes.
func BenchmarkProcess40MP(b *testing.B) { benchmarkProcess(b, 8000, 5000, 60) }

func benchmarkProcess(b *testing.B, w, h, quality int) {
	data := jpegOf(b, photo(w, h), quality)
	b.Logf("jpeg: %d KB", len(data)>>10)
	p := NewProcessor(1)
	for b.Loop() {
		variants, err := p.Process(context.Background(), data)
		if err != nil {
			b.Fatal(err)
		}
		if len(variants) != len(Sizes) {
			b.Fatal(len(variants))
		}
	}
}
