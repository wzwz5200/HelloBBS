//go:build integration

package auth

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func registerUser(t *testing.T, svc *Service, username, email string) int64 {
	t.Helper()
	user, err := svc.Register(context.Background(), RegisterParams{
		Username: username, Email: email, Password: "Password123",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	return user.ID
}

func TestLoginRefreshLogout(t *testing.T) {
	svc := testService(t)
	uname := fmt.Sprintf("bob_%d", time.Now().UnixNano()%100000000)
	registerUser(t, svc, uname, uname+"@example.com")
	ctx := context.Background()

	access, refresh, err := svc.Login(ctx, LoginParams{UsernameOrEmail: uname, Password: "Password123"})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if access == "" || refresh == "" {
		t.Fatal("access/refresh 不应为空")
	}

	if _, _, err := svc.Login(ctx, LoginParams{UsernameOrEmail: uname, Password: "wrong"}); err == nil {
		t.Error("错误密码应登录失败")
	}

	access2, refresh2, err := svc.Refresh(ctx, refresh)
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	if access2 == "" || refresh2 == refresh {
		t.Error("刷新后应返回新令牌对")
	}
	if _, _, err := svc.Refresh(ctx, refresh); err == nil {
		t.Error("已轮换的旧 refresh 不应再可用")
	}

	if err := svc.Logout(ctx, refresh2); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
	if _, _, err := svc.Refresh(ctx, refresh2); err == nil {
		t.Error("退出后 refresh 不应再可用")
	}
}
