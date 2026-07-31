package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math/big"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/redis/go-redis/v9"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	"bbs/internal/response"
)

const (
	captchaTTL       = 5 * time.Minute
	captchaKeyPrefix = "auth:captcha:"
	captchaChars     = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

func GenerateCaptchaImage() (string, []byte, error) {
	code := make([]byte, 4)
	max := big.NewInt(int64(len(captchaChars)))
	for i := range code {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", nil, err
		}
		code[i] = captchaChars[n.Int64()]
	}
	img := image.NewRGBA(image.Rect(0, 0, 120, 40))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{R: 245, G: 248, B: 252, A: 255}}, image.Point{}, draw.Src)
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(color.RGBA{R: 30, G: 41, B: 59, A: 255}),
		Face: basicfont.Face7x13,
	}
	for i, ch := range code {
		d.Dot = fixed.P(20+i*24, 22)
		d.DrawString(string(ch))
	}
	for i := 0; i < 60; i++ {
		x := i * 2
		y := (i * 7) % 40
		img.Set(x, y, color.RGBA{R: 148, G: 163, B: 184, A: 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", nil, err
	}
	return string(code), buf.Bytes(), nil
}

func StoreCaptcha(rdb *redis.Client, id, code string) error {
	return rdb.Set(context.Background(), captchaKeyPrefix+id, strings.ToLower(code), captchaTTL).Err()
}

func VerifyCaptcha(rdb *redis.Client, id, code string) bool {
	key := captchaKeyPrefix + id
	val, err := rdb.Get(context.Background(), key).Result()
	if err != nil {
		return false
	}
	_ = rdb.Del(context.Background(), key).Err()
	return strings.EqualFold(val, strings.TrimSpace(code))
}

func CaptchaResponse(c fiber.Ctx, rdb *redis.Client) error {
	code, pngBytes, err := GenerateCaptchaImage()
	if err != nil {
		return response.WriteError(c, response.NewError("captcha_error", "验证码生成失败", 500))
	}
	id, err := randomToken()
	if err != nil {
		return response.WriteError(c, response.NewError("captcha_error", "验证码生成失败", 500))
	}
	if err := StoreCaptcha(rdb, id, code); err != nil {
		return response.WriteError(c, response.NewError("captcha_error", "验证码生成失败", 500))
	}
	return response.OK(c, map[string]string{
		"captcha_id": id,
		"image":      base64.StdEncoding.EncodeToString(pngBytes),
	})
}
