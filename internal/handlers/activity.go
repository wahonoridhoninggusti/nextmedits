package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"

	"nextmedis/internal/cache"
	"nextmedis/internal/config"
	"nextmedis/internal/middleware"
	"nextmedis/internal/models"
	"nextmedis/internal/repo"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v4"
)

type ActivityHandler struct {
	cfg   *config.Config
	cache *cache.RedisClient
	repo  *repo.Postgres
}

func NewActivityHandler(cfg *config.Config, c *cache.RedisClient, r *repo.Postgres) *ActivityHandler {
	return &ActivityHandler{cfg: cfg, cache: c, repo: r}
}

type trackReq struct {
	UserID   string `json:"user_id" validate:"required"`
	Type     string `json:"type" validate:"required"`
	Metadata string `json:"metadata"`
}

func (h *ActivityHandler) Track(c *fiber.Ctx) error {
	var req trackReq
	if err := middleware.BindAndValidate(c, &req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	a := repo.NewActivity(req.UserID, req.Type, req.Metadata)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := h.cache.PushActivity(ctx, &a); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"status": "accepted"})
}

func (h *ActivityHandler) GetRecent(c *fiber.Ctx) error {
	userID := c.Params("user_id")
	limit := 50
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// try cache first
	cached, _ := h.cache.GetRecentFromCache(ctx, userID, limit)
	if len(cached) > 0 {
		return c.JSON(cached)
	}
	// fallback to DB
	rows, err := h.repo.RecentActivities(ctx, userID, limit)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.JSON(rows)
}

// --- User registration and logs ---
type registerReq struct {
	Name  string `json:"name" validate:"required"`
	Email string `json:"email" validate:"required,email"`
}

func genKey(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	return hex.EncodeToString(b)
}

func (h *ActivityHandler) Register(c *fiber.Ctx) error {
	var req registerReq
	if err := middleware.BindAndValidate(c, &req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	clientID := genKey(8)
	apiKey := genKey(24)
	u := &models.User{ClientID: clientID, Name: req.Name, Email: req.Email, APIKey: apiKey, CreatedAt: time.Now().UTC()}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := h.repo.CreateUser(ctx, u); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.JSON(fiber.Map{"client_id": clientID, "api_key": apiKey})
}

type logReq struct {
	APIKey    string `json:"api_key" validate:"required"`
	Endpoint  string `json:"endpoint" validate:"required"`
	IP        string `json:"ip,omitempty"`
	Timestamp string `json:"timestamp,omitempty"` // optional RFC3339 timestamp
}

func (h *ActivityHandler) LogHit(c *fiber.Ctx) error {
	var req logReq
	if err := middleware.BindAndValidate(c, &req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	u, err := h.repo.GetUserByAPIKey(ctx, req.APIKey)
	if err != nil {
		return fiber.ErrUnauthorized
	}
	// determine IP: prefer provided, otherwise use remote IP
	ip := req.IP
	if ip == "" {
		ip = c.IP()
	}
	// determine timestamp
	ts := time.Now().UTC()
	if req.Timestamp != "" {
		if t, err := time.Parse(time.RFC3339, req.Timestamp); err == nil {
			ts = t.UTC()
		}
	}
	l := &models.HitLog{ClientID: u.ClientID, APIKey: req.APIKey, Endpoint: req.Endpoint, IP: ip, CreatedAt: ts}
	if err := h.cache.PushLog(ctx, l); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.SendStatus(fiber.StatusAccepted)
}

// Login issues a short-lived JWT for a client using API key
type loginReq struct {
	APIKey string `json:"api_key" validate:"required"`
}

func (h *ActivityHandler) Login(c *fiber.Ctx) error {
	var req loginReq
	if err := middleware.BindAndValidate(c, &req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	u, err := h.repo.GetUserByAPIKey(ctx, req.APIKey)
	if err != nil {
		return fiber.ErrUnauthorized
	}
	claims := jwt.MapClaims{
		"api_key":   u.APIKey,
		"client_id": u.ClientID,
		"exp":       time.Now().Add(24 * time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	s, err := token.SignedString([]byte(h.cfg.JWTSecret))
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.JSON(fiber.Map{"token": s})
}
