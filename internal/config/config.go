package config

import (
	"fmt"
	"os"
)

type Config struct {
	Port             string
	PgDSN            string
	RedisAddr        string
	RedisPass        string
	JWTSecret        string
	RateLimitPerHour int
}

func NewFromEnv() *Config {
	c := &Config{
		Port:             getEnv("PORT", ":8080"),
		PgDSN:            getEnv("PG_DSN", "postgres://postgres:password@localhost:5432/postgres?sslmode=disable"),
		RedisAddr:        getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPass:        getEnv("REDIS_PASS", ""),
		JWTSecret:        getEnv("JWT_SECRET", "secret"),
		RateLimitPerHour: getEnvInt("RATE_LIMIT_PER_HOUR", 1000),
	}
	if c.Port[0] != ':' {
		c.Port = fmt.Sprintf(":%s", c.Port)
	}
	return c
}

func getEnv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func getEnvInt(k string, d int) int {
	if v := os.Getenv(k); v != "" {
		var n int
		_, err := fmt.Sscanf(v, "%d", &n)
		if err == nil {
			return n
		}
	}
	return d
}
