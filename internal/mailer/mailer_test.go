package mailer

import (
	"io"
	"log/slog"
	"strings"
	"testing"

	"bbs/internal/config"
)

func TestNewReturnsNoopWithoutSMTP(t *testing.T) {
	m := New(&config.Config{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := m.Send("a@example.com", "测试", "<p>hi</p>"); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
}

func TestVerifyEmailHTML(t *testing.T) {
	html := VerifyEmailHTML("http://localhost:8080", "tok123")
	if !strings.Contains(html, "tok123") || !strings.Contains(html, "http://localhost:8080") {
		t.Errorf("验证邮件链接缺失 token 或 baseURL: %s", html)
	}
}

func TestResetPasswordHTML(t *testing.T) {
	html := ResetPasswordHTML("http://localhost:8080", "tok456")
	if !strings.Contains(html, "tok456") {
		t.Errorf("重置邮件链接缺失 token: %s", html)
	}
}
