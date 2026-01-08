package repo

import (
	"context"
	"time"

	"nextmedis/internal/config"
	"nextmedis/internal/models"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Postgres struct {
	pool *pgxpool.Pool
}

func NewPostgresPool(cfg *config.Config) *Postgres {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.PgDSN)
	if err != nil {
		panic(err)
	}
	return &Postgres{pool: pool}
}

func (p *Postgres) Close() {
	p.pool.Close()
}

func (p *Postgres) InsertActivities(ctx context.Context, activities []models.Activity) error {
	if len(activities) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, a := range activities {
		batch.Queue(`INSERT INTO user_activities (user_id, type, metadata, created_at) VALUES ($1,$2,$3,$4)`, a.UserID, a.Type, a.Metadata, a.CreatedAt)
	}
	br := p.pool.SendBatch(ctx, batch)
	// consume results
	for range activities {
		if _, err := br.Exec(); err != nil {
			br.Close()
			return err
		}
	}
	if err := br.Close(); err != nil {
		return err
	}
	return nil
}

func (p *Postgres) CreateUser(ctx context.Context, u *models.User) error {
	_, err := p.pool.Exec(ctx, `INSERT INTO users (client_id, name, email, api_key, created_at) VALUES ($1,$2,$3,$4,$5)`, u.ClientID, u.Name, u.Email, u.APIKey, u.CreatedAt)
	return err
}

func (p *Postgres) GetUserByAPIKey(ctx context.Context, apiKey string) (*models.User, error) {
	row := p.pool.QueryRow(ctx, `SELECT id, client_id, name, email, api_key, created_at FROM users WHERE api_key=$1`, apiKey)
	var u models.User
	if err := row.Scan(&u.ID, &u.ClientID, &u.Name, &u.Email, &u.APIKey, &u.CreatedAt); err != nil {
		return nil, err
	}
	return &u, nil
}

func (p *Postgres) InsertLogs(ctx context.Context, logs []models.HitLog) error {
	if len(logs) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, l := range logs {
		batch.Queue(`INSERT INTO hit_logs (client_id, api_key, endpoint, ip, created_at) VALUES ($1,$2,$3,$4,$5)`, l.ClientID, l.APIKey, l.Endpoint, l.IP, l.CreatedAt)
	}
	br := p.pool.SendBatch(ctx, batch)
	for range logs {
		if _, err := br.Exec(); err != nil {
			br.Close()
			return err
		}
	}
	if err := br.Close(); err != nil {
		return err
	}
	return nil
}

func (p *Postgres) EnsureSchema(ctx context.Context) error {
	_, err := p.pool.Exec(ctx, `
	CREATE TABLE IF NOT EXISTS user_activities (
		id BIGSERIAL PRIMARY KEY,
		user_id TEXT NOT NULL,
		type TEXT NOT NULL,
		metadata TEXT,
		created_at TIMESTAMP WITH TIME ZONE NOT NULL
	);

	CREATE TABLE IF NOT EXISTS users (
		id BIGSERIAL PRIMARY KEY,
		client_id TEXT NOT NULL UNIQUE,
		name TEXT,
		email TEXT UNIQUE,
		api_key TEXT NOT NULL UNIQUE,
		created_at TIMESTAMP WITH TIME ZONE NOT NULL
	);

	CREATE TABLE IF NOT EXISTS hit_logs (
		id BIGSERIAL PRIMARY KEY,
		client_id TEXT NOT NULL,
		api_key TEXT NOT NULL,
		endpoint TEXT NOT NULL,
		ip TEXT,
		created_at TIMESTAMP WITH TIME ZONE NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_hit_logs_api_key ON hit_logs (api_key);
	CREATE INDEX IF NOT EXISTS idx_hit_logs_client_id ON hit_logs (client_id);

	-- absensi table (simple schema to store visit records)

	`)
	return err
}

// Query recent activities for user
func (p *Postgres) RecentActivities(ctx context.Context, userID string, limit int) ([]models.Activity, error) {
	rows, err := p.pool.Query(ctx, `SELECT id, user_id, type, metadata, created_at FROM user_activities WHERE user_id=$1 ORDER BY created_at DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Activity{}
	for rows.Next() {
		var a models.Activity
		if err := rows.Scan(&a.ID, &a.UserID, &a.Type, &a.Metadata, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// absensi feature removed — no repository methods remain

// UsageDaily returns counts per client per day for the last `days` days (including today).
func (p *Postgres) UsageDaily(ctx context.Context, days int) (map[string]map[string]int, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT client_id, to_char(created_at::date, 'YYYY-MM-DD') as day, count(*) as cnt
		FROM hit_logs
		WHERE created_at >= now() - ($1 || ' days')::interval
		GROUP BY client_id, day
		ORDER BY client_id, day
	`, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]int{}
	for rows.Next() {
		var client string
		var day string
		var cnt int
		if err := rows.Scan(&client, &day, &cnt); err != nil {
			return nil, err
		}
		if out[client] == nil {
			out[client] = map[string]int{}
		}
		out[client][day] = cnt
	}
	return out, nil
}

// TopClients24h returns top N clients with highest request counts in last 24 hours.
func (p *Postgres) TopClients24h(ctx context.Context, limit int) ([]struct {
	ClientID string
	Count    int
}, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT client_id, count(*) as cnt
		FROM hit_logs
		WHERE created_at >= now() - interval '24 hours'
		GROUP BY client_id
		ORDER BY cnt DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []struct {
		ClientID string
		Count    int
	}
	for rows.Next() {
		var cid string
		var cnt int
		if err := rows.Scan(&cid, &cnt); err != nil {
			return nil, err
		}
		out = append(out, struct {
			ClientID string
			Count    int
		}{ClientID: cid, Count: cnt})
	}
	return out, nil
}

// helper to create a new models.Activity from input
func NewActivity(userID, typ, meta string) models.Activity {
	return models.Activity{UserID: userID, Type: typ, Metadata: meta, CreatedAt: time.Now().UTC()}
}
