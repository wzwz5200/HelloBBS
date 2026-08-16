//go:build integration

package user

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/points"
)

func TestPublicProfile(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(db, &config.Config{UploadDir: t.TempDir()})
	uname := fmt.Sprintf("pub_%d", time.Now().UnixNano()%100000000)
	uid, err := svc.CreateTestUser(uname)
	if err != nil {
		t.Fatal(err)
	}
	bio := "公开签名"
	if _, err := svc.UpdateProfile(context.Background(), uid, UpdateProfileParams{Bio: &bio}); err != nil {
		t.Fatal(err)
	}

	profile, err := svc.GetPublicProfile(context.Background(), uid)
	if err != nil {
		t.Fatalf("GetPublicProfile() error = %v", err)
	}
	if profile.ID != uid || profile.Username != uname || profile.Bio != "公开签名" {
		t.Errorf("公开资料异常: %+v", profile)
	}
	raw, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["email"]; ok {
		t.Error("公开资料不应暴露邮箱字段")
	}
}

func TestPublicProfileNotFound(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(db, &config.Config{UploadDir: t.TempDir()})
	if _, err := svc.GetPublicProfile(context.Background(), 999999999); err == nil {
		t.Error("不存在的用户应返回错误")
	}
}

func TestPublicProfileIncludesPoints(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	pointsSvc := points.NewService(db)
	svc := NewService(db, &config.Config{UploadDir: t.TempDir()}, pointsSvc)
	uname := fmt.Sprintf("lv_%d", time.Now().UnixNano()%100000000)
	uid, err := svc.CreateTestUser(uname)
	if err != nil {
		t.Fatal(err)
	}
	if err := pointsSvc.UpdateRule(context.Background(), "thread_create", 5, true); err != nil {
		t.Fatal(err)
	}
	if err := pointsSvc.Award(context.Background(), uid, "thread_create", "thread", 1); err != nil {
		t.Fatal(err)
	}
	profile, err := svc.GetPublicProfile(context.Background(), uid)
	if err != nil {
		t.Fatal(err)
	}
	if profile.PointsBalance != 5 || profile.TotalEarned != 5 {
		t.Errorf("Points = %d/%d, want 5/5", profile.PointsBalance, profile.TotalEarned)
	}
	if profile.Level != 1 || profile.LevelTitle != "新手" {
		t.Errorf("Level = %d/%s, want 1/新手", profile.Level, profile.LevelTitle)
	}
}
