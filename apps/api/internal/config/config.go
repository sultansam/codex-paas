package config

import "os"

type Config struct {
	Addr          string
	DatabaseURL   string
	RedisURL      string
	JWTSecret     string
	WorkspaceRoot string
}

func Load() Config {
	return Config{
		Addr:          getenv("API_ADDR", ":8080"),
		DatabaseURL:   getenv("DATABASE_URL", "postgres://paas:paas@localhost:15432/paas?sslmode=disable"),
		RedisURL:      getenv("REDIS_URL", "redis://localhost:6379"),
		JWTSecret:     getenv("JWT_SECRET", "dev-secret-change-me"),
		WorkspaceRoot: getenv("WORKSPACE_ROOT", "../.."),
	}
}

func getenv(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}
