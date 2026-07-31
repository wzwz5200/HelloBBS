//go:build integration

package database

import (
	"os"
	"testing"
)

func TestOpenAndPing(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := Open(dsn)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := Ping(db); err != nil {
		t.Fatalf("Ping() error = %v", err)
	}
}
