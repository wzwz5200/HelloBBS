//go:build integration

package auth

import (
	"bytes"
	"context"
	"testing"
)

func TestGenerateCaptchaImage(t *testing.T) {
	code, png, err := GenerateCaptchaImage()
	if err != nil {
		t.Fatalf("GenerateCaptchaImage() error = %v", err)
	}
	if len(code) != 4 {
		t.Errorf("code 长度 = %d, want 4", len(code))
	}
	if len(png) < 8 || !bytes.Equal(png[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		t.Error("输出不是合法 PNG")
	}
}

func TestCaptchaStoreAndVerify(t *testing.T) {
	svc := testService(t)
	ctx := context.Background()
	id := "test-captcha-1"
	if err := StoreCaptcha(svc.rdb, id, "Ab3k"); err != nil {
		t.Fatalf("StoreCaptcha() error = %v", err)
	}
	if !VerifyCaptcha(svc.rdb, id, "ab3k") {
		t.Error("大小写不敏感验证应通过")
	}
	if VerifyCaptcha(svc.rdb, id, "ab3k") {
		t.Error("验证码应一次性使用")
	}
	if VerifyCaptcha(svc.rdb, "test-captcha-2", "ab3k") {
		t.Error("不存在的验证码应失败")
	}
	_ = ctx
}
