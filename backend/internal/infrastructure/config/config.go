// Package config loads process configuration from environment variables.
package config

import (
	"log/slog"
	"os"
	"strings"
)

type Config struct {
	// Addr is the HTTP listen address (SUSSURIUM_ADDR, default ":8080").
	Addr string
	// AllowedOrigins are WebSocket origin host patterns
	// (SUSSURIUM_ALLOWED_ORIGINS, comma separated, default "localhost:3000").
	AllowedOrigins []string
	// LogLevel is debug, info, warn or error (SUSSURIUM_LOG_LEVEL, default info).
	LogLevel slog.Level
}

func Load() Config {
	cfg := Config{
		Addr:           getenv("SUSSURIUM_ADDR", ":8080"),
		AllowedOrigins: splitList(getenv("SUSSURIUM_ALLOWED_ORIGINS", "localhost:3000")),
		LogLevel:       slog.LevelInfo,
	}
	if v := os.Getenv("SUSSURIUM_LOG_LEVEL"); v != "" {
		_ = cfg.LogLevel.UnmarshalText([]byte(v)) // keep default on invalid input
	}
	return cfg
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func splitList(s string) []string {
	var out []string
	for part := range strings.SplitSeq(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}
