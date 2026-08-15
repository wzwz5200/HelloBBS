//go:build integration

package user

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"bbs/internal/config"
	"bbs/internal/database"
)

func TestUpdateUsername(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(db, &config.Config{UploadDir: t.TempDir()})
	ctx := context.Background()
	uname := fmt.Sprintf("rename_%d", time.Now().UnixNano()%100000000)
	uid, err := svc.CreateTestUser(uname)
	if err != nil {
		t.Fatal(err)
	}
	newName := uname + "_new"
	if _, err := svc.UpdateProfile(ctx, uid, UpdateProfileParams{Username: &newName}); err != nil {
		t.Fatalf("UpdateProfile(username) error = %v", err)
	}
	u, err := svc.GetProfile(ctx, uid)
	if err != nil {
		t.Fatal(err)
	}
	if u.Username != newName {
		t.Errorf("用户名 = %q, want %q", u.Username, newName)
	}
}

func TestUpdateUsernameInvalid(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(db, &config.Config{UploadDir: t.TempDir()})
	ctx := context.Background()
	uname := fmt.Sprintf("renamebad_%d", time.Now().UnixNano()%100000000)
	uid, err := svc.CreateTestUser(uname)
	if err != nil {
		t.Fatal(err)
	}
	bad := "_" + uname[:5]
	if _, err := svc.UpdateProfile(ctx, uid, UpdateProfileParams{Username: &bad}); err == nil {
		t.Error("以下划线开头的用户名应被拒绝")
	}
	short := "ab"
	if _, err := svc.UpdateProfile(ctx, uid, UpdateProfileParams{Username: &short}); err == nil {
		t.Error("过短用户名应被拒绝")
	}
}

func TestUpdateUsernameConflict(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(db, &config.Config{UploadDir: t.TempDir()})
	ctx := context.Background()
	unameA := fmt.Sprintf("renamea_%d", time.Now().UnixNano()%100000000)
	unameB := fmt.Sprintf("renameb_%d", time.Now().UnixNano()%100000000)
	uidA, err := svc.CreateTestUser(unameA)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateTestUser(unameB); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateProfile(ctx, uidA, UpdateProfileParams{Username: &unameB}); err == nil {
		t.Error("占用他人用户名应返回错误")
	}
}
