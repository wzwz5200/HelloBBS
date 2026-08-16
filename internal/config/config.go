package config

import (
	"time"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	Env                       string        `env:"APP_ENV" envDefault:"development"`
	HTTPAddr                  string        `env:"HTTP_ADDR" envDefault:":8080"`
	DatabaseURL               string        `env:"DATABASE_URL" envDefault:"postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable"`
	RedisAddr                 string        `env:"REDIS_ADDR" envDefault:"localhost:6379"`
	RedisPassword             string        `env:"REDIS_PASSWORD" envDefault:""`
	RedisDB                   int           `env:"REDIS_DB" envDefault:"0"`
	JWTSecret                 string        `env:"JWT_SECRET" envDefault:""`
	EmailVerificationRequired bool          `env:"EMAIL_VERIFICATION_REQUIRED" envDefault:"false"`
	CaptchaEnabled            bool          `env:"CAPTCHA_ENABLED" envDefault:"false"`
	SMTPHost                  string        `env:"SMTP_HOST" envDefault:""`
	SMTPPort                  int           `env:"SMTP_PORT" envDefault:"587"`
	SMTPUser                  string        `env:"SMTP_USER" envDefault:""`
	SMTPPassword              string        `env:"SMTP_PASSWORD" envDefault:""`
	SMTPFrom                  string        `env:"SMTP_FROM" envDefault:""`
	UploadDir                 string        `env:"UPLOAD_DIR" envDefault:"./uploads"`
	AllowedOrigins            string        `env:"CORS_ALLOWED_ORIGINS" envDefault:"*"`
	AccessTokenTTL            time.Duration `env:"ACCESS_TOKEN_TTL" envDefault:"15m"`
	RefreshTokenTTL           time.Duration `env:"REFRESH_TOKEN_TTL" envDefault:"720h"`
	AppBaseURL                string        `env:"APP_BASE_URL" envDefault:"http://localhost:8080"`
	StorageDriver             string        `env:"STORAGE_DRIVER" envDefault:"local"`
	S3Endpoint                string        `env:"S3_ENDPOINT" envDefault:"http://localhost:9000"`
	S3AccessKey               string        `env:"S3_ACCESS_KEY" envDefault:"minioadmin"`
	S3SecretKey               string        `env:"S3_SECRET_KEY" envDefault:"minioadmin"`
	S3Bucket                  string        `env:"S3_BUCKET" envDefault:"bbs"`
	S3Region                  string        `env:"S3_REGION" envDefault:"us-east-1"`
	S3UseSSL                  bool          `env:"S3_USE_SSL" envDefault:"false"`
	AttachmentMaxSizeMB       int64         `env:"ATTACHMENT_MAX_SIZE_MB" envDefault:"20"`
	AttachmentMaxFiles        int           `env:"ATTACHMENT_MAX_FILES" envDefault:"9"`
	AttachmentMaxPerContent   int           `env:"ATTACHMENT_MAX_PER_CONTENT" envDefault:"20"`
}

func Load() (*Config, error) {
	cfg := &Config{}
	if err := env.Parse(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}
