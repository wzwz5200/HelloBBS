package main

import (
	"flag"
	"fmt"
	"os"

	"bbs/internal/config"
	"bbs/internal/database"
)

func main() {
	down := flag.Bool("down", false, "回滚一个迁移版本")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "加载配置失败:", err)
		os.Exit(1)
	}
	if err := database.Migrate(cfg.DatabaseURL, !*down); err != nil {
		fmt.Fprintln(os.Stderr, "迁移失败:", err)
		os.Exit(1)
	}
	if *down {
		fmt.Println("已回滚一个版本")
	} else {
		fmt.Println("迁移完成")
	}
}
