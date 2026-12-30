// Package registry tracks named workers using the controller database clock.
package registry

import (
	"context"
	"database/sql"
	"time"
)

const (
	Interval = 5 * time.Second
	Timeout  = 3 * Interval
)

type Store struct{ DB *sql.DB }

// Register preserves the UUID across reconnects. Draining workers stay draining.
func (s Store) Register(ctx context.Context, name string) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `INSERT INTO public.workers(name,status,last_heartbeat_at)
 VALUES ($1,'online',clock_timestamp())
 ON CONFLICT(name) DO UPDATE SET status='online',last_heartbeat_at=clock_timestamp()
 WHERE workers.status <> 'draining' RETURNING id`, name).Scan(&id)
	return id, err
}

func (s Store) Heartbeat(ctx context.Context, id string) error {
	var ok bool
	return s.DB.QueryRowContext(ctx, `UPDATE public.workers SET last_heartbeat_at=clock_timestamp()
 WHERE id=$1 AND status='online' RETURNING true`, id).Scan(&ok)
}

func (s Store) Expire(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE public.workers SET status='offline'
 WHERE status='online' AND (last_heartbeat_at IS NULL OR
 last_heartbeat_at < clock_timestamp()- $1 * interval '1 second')`, int(Timeout/time.Second))
	return err
}
