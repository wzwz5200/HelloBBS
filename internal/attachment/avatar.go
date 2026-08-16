package attachment

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"io"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

func init() {
	image.RegisterFormat("webp", "RIFF????WEBP", webp.Decode, webp.DecodeConfig)
}

type CropBox struct{ X, Y, W, H int }

func CropAndResizeAvatar(r io.Reader, box *CropBox) ([]byte, error) {
	img, _, err := image.Decode(r)
	if err != nil {
		return nil, errors.New("头像图片解码失败")
	}
	b := img.Bounds()
	if box == nil {
		side := b.Dx()
		if b.Dy() < side {
			side = b.Dy()
		}
		if side < 16 {
			return nil, errors.New("头像图片尺寸过小")
		}
		box = &CropBox{X: (b.Dx() - side) / 2, Y: (b.Dy() - side) / 2, W: side, H: side}
	}
	if box.W != box.H || box.W < 16 {
		return nil, errors.New("裁剪框必须为正方形且边长不小于 16")
	}
	rect := image.Rect(box.X, box.Y, box.X+box.W, box.Y+box.H)
	if !rect.In(b) {
		return nil, errors.New("裁剪框超出图片范围")
	}
	cropped := image.NewRGBA(rect)
	draw.Draw(cropped, cropped.Bounds(), img, rect.Min, draw.Src)
	dst := image.NewRGBA(image.Rect(0, 0, 256, 256))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), cropped, cropped.Bounds(), xdraw.Over, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: 88}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
