package images

import (
	"image"
	"image/color"
)

// shrink уменьшает картинку в k раз по каждой стороне, усредняя квадраты k×k.
// Так CatmullRom работает уже с меньшей картинкой: его временный буфер растёт
// с высотой исходника, у снимка 12 Мп это сотни мегабайт.
func shrink(src image.Image, k int) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx()/k, b.Dy()/k
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	pixel := premultiplied(src)
	sums := make([][4]uint64, w)
	n := uint64(k * k)
	for y := range h {
		clear(sums)
		for sy := b.Min.Y + y*k; sy < b.Min.Y+(y+1)*k; sy++ {
			for x := range w {
				s := &sums[x]
				for sx := b.Min.X + x*k; sx < b.Min.X+(x+1)*k; sx++ {
					r, g, bl, a := pixel(sx, sy)
					s[0] += uint64(r)
					s[1] += uint64(g)
					s[2] += uint64(bl)
					s[3] += uint64(a)
				}
			}
		}
		for x := range w {
			s := sums[x]
			a := s[3] / n
			if a == 0 {
				continue // прозрачная точка: в Pix уже нули
			}
			// Обратно из умноженных на прозрачность значений в обычные.
			i := dst.PixOffset(x, y)
			dst.Pix[i+0] = uint8(s[0] / n * 0xFFFF / a >> 8)
			dst.Pix[i+1] = uint8(s[1] / n * 0xFFFF / a >> 8)
			dst.Pix[i+2] = uint8(s[2] / n * 0xFFFF / a >> 8)
			dst.Pix[i+3] = uint8(a >> 8)
		}
	}
	return dst
}

// premultiplied возвращает чтение точки в 16 бит с умножением на прозрачность.
// Для типов, которые дают JPEG, PNG и WebP чаще всего, - без вызова At.
func premultiplied(src image.Image) func(x, y int) (r, g, b, a uint32) {
	switch s := src.(type) {
	case *image.YCbCr:
		return func(x, y int) (uint32, uint32, uint32, uint32) {
			yi, ci := s.YOffset(x, y), s.COffset(x, y)
			r, g, b := color.YCbCrToRGB(s.Y[yi], s.Cb[ci], s.Cr[ci])
			return uint32(r) * 0x101, uint32(g) * 0x101, uint32(b) * 0x101, 0xFFFF
		}
	case *image.NRGBA:
		return func(x, y int) (uint32, uint32, uint32, uint32) {
			p := s.Pix[s.PixOffset(x, y):][:4]
			a := uint32(p[3]) * 0x101
			return uint32(p[0]) * a / 0xFF, uint32(p[1]) * a / 0xFF, uint32(p[2]) * a / 0xFF, a
		}
	case *image.RGBA:
		return func(x, y int) (uint32, uint32, uint32, uint32) {
			p := s.Pix[s.PixOffset(x, y):][:4]
			return uint32(p[0]) * 0x101, uint32(p[1]) * 0x101, uint32(p[2]) * 0x101, uint32(p[3]) * 0x101
		}
	}
	return func(x, y int) (uint32, uint32, uint32, uint32) { return src.At(x, y).RGBA() }
}
