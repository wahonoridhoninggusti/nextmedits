package worker

import (
	"context"
	"log"
	"sync"
	"time"

	"nextmedis/internal/cache"
	"nextmedis/internal/config"
	"nextmedis/internal/repo"

	"github.com/redis/go-redis/v9"
)

type Worker struct {
	cfg   *config.Config
	repo  *repo.Postgres
	cache *cache.RedisClient
	stop  chan struct{}
	wg    sync.WaitGroup
}

func New(cfg *config.Config, r *repo.Postgres, c *cache.RedisClient) *Worker {
	return &Worker{cfg: cfg, repo: r, cache: c, stop: make(chan struct{})}
}

func (w *Worker) Start(ctx context.Context) {
	// ensure DB schema
	if err := w.repo.EnsureSchema(ctx); err != nil {
		log.Printf("schema ensure err: %v", err)
	}
	// start a short-period worker ticker
	ticker := time.NewTicker(2 * time.Second)
	w.wg.Add(1)
	// prefetch goroutine: refresh /api/usage/top cache periodically
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		pf := time.NewTicker(5 * time.Minute)
		defer pf.Stop()
		for {
			select {
			case <-pf.C:
				// fetch top clients and pre-populate cache
				ctx2, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				tops, err := w.repo.TopClients24h(ctx2, 3)
				cancel()
				if err != nil {
					log.Printf("prefetch top err: %v", err)
					continue
				}
				if err := w.cache.SetJSON(context.Background(), "usage:top", tops, time.Hour); err != nil {
					log.Printf("prefetch cache set err: %v", err)
				}
			case <-w.stop:
				return
			}
		}
	}()
	defer w.wg.Done()
	for {
		select {
		case <-ticker.C:
			w.flushOnce(ctx)
		case <-w.stop:
			ticker.Stop()
			return
		}
	}
}

func (w *Worker) Stop() {
	close(w.stop)
	w.wg.Wait()
}

func (w *Worker) flushOnce(ctx context.Context) {
	users, err := w.cache.ActiveUsers(ctx)
	if err != nil && err != redis.Nil {
		log.Printf("redis active users err: %v", err)
		return
	}
	for _, uid := range users {
		// pop batches until drained
		for {
			batch, err := w.cache.PopBatch(ctx, uid, 100)
			if err != nil {
				log.Printf("pop batch err: %v", err)
				break
			}
			if len(batch) == 0 {
				break
			}
			if err := w.repo.InsertActivities(ctx, batch); err != nil {
				log.Printf("db insert err: %v", err)
				break
			}
		}
	}
	// process logs
	clients, err := w.cache.ActiveClients(ctx)
	if err != nil && err != redis.Nil {
		log.Printf("redis active clients err: %v", err)
		return
	}
	for _, apiKey := range clients {
		for {
			logs, err := w.cache.PopLogBatch(ctx, apiKey, 200)
			if err != nil {
				log.Printf("pop log batch err: %v", err)
				break
			}
			if len(logs) == 0 {
				break
			}
			if err := w.repo.InsertLogs(ctx, logs); err != nil {
				log.Printf("db insert logs err: %v", err)
				break
			}
			// invalidate usage cache for affected clients and global top
			seen := map[string]struct{}{}
			for _, l := range logs {
				if l.ClientID != "" {
					seen[l.ClientID] = struct{}{}
				}
			}
			for cid := range seen {
				if err := w.cache.InvalidateUsageCache(ctx, cid); err != nil {
					log.Printf("cache invalidate err for %s: %v", cid, err)
				}
			}
		}
	}
}
