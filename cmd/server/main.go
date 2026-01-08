package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"nextmedis/internal/cache"
	"nextmedis/internal/config"
	"nextmedis/internal/repo"
	"nextmedis/internal/server"
	"nextmedis/internal/worker"
)

func main() {
	ctx := context.Background()

	cfg := config.NewFromEnv()

	// init infra
	rdb := cache.NewRedis(cfg)
	defer rdb.Close()

	pg := repo.NewPostgresPool(cfg)
	defer pg.Close()

	// server
	srv := server.New(cfg, pg, rdb)

	// worker
	w := worker.New(cfg, pg, rdb)
	go w.Start(ctx)

	// run server
	go func() {
		if err := srv.Listen(cfg.Port); err != nil {
			log.Fatalf("server error: %v", err)
		}
	}()

	// graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("shutting down...")
	shutdownCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	srv.Shutdown(shutdownCtx)
	w.Stop()
}
