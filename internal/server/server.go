package server

import (
	"context"
	"log"
	"nextmedis/internal/cache"
	"nextmedis/internal/config"
	"nextmedis/internal/handlers"
	"nextmedis/internal/middleware"
	"nextmedis/internal/repo"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
)

type Server struct {
	app *fiber.App
}

func New(cfg *config.Config, pg *repo.Postgres, rdb *cache.RedisClient) *Server {
	app := fiber.New(fiber.Config{})
	app.Use(recover.New())
	app.Use(logger.New())

	// rate limiter (uses Redis)
	app.Use(middleware.RateLimitMiddleware(cfg, rdb, pg))

	h := handlers.NewActivityHandler(cfg, rdb, pg)
	uh := handlers.NewUsageHandler(cfg, pg)

	api := app.Group("/api")
	// public endpoints
	api.Post("/register", h.Register)
	api.Post("/login", h.Login)
	api.Post("/log", h.LogHit)
	api.Post("/logs", h.LogHit)

	// protected endpoints (now require Bearer JWT)
	jwtAuth := middleware.JWTAuthMiddleware(cfg, pg)
	apiAuth := api.Group("/")
	apiAuth.Use(jwtAuth)
	apiAuth.Post("activity", h.Track)
	apiAuth.Get("activities/:user_id", h.GetRecent)

	// usage endpoints
	api.Get("/usage/daily", uh.Daily)
	api.Get("/usage/top", uh.Top)

	// absensi endpoints (authenticated)

	app.Get("/health", func(c *fiber.Ctx) error { return c.SendString("ok") })

	return &Server{app: app}
}

func (s *Server) Listen(addr string) error {
	log.Printf("listening %s", addr)
	return s.app.Listen(addr)
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.app.Shutdown()
}
