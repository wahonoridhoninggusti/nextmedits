package middleware

import (
	"fmt"
	"strings"
	"time"

	"nextmedis/internal/cache"
	"nextmedis/internal/config"
	"nextmedis/internal/repo"

	"github.com/gofiber/fiber/v2"
)

// RateLimitMiddleware returns a fiber.Handler that enforces a per-client rate limit.
// It uses Redis to keep counters. If client can't be resolved, it falls back to IP-based key.
func RateLimitMiddleware(cfg *config.Config, rdb *cache.RedisClient, repo *repo.Postgres) fiber.Handler {
	// default limit: 1000 per hour
	limit := 1000
	if cfg != nil && cfg.RateLimitPerHour > 0 {
		limit = cfg.RateLimitPerHour
	}
	window := time.Hour

	return func(c *fiber.Ctx) error {
		ctx := c.Context()
		var clientKey string

		// prefer authenticated user set by AuthMiddleware
		if u := c.Locals("user"); u != nil {
			if user, ok := u.(interface{ GetClientID() string }); ok {
				// if user type implements GetClientID
				clientKey = user.GetClientID()
			} else {
				// try common field via type assertion to known repo user struct
				// fallback to string conversion
				clientKey = fmt.Sprintf("%v", u)
			}
		}

		// try X-API-Key header
		if clientKey == "" {
			if apiKey := c.Get("X-API-Key"); apiKey != "" {
				if u, err := repo.GetUserByAPIKey(ctx, apiKey); err == nil && u != nil {
					clientKey = u.ClientID
				}
			}
		}

		// try Authorization: ApiKey <key>
		if clientKey == "" {
			if auth := c.Get("Authorization"); auth != "" {
				if strings.HasPrefix(auth, "ApiKey ") {
					key := strings.TrimPrefix(auth, "ApiKey ")
					if u, err := repo.GetUserByAPIKey(ctx, key); err == nil && u != nil {
						clientKey = u.ClientID
					}
				}
			}
		}

		// fallback to IP
		if clientKey == "" {
			clientKey = "ip:" + c.IP()
		}

		// use a per-hour bucket keyed by hour to make counters align to hour
		bucket := time.Now().UTC().Format("2006010215")
		key := fmt.Sprintf("rl:%s:%s", clientKey, bucket)

		allowed, cnt, err := rdb.AllowRate(ctx, key, limit, window)
		if err != nil {
			// on redis error, allow (fail-open) but log via header
			c.Set("X-RateLimit-Error", err.Error())
			return c.Next()
		}
		// set headers
		c.Set("X-RateLimit-Limit", fmt.Sprintf("%d", limit))
		c.Set("X-RateLimit-Remaining", fmt.Sprintf("%d", max(0, limit-cnt)))
		if !allowed {
			// too many requests
			c.Set("Retry-After", fmt.Sprintf("%d", int(window.Seconds())))
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{"error": "rate limit exceeded"})
		}
		return c.Next()
	}
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
