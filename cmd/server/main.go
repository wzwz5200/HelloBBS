package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/redisx"
	"bbs/internal/server"
	"bbs/internal/task"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("加载配置失败", "error", err)
		os.Exit(1)
	}

	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		logger.Error("连接数据库失败", "error", err)
		os.Exit(1)
	}
	rdb := redisx.NewClient(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	defer rdb.Close()
	taskClient := task.NewClient(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	defer taskClient.Close()

	app := server.New(cfg, server.Dependencies{DB: db, RDB: rdb, Tasks: taskClient}, logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		logger.Info("收到退出信号,优雅停机")
		if err := app.ShutdownWithTimeout(10 * time.Second); err != nil {
			logger.Error("停机出错", "error", err)
		}
	}()

	logger.Info("API 服务启动", "addr", cfg.HTTPAddr, "env", cfg.Env)
	if err := app.Listen(cfg.HTTPAddr); err != nil {
		logger.Error("服务退出", "error", err)
		os.Exit(1)
	}
}
