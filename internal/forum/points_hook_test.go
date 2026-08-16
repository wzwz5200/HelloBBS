//go:build integration

package forum

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

	"bbs/internal/database"
	"bbs/internal/model"
	"bbs/internal/points"
)

func TestThreadCreateAwardsPoints(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	pointsSvc := points.NewService(db)
	if err := pointsSvc.UpdateRule(context.Background(), "thread_create", 5, true); err != nil {
		t.Fatal(err)
	}
	svc := NewService(NewRepo(db), pointsSvc)
	uid := createPointsUser(t, db)
	thread, err := svc.CreateThread(context.Background(), CreateThreadParams{
		BoardSlug: "general", AuthorID: uid, Title: "积分测试", Content: "正文",
	})
	if err != nil {
		t.Fatalf("CreateThread() error = %v", err)
	}
	var u model.User
	if err := db.First(&u, uid).Error; err != nil {
		t.Fatal(err)
	}
	if u.PointsBalance != 5 || u.TotalEarned != 5 {
		t.Errorf("Points = %d/%d, want 5/5", u.PointsBalance, u.TotalEarned)
	}
	if thread.Author.ID == 0 {
		t.Error("ThreadDTO.Author 应为非空结构")
	}
}

func createPointsUser(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	ts := time.Now().UnixNano() % 100000000
	u := &model.User{
		Username: fmt.Sprintf("hook%d", ts), Email: fmt.Sprintf("hook%d@example.com", ts),
		PasswordHash: "x", Role: "user", Status: "normal",
	}
	if err := db.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	return u.ID
}
