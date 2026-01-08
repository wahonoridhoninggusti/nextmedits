package handlers

import (
	"context"
	"time"

	"nextmedis/internal/config"
	"nextmedis/internal/repo"

	"github.com/gofiber/fiber/v2"
)

type UsageHandler struct {
	cfg  *config.Config
	repo *repo.Postgres
}

func NewUsageHandler(cfg *config.Config, r *repo.Postgres) *UsageHandler {
	return &UsageHandler{cfg: cfg, repo: r}
}

// Daily returns total daily requests per client for the last 7 days
func (h *UsageHandler) Daily(c *fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
	defer cancel()
	data, err := h.repo.UsageDaily(ctx, 7)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.JSON(fiber.Map{"data": data, "message": "success"})
}

// Top returns top 3 clients with highest total requests in last 24 hours
func (h *UsageHandler) Top(c *fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
	defer cancel()
	rows, err := h.repo.TopClients24h(ctx, 3)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.JSON(fiber.Map{"data": rows, "message": "success"})
}
