//go:build integration

package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/redisx"
)

func TestReadyz(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	raddr := os.Getenv("TEST_REDIS_ADDR")
	if dsn == "" || raddr == "" {
		t.Skip("未设置 TEST_DATABASE_URL / TEST_REDIS_ADDR")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatalf("Open db error = %v", err)
	}
	rdb := redisx.NewClient(raddr, "", 0)
	defer rdb.Close()

	app := New(
		&config.Config{AllowedOrigins: "*"},
		Dependencies{DB: db, RDB: rdb},
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("readyz error = %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("readyz status = %d, want 200", resp.StatusCode)
	}
}
