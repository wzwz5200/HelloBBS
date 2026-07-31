//go:build integration

package auth

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestForgotAndResetPassword(t *testing.T) {
	svc := testService(t)
	uname := fmt.Sprintf("carol_%d", time.Now().UnixNano()%100000000)
	registerUser(t, svc, uname, uname+"@example.com")
	ctx := context.Background()

	if err := svc.ForgotPassword(ctx, uname+"@example.com"); err != nil {
		t.Fatalf("ForgotPassword() error = %v", err)
	}
	// 不存在的邮箱不报错(防止枚举)
	if err := svc.ForgotPassword(ctx, "nobody@example.com"); err != nil {
		t.Fatalf("ForgotPassword(unknown) error = %v", err)
	}

	keys, err := svc.rdb.Keys(ctx, resetPasswordKey+"*").Result()
	if err != nil || len(keys) == 0 {
		t.Fatalf("未找到重置 token 键: keys=%v err=%v", keys, err)
	}
	token := keys[0][len(resetPasswordKey):]

	if err := svc.ResetPassword(ctx, token, "NewPassword456"); err != nil {
		t.Fatalf("ResetPassword() error = %v", err)
	}
	if err := svc.ResetPassword(ctx, token, "NewPassword456"); err == nil {
		t.Error("已使用的 token 不应再可用")
	}
	if _, _, err := svc.Login(ctx, LoginParams{UsernameOrEmail: uname, Password: "NewPassword456"}); err != nil {
		t.Fatalf("新密码登录失败: %v", err)
	}
}
