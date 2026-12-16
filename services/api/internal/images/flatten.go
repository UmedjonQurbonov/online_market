package images

import (
	"image"
	"image/color"

	"golang.org/x/image/draw"
)

// flatten кладёт картинку с прозрачностью на сплошной фон: в JPEG прозрачности
// нет. Фон белый, а под светлым рисунком, например белым логотипом, тёмный.
func flatten(src image.Image) image.Image {
	if o, ok := src.(interface{ Opaque() bool }); ok && o.Opaque() {
		return src
	}
	b := src.Bounds()
	var light, weight uint64
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			// Цвета уже умножены на прозрачность, поэтому она и есть вес точки.
			r, g, bl, a := src.At(x, y).RGBA()
			light += uint64(299*r+587*g+114*bl) / 1000
			weight += uint64(a)
		}
	}
	background := color.Color(color.White)
	if light*10 > weight*8 {
		background = color.NRGBA{R: 0x14, G: 0x17, B: 0x1A, A: 0xFF}
	}
	dst := image.NewRGBA(b)
	draw.Draw(dst, b, image.NewUniform(background), image.Point{}, draw.Src)
	draw.Draw(dst, b, src, b.Min, draw.Over)
	return dst
}
