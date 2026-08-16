//go:build integration

package poll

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

func createPollUser(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	ts := time.Now().UnixNano() % 100000000
	u := &model.User{
		Username: fmt.Sprintf("pl%d", ts), Email: fmt.Sprintf("pl%d@example.com", ts),
		PasswordHash: "x", Role: "user", Status: "normal",
	}
	if err := db.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func TestVoteOnce(t *testing.T) {
	db := testDB(t)
	svc := NewService(db)
	uid := createPollUser(t, db)
	thread := &model.Thread{
		BoardID: 1, AuthorID: uid, Title: "投票测试", Content: "正文",
		Status: "normal", ThreadType: "poll",
	}
	if err := db.Create(thread).Error; err != nil {
		t.Fatal(err)
	}
	var pollID, opt1, opt2 int64
	if err := db.Transaction(func(tx *gorm.DB) error {
		p := &model.Poll{ThreadID: thread.ID, Status: "open"}
		if err := tx.Create(p).Error; err != nil {
			return err
		}
		pollID = p.ID
		o1 := &model.PollOption{PollID: p.ID, Content: "A", SortOrder: 0}
		o2 := &model.PollOption{PollID: p.ID, Content: "B", SortOrder: 1}
		if err := tx.Create(o1).Error; err != nil {
			return err
		}
		if err := tx.Create(o2).Error; err != nil {
			return err
		}
		opt1, opt2 = o1.ID, o2.ID
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Vote(context.Background(), pollID, uid, opt1); err != nil {
		t.Fatalf("Vote() error = %v", err)
	}
	if _, err := svc.Vote(context.Background(), pollID, uid, opt2); err == nil {
		t.Fatal("重复投票应报错")
	}
}

func TestReopenPoll(t *testing.T) {
	db := testDB(t)
	svc := NewService(db)
	uid := createPollUser(t, db)
	thread := &model.Thread{
		BoardID: 1, AuthorID: uid, Title: "重开投票", Content: "正文",
		Status: "normal", ThreadType: "poll",
	}
	if err := db.Create(thread).Error; err != nil {
		t.Fatal(err)
	}
	p, err := svc.repo.CreateTx(db, thread.ID, []string{"A", "B"})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Close(context.Background(), p.ID, uid, "admin"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Reopen(context.Background(), p.ID, uid, "admin"); err != nil {
		t.Fatalf("Reopen() error = %v", err)
	}
	dto, err := svc.Results(context.Background(), p.ID, uid)
	if err != nil {
		t.Fatal(err)
	}
	if dto.Status != "open" {
		t.Errorf("重开后 status = %s, want open", dto.Status)
	}
}
