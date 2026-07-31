package auth

import "testing"

func TestHashAndVerify(t *testing.T) {
	hash, err := HashPassword("P@ssw0rd123")
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	if hash == "P@ssw0rd123" {
		t.Fatal("哈希不应等于明文")
	}
	ok, err := VerifyPassword(hash, "P@ssw0rd123")
	if err != nil {
		t.Fatalf("VerifyPassword() error = %v", err)
	}
	if !ok {
		t.Error("正确密码应验证通过")
	}
	ok, _ = VerifyPassword(hash, "wrong-password")
	if ok {
		t.Error("错误密码不应验证通过")
	}
}

func TestVerifyRejectsMalformed(t *testing.T) {
	if _, err := VerifyPassword("not-a-hash", "x"); err == nil {
		t.Error("畸形哈希应返回错误")
	}
}

func TestHashIsUnique(t *testing.T) {
	h1, _ := HashPassword("same-password")
	h2, _ := HashPassword("same-password")
	if h1 == h2 {
		t.Error("同一密码两次哈希不应相同(盐随机)")
	}
}
