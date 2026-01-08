package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"nextmedis/internal/config"
	"nextmedis/internal/models"

	"github.com/redis/go-redis/v9"
)

type RedisClient struct {
	rdb *redis.Client
}

func NewRedis(cfg *config.Config) *RedisClient {
	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPass,
		DB:       0,
	})
	return &RedisClient{rdb: rdb}
}

func (c *RedisClient) Close() error {
	return c.rdb.Close()
}

// PushActivity stores activity in a per-user list and marks user as active
func (c *RedisClient) PushActivity(ctx context.Context, a *models.Activity) error {
	key := "activities:user:" + a.UserID
	b, _ := json.Marshal(a)
	if err := c.rdb.LPush(ctx, key, b).Err(); err != nil {
		return err
	}
	// keep track of active users for worker
	if err := c.rdb.SAdd(ctx, "active_users", a.UserID).Err(); err != nil {
		return err
	}
	// optional TTL to avoid unbounded memory
	c.rdb.Expire(ctx, key, 7*24*time.Hour)
	return nil
}

// PopBatch pops up to count items for a user
func (c *RedisClient) PopBatch(ctx context.Context, userID string, count int) ([]models.Activity, error) {
	key := "activities:user:" + userID
	// LPopCount introduced in Redis 6.2; go-redis supports LPopCount
	vals, err := c.rdb.LPopCount(ctx, key, count).Result()
	if err != nil && err != redis.Nil {
		return nil, err
	}
	out := make([]models.Activity, 0, len(vals))
	for _, v := range vals {
		var a models.Activity
		if err := json.Unmarshal([]byte(v), &a); err == nil {
			out = append(out, a)
		}
	}
	// if list is empty remove from active_users
	llen, _ := c.rdb.LLen(ctx, key).Result()
	if llen == 0 {
		c.rdb.SRem(ctx, "active_users", userID)
	}
	return out, nil
}

func (c *RedisClient) ActiveUsers(ctx context.Context) ([]string, error) {
	return c.rdb.SMembers(ctx, "active_users").Result()
}

// Logs: track per-client hits
func (c *RedisClient) PushLog(ctx context.Context, l *models.HitLog) error {
	key := "logs:client:" + l.APIKey
	b, _ := json.Marshal(l)
	if err := c.rdb.LPush(ctx, key, b).Err(); err != nil {
		return err
	}
	if err := c.rdb.SAdd(ctx, "active_clients", l.APIKey).Err(); err != nil {
		return err
	}
	c.rdb.Expire(ctx, key, 7*24*time.Hour)
	return nil
}

func (c *RedisClient) PopLogBatch(ctx context.Context, apiKey string, count int) ([]models.HitLog, error) {
	key := "logs:client:" + apiKey
	vals, err := c.rdb.LPopCount(ctx, key, count).Result()
	if err != nil && err != redis.Nil {
		return nil, err
	}
	out := make([]models.HitLog, 0, len(vals))
	for _, v := range vals {
		var h models.HitLog
		if err := json.Unmarshal([]byte(v), &h); err == nil {
			out = append(out, h)
		}
	}
	llen, _ := c.rdb.LLen(ctx, key).Result()
	if llen == 0 {
		c.rdb.SRem(ctx, "active_clients", apiKey)
	}
	return out, nil
}

func (c *RedisClient) ActiveClients(ctx context.Context) ([]string, error) {
	return c.rdb.SMembers(ctx, "active_clients").Result()
}

func (c *RedisClient) GetRecentLogs(ctx context.Context, apiKey string, limit int) ([]models.HitLog, error) {
	key := "logs:client:" + apiKey
	vals, err := c.rdb.LRange(ctx, key, 0, int64(limit-1)).Result()
	if err != nil && err != redis.Nil {
		return nil, err
	}
	out := make([]models.HitLog, 0, len(vals))
	for _, v := range vals {
		var h models.HitLog
		if err := json.Unmarshal([]byte(v), &h); err == nil {
			out = append(out, h)
		}
	}
	return out, nil
}

// GetRecentFromCache returns cached activities for display (non-authoritative)
func (c *RedisClient) GetRecentFromCache(ctx context.Context, userID string, limit int) ([]models.Activity, error) {
	key := "activities:user:" + userID
	vals, err := c.rdb.LRange(ctx, key, 0, int64(limit-1)).Result()
	if err != nil && err != redis.Nil {
		return nil, err
	}
	out := make([]models.Activity, 0, len(vals))
	for _, v := range vals {
		var a models.Activity
		if err := json.Unmarshal([]byte(v), &a); err == nil {
			out = append(out, a)
		}
	}
	return out, nil
}

// SetJSON stores any value as JSON under the given key with TTL.
func (c *RedisClient) SetJSON(ctx context.Context, key string, v interface{}, ttl time.Duration) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return c.rdb.Set(ctx, key, b, ttl).Err()
}

// GetJSON loads JSON value by key into out (pointer). Returns redis.Nil if not found.
func (c *RedisClient) GetJSON(ctx context.Context, key string, out interface{}) error {
	s, err := c.rdb.Get(ctx, key).Result()
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(s), out)
}

// InvalidateUsageCache removes cached usage keys for a client and the global top key.
func (c *RedisClient) InvalidateUsageCache(ctx context.Context, clientID string) error {
	keys := []string{"usage:top"}
	if clientID != "" {
		keys = append(keys, fmt.Sprintf("usage:daily:%s", clientID))
	}
	return c.rdb.Del(ctx, keys...).Err()
}

// AllowRate performs an atomic increment for rate limiting.
// Returns allowed (true if under limit), current count, and error.
func (c *RedisClient) AllowRate(ctx context.Context, key string, limit int, window time.Duration) (bool, int, error) {
	// Lua script: INCR; if first set PEXPIRE; return allowed and current count
	script := `
local v = redis.call('INCR', KEYS[1])
if v == 1 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
if v > tonumber(ARGV[2]) then return {0, v} else return {1, v} end
`
	res, err := c.rdb.Eval(ctx, script, []string{key}, int(window.Milliseconds()), limit).Result()
	if err != nil {
		return false, 0, err
	}
	// res should be an array of two elements
	arr, ok := res.([]interface{})
	if !ok || len(arr) < 2 {
		return false, 0, nil
	}
	allowedInt, _ := arr[0].(int64)
	cntInt, _ := arr[1].(int64)
	return allowedInt == 1, int(cntInt), nil
}
