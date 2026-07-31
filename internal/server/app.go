package server

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/requestid"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
	"github.com/valyala/fasthttp/fasthttpadaptor"
	"gorm.io/gorm"

	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/middleware"
	"bbs/internal/redisx"
	"bbs/internal/response"
)

type Dependencies struct {
	DB  *gorm.DB
	RDB *redis.Client
}

var metricsHandler = fasthttpadaptor.NewFastHTTPHandler(promhttp.Handler())

func New(cfg *config.Config, deps Dependencies, log *slog.Logger) *fiber.App {
	app := fiber.New(fiber.Config{AppName: "bbs-api"})

	app.Use(requestid.New())
	app.Use(middleware.Recover(log))
	app.Use(middleware.RequestLogger(log))
	app.Use(cors.New(cors.Config{AllowOrigins: splitOrigins(cfg.AllowedOrigins)}))
	app.Use(middleware.Metrics())

	app.Get("/healthz", func(c fiber.Ctx) error {
		return response.OK(c, map[string]string{"status": "ok"})
	})

	app.Get("/readyz", func(c fiber.Ctx) error {
		if deps.DB == nil {
			return response.WriteError(c, response.NewError("db_unavailable", "数据库未配置", fiber.StatusServiceUnavailable))
		}
		if err := database.Ping(deps.DB); err != nil {
			return response.WriteError(c, response.NewError("db_unavailable", "数据库不可用", fiber.StatusServiceUnavailable))
		}
		if deps.RDB == nil {
			return response.WriteError(c, response.NewError("redis_unavailable", "Redis 未配置", fiber.StatusServiceUnavailable))
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := redisx.Ping(ctx, deps.RDB); err != nil {
			return response.WriteError(c, response.NewError("redis_unavailable", "Redis 不可用", fiber.StatusServiceUnavailable))
		}
		return response.OK(c, map[string]string{"status": "ready"})
	})

	app.Get("/metrics", func(c fiber.Ctx) error {
		metricsHandler(c.RequestCtx())
		return nil
	})

	app.Use(func(c fiber.Ctx) error {
		return response.WriteError(c, response.NewError("not_found", "接口不存在", fiber.StatusNotFound))
	})

	return app
}

func splitOrigins(s string) []string {
	if s == "" {
		return []string{"*"}
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
