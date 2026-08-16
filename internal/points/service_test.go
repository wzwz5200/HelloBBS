//go:build integration

package points

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

	"bbs/internal/database"
	"bbs/internal/model"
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

func createUser(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	ts := time.Now().UnixNano() % 100000000
	u := &model.User{
		Username: fmt.Sprintf("pts%d", ts),
		Email:    fmt.Sprintf("pts%d@example.com", ts),
		PasswordHash: "x", Role: "user", Status: "normal",
	}
	if err := db.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func TestAwardAndProfile(t *testing.T) {
	db := testDB(t)
	svc := NewService(db)
	uid := createUser(t, db)
	if err := db.Transaction(func(tx *gorm.DB) error {
		return svc.AwardTx(tx, uid, "thread_create", "thread", 1)
	}); err != nil {
		t.Fatalf("AwardTx() error = %v", err)
	}
	p, err := svc.Profile(context.Background(), uid)
	if err != nil {
		t.Fatal(err)
	}
	if p.Balance != 5 || p.TotalEarned != 5 || p.Level != 1 {
		t.Errorf("Profile = %+v, want balance=5 total=5 level=1", p)
	}
}

func TestDeductInsufficient(t *testing.T) {
	db := testDB(t)
	svc := NewService(db)
	uid := createUser(t, db)
	err := db.Transaction(func(tx *gorm.DB) error {
		return svc.DeductTx(tx, uid, 10, "thread", 1)
	})
	if err == nil {
		t.Fatal("余额不足应报错")
	}
}
