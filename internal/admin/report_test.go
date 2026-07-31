//go:build integration

package admin

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

	"bbs/internal/auth"
	"bbs/internal/database"
	"bbs/internal/model"
)

func createUser(t *testing.T, db *gorm.DB, username, role string) int64 {
	t.Helper()
	hash, _ := auth.HashPassword("Password123")
	u := &model.User{Username: username, Email: username + "@example.com", PasswordHash: hash, Role: role, Status: "normal"}
	if err := db.Create(u).Error; err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	return u.ID
}

func TestReportFlow(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	gdb, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(NewRepo(gdb))
	ctx := context.Background()
	reporter := createUser(t, gdb, fmt.Sprintf("rpt_%d", time.Now().UnixNano()%100000000), "user")
	adminID := createUser(t, gdb, fmt.Sprintf("adm_%d", time.Now().UnixNano()%100000000), "admin")

	report, err := svc.CreateReport(ctx, reporter, "thread", 1, "疑似广告内容")
	if err != nil {
		t.Fatalf("CreateReport() error = %v", err)
	}
	if report.ID == 0 || report.Status != "pending" {
		t.Errorf("举报创建异常: %+v", report)
	}
	items, total, err := svc.ListReports(ctx, "pending", 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if total < 1 || len(items) == 0 {
		t.Fatalf("待处理举报为空")
	}
	if err := svc.ProcessReport(ctx, report.ID, adminID, "dismiss", "查无实据"); err != nil {
		t.Fatalf("ProcessReport() error = %v", err)
	}
	logs, totalLogs, err := svc.ListLogs(ctx, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if totalLogs < 1 || len(logs) == 0 || logs[0].Action != "dismiss_report" {
		t.Errorf("审计日志缺失: %+v", logs)
	}
}
