package config

import (
	"fmt"
	"os"
)

// Config holds runtime configuration read from the environment.
type Config struct {
	DatabaseURL string
	Addr        string
}

// Load reads configuration from the environment and validates it.
func Load() (Config, error) {
	cfg := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	cfg.Addr = ":" + port
	return cfg, nil
}
