//go:build integration

package database

import (
	"os"
	"testing"
)

func TestMigrateUp(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	if err := Migrate(dsn, true); err != nil {
		t.Fatalf("Migrate(up) error = %v", err)
	}
	db, err := Open(dsn)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	var n int64
	if err := db.Raw(
		"SELECT count(*) FROM information_schema.tables WHERE table_name IN ('users', 'refresh_tokens', 'boards', 'threads', 'posts', 'likes', 'favorites', 'notifications', 'messages', 'follows', 'reports', 'moderation_logs', 'sensitive_words', 'attachments', 'point_rules', 'levels', 'point_transactions', 'checkins', 'thread_resources', 'attachment_purchases', 'polls', 'poll_options', 'poll_votes')",
	).Scan(&n).Error; err != nil {
		t.Fatalf("查询表失败: %v", err)
	}
	if n != 23 {
		t.Errorf("核心表数量 = %d, want 23", n)
	}
	var seedCount int64
	if err := db.Raw("SELECT count(*) FROM boards").Scan(&seedCount).Error; err != nil {
		t.Fatalf("查询版块失败: %v", err)
	}
	if seedCount < 4 {
		t.Errorf("版块数量 = %d, want >= 4(初始 seed)", seedCount)
	}
	var idxCount int64
	if err := db.Raw(`SELECT count(*) FROM pg_indexes WHERE indexname IN ('idx_threads_title_trgm', 'idx_threads_content_trgm')`).Scan(&idxCount).Error; err != nil {
		t.Fatalf("查询索引失败: %v", err)
	}
	if idxCount != 2 {
		t.Errorf("搜索索引数量 = %d, want 2", idxCount)
	}
}
