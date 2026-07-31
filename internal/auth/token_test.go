package auth

import (
	"testing"
	"time"
)

func TestAccessTokenRoundTrip(t *testing.T) {
	token, err := GenerateAccessToken(42, "user", "secret", 15*time.Minute)
	if err != nil {
		t.Fatalf("GenerateAccessToken() error = %v", err)
	}
	claims, err := ParseAccessToken(token, "secret")
	if err != nil {
		t.Fatalf("ParseAccessToken() error = %v", err)
	}
	if claims.UserID != 42 {
		t.Errorf("UserID = %d, want 42", claims.UserID)
	}
	if claims.Role != "user" {
		t.Errorf("Role = %q, want user", claims.Role)
	}
}

func TestAccessTokenWrongSecret(t *testing.T) {
	token, _ := GenerateAccessToken(1, "user", "secret-a", time.Minute)
	if _, err := ParseAccessToken(token, "secret-b"); err == nil {
		t.Error("错误密钥应解析失败")
	}
}

func TestAccessTokenExpired(t *testing.T) {
	token, _ := GenerateAccessToken(1, "user", "secret", -time.Minute)
	if _, err := ParseAccessToken(token, "secret"); err == nil {
		t.Error("过期令牌应解析失败")
	}
}
