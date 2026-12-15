package images

import (
	"bytes"
	"image"

	"github.com/gen2brain/webp"
)

// decodeWebP читает WebP в NRGBA. Библиотека отдаёт YUV, как его хранит
// libwebp: яркость 16-235, цвет 16-240 (BT.601). image.YCbCr в Go считает
// диапазон полным 0-255, поэтому без перевода белый стал бы серым (235).
func decodeWebP(data []byte) (image.Image, error) {
	img, err := webp.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	switch m := img.(type) {
	case *image.NYCbCrA:
		return limitedToNRGBA(&m.YCbCr, m.A, m.AStride), nil
	case *image.YCbCr:
		return limitedToNRGBA(m, nil, 0), nil
	}
	return img, nil
}

func limitedToNRGBA(m *image.YCbCr, alpha []byte, aStride int) *image.NRGBA {
	b := m.Rect
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			yi, ci := m.YOffset(x, y), m.COffset(x, y)
			c := float64(m.Y[yi]) - 16
			d := float64(m.Cb[ci]) - 128
			e := float64(m.Cr[ci]) - 128
			i := dst.PixOffset(x-b.Min.X, y-b.Min.Y)
			dst.Pix[i+0] = clip(1.164383*c + 1.596027*e)
			dst.Pix[i+1] = clip(1.164383*c - 0.391762*d - 0.812968*e)
			dst.Pix[i+2] = clip(1.164383*c + 2.017232*d)
			dst.Pix[i+3] = 255
			if alpha != nil {
				dst.Pix[i+3] = alpha[(y-b.Min.Y)*aStride+(x-b.Min.X)]
			}
		}
	}
	return dst
}

func clip(v float64) uint8 {
	switch {
	case v <= 0:
		return 0
	case v >= 255:
		return 255
	}
	return uint8(v + 0.5)
}
