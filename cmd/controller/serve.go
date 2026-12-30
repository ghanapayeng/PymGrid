package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ghanapayeng/PymGrid/internal/api"
	"github.com/ghanapayeng/PymGrid/internal/database"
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
	handler, err := api.New(postgres{db}, os.Getenv("PYMGRID_API_TOKEN"))
	if err != nil {
		return err
	}
	s := &http.Server{Addr: "127.0.0.1:8080", Handler: handler, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	done := make(chan error, 1)
	go func() { done <- s.ListenAndServe() }()
	log.Printf("PymGrid controller http://%s", s.Addr)
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := s.Shutdown(shutdown); err != nil {
			return err
		}
		if err := <-done; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
