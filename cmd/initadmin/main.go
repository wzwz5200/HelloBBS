package main

import (
	"fmt"
	"os"

	"bbs/internal/auth"
	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/model"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "加载配置失败:", err)
		os.Exit(1)
	}
	username := os.Getenv("ADMIN_USERNAME")
	password := os.Getenv("ADMIN_PASSWORD")
	email := os.Getenv("ADMIN_EMAIL")
	if username == "" || password == "" || email == "" {
		fmt.Fprintln(os.Stderr, "请设置 ADMIN_USERNAME / ADMIN_PASSWORD / ADMIN_EMAIL")
		os.Exit(1)
	}
	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "连接数据库失败:", err)
		os.Exit(1)
	}
	var count int64
	db.Model(&model.User{}).Where("username = ?", username).Count(&count)
	if count > 0 {
		fmt.Println("管理员已存在,跳过")
		return
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		fmt.Fprintln(os.Stderr, "密码哈希失败:", err)
		os.Exit(1)
	}
	u := &model.User{Username: username, Email: email, PasswordHash: hash, Role: "admin", Status: "normal"}
	if err := db.Create(u).Error; err != nil {
		fmt.Fprintln(os.Stderr, "创建管理员失败:", err)
		os.Exit(1)
	}
	fmt.Println("管理员创建成功:", username)
}
