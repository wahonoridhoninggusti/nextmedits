package middleware

import (
	"strings"

	"nextmedis/internal/config"
	"nextmedis/internal/repo"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v4"
)

func AuthMiddleware(cfg *config.Config, r *repo.Postgres) fiber.Handler {
	return func(c *fiber.Ctx) error {
		auth := c.Get("Authorization")
		apiKey := c.Get("X-API-Key")

		if auth != "" {
			if strings.HasPrefix(auth, "Bearer ") {
				tokenStr := strings.TrimPrefix(auth, "Bearer ")
				token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
					return []byte(cfg.JWTSecret), nil
				})
				if err == nil && token.Valid {
					if claims, ok := token.Claims.(jwt.MapClaims); ok {
						if ak, ok := claims["api_key"].(string); ok {
							if u, err := r.GetUserByAPIKey(c.Context(), ak); err == nil {
								c.Locals("user", u)
								return c.Next()
							}
						}
					}
				}
			} else if strings.HasPrefix(auth, "ApiKey ") {
				key := strings.TrimPrefix(auth, "ApiKey ")
				if u, err := r.GetUserByAPIKey(c.Context(), key); err == nil {
					c.Locals("user", u)
					return c.Next()
				}
			}
		}
		if apiKey != "" {
			if u, err := r.GetUserByAPIKey(c.Context(), apiKey); err == nil {
				c.Locals("user", u)
				return c.Next()
			}
		}
		return c.SendStatus(fiber.StatusUnauthorized)
	}
}

// JWTAuthMiddleware enforces Bearer JWT only. It validates the token and sets `user` local.
func JWTAuthMiddleware(cfg *config.Config, r *repo.Postgres) fiber.Handler {
	return func(c *fiber.Ctx) error {
		auth := c.Get("Authorization")
		if auth == "" || !strings.HasPrefix(auth, "Bearer ") {
			return c.SendStatus(fiber.StatusUnauthorized)
		}
		tokenStr := strings.TrimPrefix(auth, "Bearer ")
		token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
			return []byte(cfg.JWTSecret), nil
		})
		if err != nil || !token.Valid {
			return c.SendStatus(fiber.StatusUnauthorized)
		}
		if claims, ok := token.Claims.(jwt.MapClaims); ok {
			if ak, ok := claims["api_key"].(string); ok {
				if u, err := r.GetUserByAPIKey(c.Context(), ak); err == nil {
					c.Locals("user", u)
					return c.Next()
				}
			}
		}
		return c.SendStatus(fiber.StatusUnauthorized)
	}
}
