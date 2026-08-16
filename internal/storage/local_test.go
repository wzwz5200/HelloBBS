package storage

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestLocalSaveOpenDelete(t *testing.T) {
	ctx := context.Background()
	s := NewLocal(t.TempDir())
	key := "attachments/202608/u1.jpg"

	if err := s.Save(ctx, key, strings.NewReader("hello"), 5, "image/jpeg"); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	rc, err := s.Open(ctx, key)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer rc.Close()
	data, _ := io.ReadAll(rc)
	if string(data) != "hello" {
		t.Errorf("data = %q, want hello", data)
	}
	if err := s.Delete(ctx, key); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := s.Open(ctx, key); err == nil {
		t.Error("删除后 Open() 应报错")
	}
}

func TestLocalRejectsPathTraversal(t *testing.T) {
	s := NewLocal(t.TempDir())
	if err := s.Save(context.Background(), "../../evil.txt", strings.NewReader("x"), 1, "text/plain"); err == nil {
		t.Fatal("路径穿越 key 应被拒绝")
	}
}
