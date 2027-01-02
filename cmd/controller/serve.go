package main

import (
	"context"
	"database/sql"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ghanapayeng/PymGrid/internal/api"
	"github.com/ghanapayeng/PymGrid/internal/database"
	"github.com/ghanapayeng/PymGrid/internal/jobs"
	"github.com/ghanapayeng/PymGrid/internal/pipeline"
	"github.com/ghanapayeng/PymGrid/internal/registry"
	"github.com/ghanapayeng/PymGrid/internal/rpc"
)

type postgres struct{ db *sql.DB }

func (p postgres) Ready(ctx context.Context) error {
	_, err := database.Check(ctx, p.db)
	return err
}

func (p postgres) Counts(ctx context.Context) (api.Counts, error) {
	var c api.Counts
	err := p.db.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM public.workers),
		(SELECT count(*) FROM public.jobs),
		(SELECT count(*) FROM public.tasks),
		(SELECT count(*) FROM public.attempts)`).Scan(&c.Workers, &c.Jobs, &c.Tasks, &c.Attempts)
	return c, err
}

func serve() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := database.Open(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	enabled := os.Getenv("PYMGRID_PIPELINE") == "1"
	var handlers []http.Handler
	if enabled {
		if err := pipeline.EnsureBucket(ctx); err != nil {
			return err
		}
		handlers = append(handlers, pipeline.Handler(db))
	}
	handler, err := api.New(postgres{db}, os.Getenv("PYMGRID_API_TOKEN"), handlers...)
	if err != nil {
		return err
	}
	s := &http.Server{Addr: "127.0.0.1:8080", Handler: handler, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 40 * time.Second, WriteTimeout: 40 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	httpListener, err := net.Listen("tcp", s.Addr)
	if err != nil {
		return err
	}
	defer httpListener.Close()
	listener, err := net.Listen("tcp", "127.0.0.1:50051")
	if err != nil {
		return err
	}
	defer listener.Close()
	store := registry.Store{DB: db}
	if err := store.Expire(ctx); err != nil {
		return err
	}
	workers := rpc.NewServer(store, os.Getenv("PYMGRID_API_TOKEN"))
	defer workers.Stop()
	done := make(chan error, 2)
	go func() { done <- workers.Serve(listener) }()
	go func() { done <- s.Serve(httpListener) }()
	log.Printf("PymGrid controller http://%s | worker gRPC %s", s.Addr, listener.Addr())
	if enabled {
		go pipeline.Run(ctx, db)
	}
	ticker := time.NewTicker(registry.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			sweep, cancel := context.WithTimeout(ctx, 3*time.Second)
			err := store.Expire(sweep)
			cancel()
			if err != nil && ctx.Err() == nil {
				log.Printf("worker expiry: %v", err)
			}
		case err := <-done:
			s.Close()
			return err
		case <-ctx.Done():
			workers.Stop()
			shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			return s.Shutdown(shutdown)
		}
	}
}

func (p postgres) Submit(ctx context.Context, r jobs.Request) (jobs.Result, error) {
	return jobs.Create(ctx, p.db, r)
}
