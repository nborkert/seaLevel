package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"
)

func TestPort(t *testing.T) {
	tests := []struct{ env, want string }{
		{"", "8080"},
		{"9000", "9000"},
		{"0", "8080"},
		{"65536", "8080"},
		{"abc", "8080"},
		{"80; rm", "8080"},
	}
	for _, tt := range tests {
		t.Setenv("PORT", tt.env)
		if got := port(); got != tt.want {
			t.Errorf("PORT=%q: port() = %q, want %q", tt.env, got, tt.want)
		}
	}
}

func TestLoggerUsesCloudLoggingKeys(t *testing.T) {
	var buf bytes.Buffer
	l := slog.New(newHandler(&buf))
	l.Info("hello", slog.String("path", "/"))
	var m map[string]any
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m["severity"] != "INFO" || m["message"] != "hello" {
		t.Errorf("unexpected log keys: %v", m)
	}
}
