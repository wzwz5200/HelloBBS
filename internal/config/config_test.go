package config

import "testing"

func TestLoad(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("HTTP_ADDR", ":9000")
	t.Setenv("DATABASE_URL", "postgres://u:p@h:5432/db?sslmode=disable")
	t.Setenv("REDIS_ADDR", "redis.example:6379")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://a.com, https://b.com")
	t.Setenv("STORAGE_DRIVER", "s3")
	t.Setenv("S3_ENDPOINT", "http://minio.local:9000")
	t.Setenv("ATTACHMENT_MAX_SIZE_MB", "10")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Env != "production" {
		t.Errorf("Env = %q, want production", cfg.Env)
	}
	if cfg.HTTPAddr != ":9000" {
		t.Errorf("HTTPAddr = %q, want :9000", cfg.HTTPAddr)
	}
	if cfg.DatabaseURL != "postgres://u:p@h:5432/db?sslmode=disable" {
		t.Errorf("DatabaseURL = %q", cfg.DatabaseURL)
	}
	if cfg.RedisAddr != "redis.example:6379" {
		t.Errorf("RedisAddr = %q", cfg.RedisAddr)
	}
	if cfg.AllowedOrigins != "https://a.com, https://b.com" {
		t.Errorf("AllowedOrigins = %q", cfg.AllowedOrigins)
	}
	if cfg.EmailVerificationRequired {
		t.Error("EmailVerificationRequired 默认应为 false")
	}
	if cfg.RedisDB != 0 {
		t.Errorf("RedisDB = %d, want 0", cfg.RedisDB)
	}
	if cfg.StorageDriver != "s3" {
		t.Errorf("StorageDriver = %q, want s3", cfg.StorageDriver)
	}
	if cfg.S3Endpoint != "http://minio.local:9000" {
		t.Errorf("S3Endpoint = %q", cfg.S3Endpoint)
	}
	if cfg.AttachmentMaxSizeMB != 10 {
		t.Errorf("AttachmentMaxSizeMB = %d, want 10", cfg.AttachmentMaxSizeMB)
	}
}

func TestLoadAttachmentDefaults(t *testing.T) {
	t.Setenv("STORAGE_DRIVER", "")
	t.Setenv("ATTACHMENT_MAX_SIZE_MB", "")
	t.Setenv("S3_ENDPOINT", "")
	t.Setenv("S3_ACCESS_KEY", "")
	t.Setenv("S3_SECRET_KEY", "")
	t.Setenv("S3_BUCKET", "")
	t.Setenv("S3_REGION", "")
	t.Setenv("S3_USE_SSL", "")
	t.Setenv("ATTACHMENT_MAX_FILES", "")
	t.Setenv("ATTACHMENT_MAX_PER_CONTENT", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.StorageDriver != "local" {
		t.Errorf("StorageDriver = %q, want local", cfg.StorageDriver)
	}
	if cfg.S3Endpoint != "http://localhost:9000" {
		t.Errorf("S3Endpoint = %q", cfg.S3Endpoint)
	}
	if cfg.S3Bucket != "bbs" {
		t.Errorf("S3Bucket = %q, want bbs", cfg.S3Bucket)
	}
	if cfg.AttachmentMaxSizeMB != 20 {
		t.Errorf("AttachmentMaxSizeMB = %d, want 20", cfg.AttachmentMaxSizeMB)
	}
	if cfg.AttachmentMaxFiles != 9 {
		t.Errorf("AttachmentMaxFiles = %d, want 9", cfg.AttachmentMaxFiles)
	}
	if cfg.AttachmentMaxPerContent != 20 {
		t.Errorf("AttachmentMaxPerContent = %d, want 20", cfg.AttachmentMaxPerContent)
	}
}
