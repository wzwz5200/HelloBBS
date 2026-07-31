//go:build integration

package auth

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/redisx"
)

func testService(t *testing.T) *Service {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	raddr := os.Getenv("TEST_REDIS_ADDR")
	if dsn == "" || raddr == "" {
		t.Skip("未设置 TEST_DATABASE_URL / TEST_REDIS_ADDR")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatalf("Open db error = %v", err)
	}
	rdb := redisx.NewClient(raddr, "", 0)
	cfg := &config.Config{
		JWTSecret:                 "test-secret",
		AppBaseURL:                "http://localhost:8080",
		AccessTokenTTL:            tokenTTL15m,
		RefreshTokenTTL:           tokenTTL30d,
		EmailVerificationRequired: true,
	}
	return NewService(db, rdb, cfg, nil)
}

func TestRegisterAndVerifyEmail(t *testing.T) {
	svc := testService(t)
	ctx := context.Background()
	// 清理历史残留的验证 token,避免干扰
	if ks, err := svc.rdb.Keys(ctx, verifyEmailKey+"*").Result(); err == nil && len(ks) > 0 {
		_ = svc.rdb.Del(ctx, ks...).Err()
	}
	uname := fmt.Sprintf("alice_%d", time.Now().UnixNano()%100000000)
	user, err := svc.Register(ctx, RegisterParams{
		Username: uname,
		Email:    uname + "@example.com",
		Password: "Password123",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if user.ID == 0 || user.Role != "user" || user.Status != "normal" {
		t.Errorf("注册结果异常: %+v", user)
	}
	if _, err := svc.Register(ctx, RegisterParams{Username: uname, Email: "x@example.com", Password: "Password123"}); err == nil {
		t.Error("重复用户名应报错")
	}
	if _, err := svc.Register(ctx, RegisterParams{Username: "other", Email: uname + "@example.com", Password: "Password123"}); err == nil {
		t.Error("重复邮箱应报错")
	}

	keys, err := svc.rdb.Keys(ctx, verifyEmailKey+"*").Result()
	if err != nil {
		t.Fatalf("查询验证 token 键失败: %v", err)
	}
	var token string
	for _, k := range keys {
		if v, err := svc.rdb.Get(ctx, k).Int64(); err == nil && v == user.ID {
			token = k[len(verifyEmailKey):]
			break
		}
	}
	if token == "" {
		t.Fatalf("未找到当前用户的验证 token: keys=%v", keys)
	}
	if err := svc.VerifyEmail(ctx, token); err != nil {
		t.Fatalf("VerifyEmail() error = %v", err)
	}
	u2, err := svc.repo.FindUserByUsername(uname)
	if err != nil {
		t.Fatalf("FindUserByUsername() error = %v", err)
	}
	if u2.EmailVerifiedAt == nil {
		t.Error("邮箱应标记为已验证")
	}
}
