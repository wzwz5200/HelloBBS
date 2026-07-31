package task

import "testing"

func TestNewMux(t *testing.T) {
	mux := NewMux()
	if mux == nil {
		t.Fatal("NewMux() = nil")
	}
}

func TestNewServer(t *testing.T) {
	server := NewServer("localhost:6379", "", 0)
	if server == nil {
		t.Fatal("NewServer() = nil")
	}
}
