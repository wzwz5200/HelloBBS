//go:build integration

package storage

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"
)

func TestS3SaveOpenDelete(t *testing.T) {
	endpoint := os.Getenv("S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("未设置 S3_ENDPOINT")
	}
	ctx := context.Background()
	s, err := NewS3(S3Options{
		Endpoint:  endpoint,
		AccessKey: os.Getenv("S3_ACCESS_KEY"),
		SecretKey: os.Getenv("S3_SECRET_KEY"),
		Bucket:    os.Getenv("S3_BUCKET"),
		Region:    os.Getenv("S3_REGION"),
		UseSSL:    os.Getenv("S3_USE_SSL") == "true",
	})
	if err != nil {
		t.Fatalf("NewS3() error = %v", err)
	}
	key := "attachments/202608/itest.txt"
	if err := s.Save(ctx, key, strings.NewReader("minio"), 5, "text/plain"); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	rc, err := s.Open(ctx, key)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	data, _ := io.ReadAll(rc)
	rc.Close()
	if string(data) != "minio" {
		t.Errorf("data = %q, want minio", data)
	}
	if err := s.Delete(ctx, key); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
}
