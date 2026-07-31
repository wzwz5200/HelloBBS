package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/mailer"
	"bbs/internal/redisx"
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

	server := task.NewServer(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	mux := task.NewMux()
	mux.HandleFunc(task.TypeSendMail, task.HandleSendMail(mailer.New(cfg, logger)))
	mux.HandleFunc(task.TypeCreateNotification, task.HandleCreateNotification(db, rdb))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		logger.Info("收到退出信号,worker 开始停机")
		server.Shutdown()
	}()

	logger.Info("worker 启动", "redis", cfg.RedisAddr)
	if err := server.Run(mux); err != nil {
		logger.Error("worker 运行失败", "error", err)
		os.Exit(1)
	}
}
