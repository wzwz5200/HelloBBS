//go:build integration

package resource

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

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func createResourceUser(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	ts := time.Now().UnixNano() % 100000000
	u := &model.User{
		Username: fmt.Sprintf("res%d", ts), Email: fmt.Sprintf("res%d@example.com", ts),
		PasswordHash: "x", Role: "user", Status: "normal",
	}
	if err := db.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func TestUnlockDeductsOnce(t *testing.T) {
	db := testDB(t)
	pointsSvc := points.NewService(db)
	svc := NewService(db, pointsSvc)
	author := createResourceUser(t, db)
	buyer := createResourceUser(t, db)
	thread := &model.Thread{
		BoardID: 1, AuthorID: author, Title: "付费资源帖", Content: "正文",
		Status: "normal", ThreadType: "normal",
	}
	if err := db.Create(thread).Error; err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveTx(db, thread.ID, &ResourceInput{
		Type: "text", Price: 10, TextContent: "secret",
	}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		if err := pointsSvc.Award(context.Background(), buyer, "thread_create", "thread", int64(i+1)); err != nil {
			t.Fatal(err)
		}
	}
	dto, err := svc.Unlock(context.Background(), thread.ID, buyer)
	if err != nil {
		t.Fatalf("Unlock() error = %v", err)
	}
	if dto.Locked || dto.TextContent != "secret" {
		t.Errorf("解锁后 DTO = %+v, want unlocked", dto)
	}
	beforeP, err := pointsSvc.Profile(context.Background(), buyer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Unlock(context.Background(), thread.ID, buyer); err != nil {
		t.Fatal(err)
	}
	afterP, err := pointsSvc.Profile(context.Background(), buyer)
	if err != nil {
		t.Fatal(err)
	}
	if beforeP.Balance != afterP.Balance {
		t.Errorf("重复解锁不应扣分: %d -> %d", beforeP.Balance, afterP.Balance)
	}
}
