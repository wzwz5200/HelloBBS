//go:build integration

package forum

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/hibiken/asynq"

	"bbs/internal/database"
	"bbs/internal/task"
)

func TestReplyEnqueuesNotification(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	raddr := os.Getenv("TEST_REDIS_ADDR")
	if dsn == "" || raddr == "" {
		t.Skip("未设置 TEST_DATABASE_URL / TEST_REDIS_ADDR")
	}
	gdb, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	client := asynq.NewClient(asynq.RedisClientOpt{Addr: raddr})
	defer client.Close()
	svc := NewService(NewRepo(gdb), client)
	ctx := context.Background()
	uname := fmt.Sprintf("ntf_%d", time.Now().UnixNano()%100000000)
	author := createUser(t, gdb, uname, "user")
	replier := createUser(t, gdb, uname+"_r", "user")
	mentioned := createUser(t, gdb, uname+"_m", "user")

	thread, err := svc.CreateThread(ctx, CreateThreadParams{
		BoardSlug: "general", AuthorID: author, Title: "通知测试", Content: "正文",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreatePost(ctx, thread.ID, replier, 0, "@"+uname+"_m 你好"); err != nil {
		t.Fatal(err)
	}

	inspector := asynq.NewInspector(asynq.RedisClientOpt{Addr: raddr})
	keys, err := inspector.ListPendingTasks("default")
	if err != nil {
		t.Fatalf("查询队列失败: %v", err)
	}
	hasReply := false
	hasMention := false
	for _, k := range keys {
		if k.Type == task.TypeCreateNotification {
			var p task.CreateNotificationPayload
			if err := json.Unmarshal(k.Payload, &p); err != nil {
				continue
			}
			if p.Type == "reply" {
				hasReply = true
			}
			if p.Type == "mention" {
				hasMention = true
			}
		}
	}
	if !hasReply {
		t.Error("回复后应有 reply 通知任务")
	}
	if !hasMention {
		t.Error("@提及后应有 mention 通知任务")
	}
	_ = mentioned
	_, _ = inspector.DeleteAllPendingTasks("default")
}
