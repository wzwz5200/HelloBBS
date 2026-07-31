//go:build integration

package redisx

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestSetGet(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("未设置 TEST_REDIS_ADDR")
	}
	client := NewClient(addr, "", 0)
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := Ping(ctx, client); err != nil {
		t.Fatalf("Ping() error = %v", err)
	}
	key := "bbs:test:ping"
	if err := client.Set(ctx, key, "pong", time.Minute).Err(); err != nil {
		t.Fatalf("Set() error = %v", err)
	}
	got, err := client.Get(ctx, key).Result()
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got != "pong" {
		t.Errorf("Get() = %q, want pong", got)
	}
}
