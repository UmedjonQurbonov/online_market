package images

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"strings"
	"testing"

	"github.com/gen2brain/webp"
)

func solid(w, h int, c color.Color) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	return img
}

func pngOf(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func webpOf(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := webp.Encode(&buf, img, webp.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// withExif вставляет после SOI сегмент APP1 с TIFF: поворот и марка камеры.
func withExif(jpg []byte, order binary.ByteOrder, orientation uint16, make string) []byte {
	var tiff bytes.Buffer
	if order == binary.LittleEndian {
		tiff.WriteString("II")
	} else {
		tiff.WriteString("MM")
	}
	put16 := func(v uint16) { _ = binary.Write(&tiff, order, v) }
	put32 := func(v uint32) { _ = binary.Write(&tiff, order, v) }
	put16(42)
	put32(8)      // IFD0 сразу после заголовка
	put16(2)      // две записи
	put16(0x010F) // Make, ASCII
	put16(2)
	put32(uint32(len(make) + 1))
	put32(8 + 2 + 2*12 + 4) // строка после IFD
	put16(0x0112)           // Orientation, SHORT
	put16(3)
	put32(1)
	put16(orientation)
	put16(0)
	put32(0) // следующего IFD нет
	tiff.WriteString(make + "\x00")

	segment := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	app1 := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(app1[2:], uint16(len(segment)+2))
	out := append([]byte{}, jpg[:2]...)
	out = append(out, app1...)
	out = append(out, segment...)
	return append(out, jpg[2:]...)
}

func process1(t *testing.T, data []byte) ([]Variant, error) {
	t.Helper()
	return NewProcessor(1).Process(context.Background(), data)
}

func decoded(t *testing.T, v Variant) image.Image {
	t.Helper()
	if got := http.DetectContentType(v.Data); got != v.Size.ContentType() {
		t.Fatalf("%s is %s", v.Size.Name, got)
	}
	decode := decodeWebP
	if v.Size.JPEG {
		decode = jpegFormat.decode
	}
	img, err := decode(v.Data)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != v.Width || b.Dy() != v.Height {
		t.Fatalf("%s: %v, recorded %dx%d", v.Size.Name, b, v.Width, v.Height)
	}
	return img
}

func TestCodecIsBuiltIn(t *testing.T) {
	if err := CheckCodec(); err != nil {
		t.Fatal(err)
	}
}

func TestSizes(t *testing.T) {
	cases := []struct {
		name     string
		data     []byte
		expected [4][2]int // thumb, card, share, full
	}{
		{"jpeg landscape", jpegOf(t, photo(4000, 3000), 90), [4][2]int{{160, 120}, {600, 450}, {1200, 900}, {1600, 1200}}},
		{"png portrait", pngOf(t, photo(900, 1800)), [4][2]int{{80, 160}, {300, 600}, {600, 1200}, {800, 1600}}},
		{"webp small is not enlarged", webpOf(t, photo(100, 50)), [4][2]int{{100, 50}, {100, 50}, {100, 50}, {100, 50}}},
		{"thin strip", pngOf(t, photo(5000, 2)), [4][2]int{{160, 1}, {600, 1}, {1200, 1}, {1600, 1}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			variants, err := process1(t, c.data)
			if err != nil {
				t.Fatal(err)
			}
			if len(variants) != len(Sizes) {
				t.Fatalf("got %d sizes", len(variants))
			}
			for i, v := range variants {
				if v.Size != Sizes[i] {
					t.Fatalf("size %d is %v", i, v.Size)
				}
				// Содержимое не потерялось: фото непрозрачное.
				if _, _, _, a := decoded(t, v).At(v.Width/2, v.Height/2).RGBA(); a < 0xFF00 {
					t.Errorf("%s: alpha %x", v.Size.Name, a)
				}
				if got := [2]int{v.Width, v.Height}; got != c.expected[i] {
					t.Errorf("%s: %v, expected %v", v.Size.Name, got, c.expected[i])
				}
			}
		})
	}
}

func TestRejects(t *testing.T) {
	gif := []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;")
	broken := jpegOf(t, photo(40, 40), 90)[:200]
	cases := []struct {
		name     string
		data     []byte
		expected error
	}{
		{"empty", nil, ErrInvalid},
		{"gif", gif, ErrInvalid},
		{"html named as image", []byte("<html><script>alert(1)</script></html>"), ErrInvalid},
		{"jpeg cut off", broken, ErrInvalid},
		{"riff but not webp", []byte("RIFF\x10\x00\x00\x00WAVEfmt "), ErrInvalid},
		{"side over limit", pngHeader(t, MaxSide+1, 1), ErrTooLarge},
		{"pixels over limit", pngHeader(t, 7000, 7000), ErrTooLarge},
		{"file over limit", append(pngOf(t, photo(10, 10)), make([]byte, MaxBytes)...), ErrTooLarge},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := process1(t, c.data); !errors.Is(err, c.expected) {
				t.Fatalf("got %v, expected %v", err, c.expected)
			}
		})
	}
}

// pngHeader - PNG, у которого заголовок обещает w×h, а пикселей нет. Если
// лимит проверяется до декодирования, ошибка - ErrTooLarge, а не ErrInvalid.
func pngHeader(t *testing.T, w, h uint32) []byte {
	data := pngOf(t, photo(1, 1))
	ihdr := data[8:]
	binary.BigEndian.PutUint32(ihdr[8:], w)
	binary.BigEndian.PutUint32(ihdr[12:], h)
	binary.BigEndian.PutUint32(ihdr[21:], crc32.ChecksumIEEE(ihdr[4:21]))
	return data[:8+25]
}

func TestMetadataIsRemoved(t *testing.T) {
	data := withExif(jpegOf(t, photo(300, 200), 90), binary.BigEndian, 1, "SecretPhoneModel")
	variants, err := process1(t, data)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range variants {
		if bytes.Contains(v.Data, []byte("SecretPhoneModel")) || bytes.Contains(v.Data, []byte("EXIF")) || bytes.Contains(v.Data, []byte("Exif")) {
			t.Fatalf("%s keeps metadata", v.Size.Name)
		}
	}
}

func TestPhoneRotation(t *testing.T) {
	// Слева красное, справа синее. Поворот 6 - на 90 градусов по часовой:
	// красное оказывается сверху.
	src := solid(400, 200, color.NRGBA{0, 0, 255, 255})
	for y := range 200 {
		for x := range 200 {
			src.Set(x, y, color.NRGBA{255, 0, 0, 255})
		}
	}
	for _, order := range []binary.ByteOrder{binary.BigEndian, binary.LittleEndian} {
		variants, err := process1(t, withExif(jpegOf(t, src, 95), order, 6, "Phone"))
		if err != nil {
			t.Fatal(err)
		}
		thumb := variants[0]
		if thumb.Width != 80 || thumb.Height != 160 {
			t.Fatalf("%v: thumb %dx%d", order, thumb.Width, thumb.Height)
		}
		img := decoded(t, thumb)
		top, bottom := img.At(40, 20), img.At(40, 140)
		if r, _, b, _ := top.RGBA(); r < 0xC000 || b > 0x4000 {
			t.Errorf("%v: top is %v, expected red", order, top)
		}
		if r, _, b, _ := bottom.RGBA(); b < 0xC000 || r > 0x4000 {
			t.Errorf("%v: bottom is %v, expected blue", order, bottom)
		}
	}
}

func TestOrient(t *testing.T) {
	// a b c
	// d e f
	src := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	for i, name := range "abcdef" {
		src.Pix[i*4] = uint8(name)
		src.Pix[i*4+3] = 255
	}
	expected := map[int][]string{
		1: {"abc", "def"},
		2: {"cba", "fed"},
		3: {"fed", "cba"},
		4: {"def", "abc"},
		5: {"ad", "be", "cf"},
		6: {"da", "eb", "fc"},
		7: {"fc", "eb", "da"},
		8: {"cf", "be", "ad"},
	}
	for orientation, rows := range expected {
		img := toNRGBA(orient(src, orientation))
		var got []string
		for y := range img.Rect.Dy() {
			var row strings.Builder
			for x := range img.Rect.Dx() {
				row.WriteByte(img.Pix[img.PixOffset(x, y)])
			}
			got = append(got, row.String())
		}
		if strings.Join(got, "/") != strings.Join(rows, "/") {
			t.Errorf("orientation %d: %v, expected %v", orientation, got, rows)
		}
	}
}

func TestJPEGOrientation(t *testing.T) {
	plain := jpegOf(t, photo(8, 8), 90)
	for v := uint16(1); v <= 8; v++ {
		if got := jpegOrientation(withExif(plain, binary.LittleEndian, v, "X")); got != int(v) {
			t.Errorf("little endian %d: got %d", v, got)
		}
		if got := jpegOrientation(withExif(plain, binary.BigEndian, v, "X")); got != int(v) {
			t.Errorf("big endian %d: got %d", v, got)
		}
	}
	for name, data := range map[string][]byte{
		"no exif":      plain,
		"out of range": withExif(plain, binary.BigEndian, 9, "X"),
		"cut in exif":  withExif(plain, binary.BigEndian, 6, "X")[:30],
		"only soi":     {0xFF, 0xD8},
	} {
		if got := jpegOrientation(data); got != 1 {
			t.Errorf("%s: got %d, expected 1", name, got)
		}
	}
}

// Испорченный EXIF не должен ронять сервер.
func FuzzJPEGOrientation(f *testing.F) {
	plain := []byte{0xFF, 0xD8, 0xFF, 0xD9}
	f.Add(withExif(plain, binary.BigEndian, 6, "X"))
	f.Add(withExif(plain, binary.LittleEndian, 3, "Y"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if v := jpegOrientation(data); v < 1 || v > 8 {
			t.Fatal(v)
		}
	})
}

func TestTransparencyKept(t *testing.T) {
	// Левая половина прозрачная, правая - непрозрачная белая.
	src := solid(3200, 400, color.NRGBA{255, 255, 255, 255})
	for y := range 400 {
		for x := range 1600 {
			src.Set(x, y, color.NRGBA{})
		}
	}
	variants, err := process1(t, pngOf(t, src))
	if err != nil {
		t.Fatal(err)
	}
	img := decoded(t, variants[3])
	if _, _, _, a := img.At(100, 100).RGBA(); a > 0x1000 {
		t.Errorf("left alpha %x, expected transparent", a)
	}
	// Белая сторона остаётся белой, а не сереет от смешивания с прозрачной.
	if r, g, b, a := img.At(1500, 100).RGBA(); a < 0xF000 || r < 0xF000 || g < 0xF000 || b < 0xF000 {
		t.Errorf("right is %x %x %x %x, expected white", r, g, b, a)
	}
}

// WebP хранит цвет в узком диапазоне: белое должно остаться белым, а не
// посереть при каждом перекодировании.
func TestWebPColorsKept(t *testing.T) {
	// Слева чёрное, справа белое.
	src := solid(64, 64, color.NRGBA{255, 255, 255, 255})
	for y := range 64 {
		for x := range 32 {
			src.Set(x, y, color.NRGBA{0, 0, 0, 255})
		}
	}
	data := webpOf(t, src)
	for range 3 { // фото, загруженное повторно, не тускнеет
		variants, err := process1(t, data)
		if err != nil {
			t.Fatal(err)
		}
		data = variants[3].Data
	}
	img := decoded(t, Variant{Size: Sizes[3], Data: data, Width: 64, Height: 64})
	if r, g, b, _ := img.At(52, 32).RGBA(); r < 0xFD00 || g < 0xFD00 || b < 0xFD00 {
		t.Errorf("white became %x %x %x", r, g, b)
	}
	if r, g, b, _ := img.At(12, 32).RGBA(); r > 0x0300 || g > 0x0300 || b > 0x0300 {
		t.Errorf("black became %x %x %x", r, g, b)
	}
}

func TestShrinkAveragesWithAlpha(t *testing.T) {
	// Две прозрачные точки и две белые: в среднем белый полупрозрачный. Цвет
	// прозрачных точек (красный) не должен примешиваться.
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	copy(src.Pix, []byte{255, 0, 0, 0, 255, 0, 0, 0, 255, 255, 255, 255, 255, 255, 255, 255})
	got := shrink(src, 2).Pix
	if got[0] != 255 || got[1] != 255 || got[2] != 255 || got[3] < 126 || got[3] > 128 {
		t.Fatalf("got %v", got)
	}
	// Шахматная доска из чёрного и белого становится серой.
	board := image.NewGray(image.Rect(0, 0, 4, 4))
	for i := range board.Pix {
		if (i/4+i%4)%2 == 0 {
			board.Pix[i] = 255
		}
	}
	for _, v := range shrink(board, 2).Pix[:3] {
		if v < 126 || v > 128 {
			t.Fatalf("board: %v", shrink(board, 2).Pix)
		}
	}
}

func TestProcessorWaitsForSlot(t *testing.T) {
	p := NewProcessor(1)
	p.slots <- struct{}{} // слот занят другой фотографией
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.Process(ctx, pngOf(t, photo(10, 10))); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	<-p.slots
	if _, err := p.Process(context.Background(), pngOf(t, photo(10, 10))); err != nil {
		t.Fatal(err)
	}
}

// В JPEG нет прозрачности: под тёмным рисунком фон белый, под светлым - тёмный.
func TestShareBackground(t *testing.T) {
	for name, c := range map[string]struct {
		drawing color.Color
		light   bool
	}{"dark": {color.Black, true}, "red": {color.NRGBA{R: 200, A: 255}, true}, "white": {color.White, false}} {
		img := image.NewNRGBA(image.Rect(0, 0, 40, 40))
		for y := range 10 {
			for x := range 40 {
				img.Set(x, y, c.drawing)
			}
		}
		variants, err := process1(t, pngOf(t, img))
		if err != nil {
			t.Fatal(err)
		}
		r, _, _, _ := decoded(t, variants[2]).At(20, 30).RGBA()
		if light := r > 0xF000; light != c.light || (!light && r > 0x3000) {
			t.Errorf("%s: background %x", name, r)
		}
	}
}
