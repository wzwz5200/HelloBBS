//go:build integration

package points

import (
	"context"
	"os"
	"testing"

	"bbs/internal/redisx"
)

func TestCheckinTwice(t *testing.T) {
	db := testDB(t)
	svc := NewService(db)
	uid := createUser(t, db)
	first, err := svc.Checkin(context.Background(), uid)
	if err != nil {
		t.Fatalf("Checkin() error = %v", err)
	}
	if first.Streak != 1 || first.PointsAwarded < 1 {
		t.Errorf("首次签到 = %+v, want streak=1 points>=1", first)
	}
	if _, err := svc.Checkin(context.Background(), uid); err == nil {
		t.Fatal("当天重复签到应报错")
	}
}

func TestLeaderboardPoints(t *testing.T) {
	db := testDB(t)
	svc := NewService(db)
	uid := createUser(t, db)
	if err := svc.Award(context.Background(), uid, "thread_create", "thread", 1); err != nil {
		t.Fatal(err)
	}
	items, err := svc.LeaderboardPoints(context.Background(), "total", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) == 0 {
		t.Fatal("排行榜为空")
	}
}

func TestLeaderboardPointsUsesRedisCache(t *testing.T) {
	raddr := os.Getenv("TEST_REDIS_ADDR")
	if raddr == "" {
		t.Skip("未设置 TEST_REDIS_ADDR")
	}
	db := testDB(t)
	rdb := redisx.NewClient(raddr, "", 0)
	svc := NewService(db, rdb)
	uid := createUser(t, db)
	if err := svc.Award(context.Background(), uid, "thread_create", "thread", 1); err != nil {
		t.Fatal(err)
	}
	items, err := svc.LeaderboardPoints(context.Background(), "total", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) == 0 {
		t.Fatal("排行榜为空")
	}
	n, err := rdb.Exists(context.Background(), "bbs:lb:points:total").Result()
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("缓存 key 不存在: exists=%d", n)
	}
}
