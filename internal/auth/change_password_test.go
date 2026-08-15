//go:build integration

package auth

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestChangePassword(t *testing.T) {
	svc := testService(t)
	ctx := context.Background()
	uname := fmt.Sprintf("pwd_%d", time.Now().UnixNano()%100000000)
	uid := registerUser(t, svc, uname, uname+"@example.com")

	if _, _, err := svc.Login(ctx, LoginParams{UsernameOrEmail: uname, Password: "Password123"}); err != nil {
		t.Fatalf("初始登录失败: %v", err)
	}
	if err := svc.ChangePassword(ctx, uid, "wrong-old", "NewPassword123"); err == nil {
		t.Fatal("原密码错误时应拒绝修改")
	}
	if err := svc.ChangePassword(ctx, uid, "Password123", "NewPassword123"); err != nil {
		t.Fatalf("ChangePassword() error = %v", err)
	}
	if _, _, err := svc.Login(ctx, LoginParams{UsernameOrEmail: uname, Password: "Password123"}); err == nil {
		t.Error("旧密码不应再能登录")
	}
	if _, _, err := svc.Login(ctx, LoginParams{UsernameOrEmail: uname, Password: "NewPassword123"}); err != nil {
		t.Errorf("新密码应能登录: %v", err)
	}
}

func TestChangePasswordRevokesRefreshTokens(t *testing.T) {
	svc := testService(t)
	ctx := context.Background()
	uname := fmt.Sprintf("pwdrt_%d", time.Now().UnixNano()%100000000)
	uid := registerUser(t, svc, uname, uname+"@example.com")

	_, refresh, err := svc.Login(ctx, LoginParams{UsernameOrEmail: uname, Password: "Password123"})
	if err != nil {
		t.Fatalf("登录失败: %v", err)
	}
	if err := svc.ChangePassword(ctx, uid, "Password123", "NewPassword123"); err != nil {
		t.Fatalf("ChangePassword() error = %v", err)
	}
	if _, _, err := svc.Refresh(ctx, refresh); err == nil {
		t.Error("修改密码后旧 refresh token 应被撤销")
	}
}

func TestResendVerification(t *testing.T) {
	svc := testService(t)
	ctx := context.Background()
	if ks, err := svc.rdb.Keys(ctx, verifyEmailKey+"*").Result(); err == nil && len(ks) > 0 {
		_ = svc.rdb.Del(ctx, ks...).Err()
	}
	uname := fmt.Sprintf("resend_%d", time.Now().UnixNano()%100000000)
	user, err := svc.Register(ctx, RegisterParams{
		Username: uname, Email: uname + "@example.com", Password: "Password123",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if err := svc.ResendVerification(ctx, uname+"@example.com"); err != nil {
		t.Fatalf("ResendVerification() error = %v", err)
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
		t.Fatal("重发后应存在可用验证 token")
	}
	if err := svc.VerifyEmail(ctx, token); err != nil {
		t.Errorf("重发 token 应能完成验证: %v", err)
	}
}

func TestResendVerificationUnknownEmail(t *testing.T) {
	svc := testService(t)
	if err := svc.ResendVerification(context.Background(), "nobody@example.com"); err != nil {
		t.Errorf("未知邮箱应静默成功(防枚举),got %v", err)
	}
}
