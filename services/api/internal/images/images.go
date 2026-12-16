// Package images проверяет загруженные фотографии и готовит из них WebP
// нужных размеров (ADR-008).
package images

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"

	"github.com/gen2brain/webp"
	"golang.org/x/image/draw"
)

const (
	// MaxBytes - наибольший размер загружаемого файла.
	MaxBytes = 10 << 20
	// MaxPixels и MaxSide проверяются до декодирования: маленький файл может
	// распаковаться в гигабайты пикселей.
	MaxPixels = 40_000_000
	MaxSide   = 10_000
	// Quality - качество WebP и JPEG.
	Quality = 80
)

var (
	// ErrInvalid - не JPEG, PNG или WebP либо испорченный файл.
	ErrInvalid = errors.New("images: unsupported or broken image")
	// ErrTooLarge - файл или картинка больше допустимого.
	ErrTooLarge = errors.New("images: image is too large")
)

// Size - один из готовых размеров: длинная сторона не больше Side.
type Size struct {
	Name string
	Side int
	JPEG bool // иначе WebP
}

// File - имя файла этого размера.
func (s Size) File() string {
	if s.JPEG {
		return s.Name + ".jpg"
	}
	return s.Name + ".webp"
}

// ContentType - MIME файла этого размера.
func (s Size) ContentType() string {
	if s.JPEG {
		return "image/jpeg"
	}
	return "image/webp"
}

// Sizes - размеры, которые хранятся у каждой фотографии. Последний - самый
// большой, по нему записываются размеры фотографии. share - картинка для ссылок
// в мессенджерах: не все они показывают WebP (ADR-010).
var Sizes = []Size{{Name: "thumb", Side: 160}, {Name: "card", Side: 600}, {Name: "share", Side: 1200, JPEG: true}, {Name: "full", Side: 1600}}

// Variant - фотография одного размера.
type Variant struct {
	Size          Size
	Data          []byte
	Width, Height int
}

// CheckCodec возвращает ошибку, если WebP кодирует libwebp, установленный в
// системе. Без тега сборки nodynamic библиотека ищет его при запуске, и на
// разных машинах работал бы разный код (ADR-008).
func CheckCodec() error {
	if webp.Dynamic() == nil {
		return errors.New("images: system libwebp is loaded, build with -tags nodynamic")
	}
	return nil
}

// Processor обрабатывает не больше заданного числа фотографий одновременно,
// остальные ждут: так ограничены память и процессор.
type Processor struct {
	slots chan struct{}
}

// NewProcessor создаёт обработчик на parallel одновременных фотографий.
func NewProcessor(parallel int) *Processor {
	return &Processor{slots: make(chan struct{}, max(parallel, 1))}
}

// Process проверяет файл по содержимому и возвращает все размеры из Sizes.
// Метаданные не переносятся: кодируются только пиксели.
func (p *Processor) Process(ctx context.Context, data []byte) ([]Variant, error) {
	if len(data) > MaxBytes {
		return nil, ErrTooLarge
	}
	select {
	case p.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-p.slots }()
	return process(data)
}

type format struct {
	jpeg         bool // поворот записан в EXIF
	decode       func([]byte) (image.Image, error)
	decodeConfig func([]byte) (image.Config, error)
}

var (
	jpegFormat = format{
		jpeg:         true,
		decode:       func(b []byte) (image.Image, error) { return jpeg.Decode(bytes.NewReader(b)) },
		decodeConfig: func(b []byte) (image.Config, error) { return jpeg.DecodeConfig(bytes.NewReader(b)) },
	}
	pngFormat = format{
		decode:       func(b []byte) (image.Image, error) { return png.Decode(bytes.NewReader(b)) },
		decodeConfig: func(b []byte) (image.Config, error) { return png.DecodeConfig(bytes.NewReader(b)) },
	}
	webpFormat = format{
		decode:       decodeWebP,
		decodeConfig: func(b []byte) (image.Config, error) { return webp.DecodeConfig(bytes.NewReader(b)) },
	}
)

// detect определяет формат по первым байтам, а не по MIME от браузера.
func detect(data []byte) (format, bool) {
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}):
		return jpegFormat, true
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return pngFormat, true
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return webpFormat, true
	}
	return format{}, false
}

func process(data []byte) ([]Variant, error) {
	f, ok := detect(data)
	if !ok {
		return nil, ErrInvalid
	}
	config, err := f.decodeConfig(data)
	if err != nil {
		return nil, ErrInvalid
	}
	if config.Width <= 0 || config.Height <= 0 {
		return nil, ErrInvalid
	}
	if config.Width > MaxSide || config.Height > MaxSide || config.Width*config.Height > MaxPixels {
		return nil, ErrTooLarge
	}
	src, err := f.decode(data)
	if err != nil {
		return nil, ErrInvalid
	}
	orientation := 1
	if f.jpeg {
		orientation = jpegOrientation(data)
	}

	// Каждый следующий размер уменьшается из предыдущего большего: так быстрее,
	// чем каждый раз из исходника.
	variants := make([]Variant, len(Sizes))
	from := src
	for i := len(Sizes) - 1; i >= 0; i-- {
		scaled := scale(from, Sizes[i].Side)
		img := orient(scaled, orientation)
		var buf bytes.Buffer
		var err error
		if Sizes[i].JPEG {
			err = jpeg.Encode(&buf, flatten(img), &jpeg.Options{Quality: Quality})
		} else {
			from = scaled
			err = webp.Encode(&buf, img, webp.Options{Quality: Quality})
		}
		if err != nil {
			return nil, fmt.Errorf("encode %s: %w", Sizes[i].Name, err)
		}
		b := img.Bounds()
		variants[i] = Variant{Size: Sizes[i], Data: buf.Bytes(), Width: b.Dx(), Height: b.Dy()}
	}
	return variants, nil
}

// scale уменьшает картинку так, чтобы длинная сторона была не больше side.
// Поворот на 90 градусов меняет стороны местами, но длинная остаётся длинной,
// поэтому масштаб считается до поворота. Маленькая картинка не увеличивается.
func scale(src image.Image, side int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if max(w, h) <= side {
		return src
	}
	// Сначала усреднение в целое число раз, но не меньше side: остаётся
	// уменьшить меньше чем вдвое.
	if k := max(w, h) / side; k >= 2 && min(w, h) >= k {
		src = shrink(src, k)
		b = src.Bounds()
		w, h = b.Dx(), b.Dy()
		if max(w, h) == side {
			return src
		}
	}
	if w >= h {
		h = max(1, h*side/w)
		w = side
	} else {
		w = max(1, w*side/h)
		h = side
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	return dst
}
