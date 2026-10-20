package service

import (
	"bytes"
	"image"
	"image/color"
	"image/png"

	"github.com/rwcarlsen/goexif/exif"
)

// Browser ImageBitmap/Canvas applies EXIF orientation before emitting source PNG
// and mask. Match that coordinate space without copying the decoded source.
type imageOperationOrientedImage struct {
	image.Image
	orientation uint16
}

func (p imageOperationOrientedImage) Bounds() image.Rectangle {
	b := p.Image.Bounds()
	if p.orientation >= 5 && p.orientation <= 8 {
		return image.Rect(0, 0, b.Dy(), b.Dx())
	}
	return image.Rect(0, 0, b.Dx(), b.Dy())
}
func (p imageOperationOrientedImage) At(x, y int) color.Color {
	b := p.Image.Bounds()
	w, h := b.Dx(), b.Dy()
	switch p.orientation {
	case 2:
		x = w - 1 - x
	case 3:
		x, y = w-1-x, h-1-y
	case 4:
		y = h - 1 - y
	case 5:
		x, y = y, x
	case 6:
		x, y = y, h-1-x
	case 7:
		x, y = w-1-y, h-1-x
	case 8:
		x, y = w-1-y, x
	}
	return p.Image.At(x+b.Min.X, y+b.Min.Y)
}
func imageOperationEXIFOrientation(raw []byte) uint16 {
	metadata, err := exif.Decode(bytes.NewReader(raw))
	if err != nil {
		return 1
	}
	tag, err := metadata.Get(exif.Orientation)
	if err != nil {
		return 1
	}
	orientation, err := tag.Int(0)
	if err != nil || orientation < 1 || orientation > 8 {
		return 1
	}
	return uint16(orientation)
}
func imageOperationNativeMask(decoded image.Image) ([]byte, error) {
	bounds := decoded.Bounds()
	mask := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	for y := range bounds.Dy() {
		for x := range bounds.Dx() {
			r, g, b, a := decoded.At(x+bounds.Min.X, y+bounds.Min.Y).RGBA()
			alpha := uint8(255)
			if a > 0 && (r+g+b)/3 > 32767 {
				alpha = 0
			}
			mask.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: alpha})
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, mask); err != nil {
		return nil, err
	}
	return encoded.Bytes(), nil
}
