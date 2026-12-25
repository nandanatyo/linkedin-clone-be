package config

import (
	"fmt"
	"linked-clone/internal/config"
	"os"
	"strings"
)

// LoadTestConfig builds the configuration for the integration tests. ok is
// false when TEST_DB_NAME is not set, in which case the tests must be skipped.
func LoadTestConfig() (cfg *config.Config, ok bool, err error) {
	dbName := os.Getenv("TEST_DB_NAME")
	if dbName == "" {
		return nil, false, nil
	}

	// The suite truncates every table, so refuse anything that looks like a real database.
	if !strings.Contains(dbName, "test") {
		return nil, false, fmt.Errorf("TEST_DB_NAME is %q, but it must contain \"test\"", dbName)
	}

	cfg, err = config.Load()
	if err != nil {
		return nil, false, err
	}

	cfg.Server.Environment = "test"
	cfg.JWT = config.JWTConfig{SecretKey: "test-jwt-secret-key", ExpiryHours: 24}
	cfg.Database = config.DatabaseConfig{
		Host:     getEnv("TEST_DB_HOST", "localhost"),
		Port:     getEnv("TEST_DB_PORT", "5432"),
		User:     getEnv("TEST_DB_USER", "postgres"),
		Password: os.Getenv("TEST_DB_PASSWORD"),
		DBName:   dbName,
		SSLMode:  getEnv("TEST_DB_SSLMODE", "disable"),
	}

	// Redis and SMTP point at a closed port: the tests need neither, and must
	// not reach a real server.
	cfg.Redis = config.RedisConfig{Host: "127.0.0.1", Port: "1"}
	cfg.SMTP = config.SMTPConfig{Host: "127.0.0.1", Port: 1}

	return cfg, true, nil
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
