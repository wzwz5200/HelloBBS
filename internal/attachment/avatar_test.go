package attachment

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func TestCropAndResizeAvatar(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 64; x++ {
			src.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 0, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, nil); err != nil {
		t.Fatal(err)
	}
	out, err := CropAndResizeAvatar(&buf, nil)
	if err != nil {
		t.Fatalf("CropAndResizeAvatar() error = %v", err)
	}
	img, _, err := image.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
		t.Errorf("输出尺寸 = %dx%d, want 256x256", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestCropBoxValidation(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 100, 100))
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, src, nil)
	if _, err := CropAndResizeAvatar(&buf, &CropBox{X: 0, Y: 0, W: 10, H: 20}); err == nil {
		t.Error("非正方形裁剪框应报错")
	}
}
