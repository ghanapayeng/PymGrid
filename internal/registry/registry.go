// Package registry tracks named workers using the controller database clock.
package registry

import (
	"context"
	"database/sql"
	"time"

	"github.com/ghanapayeng/PymGrid/internal/capacity"
)

const (
	Interval = 5 * time.Second
	Timeout  = 3 * Interval
)

type Store struct{ DB *sql.DB }

// Register preserves the UUID across reconnects. Draining workers stay draining.
func (s Store) Register(ctx context.Context, name string, offer capacity.Offer) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `INSERT INTO public.workers(name,status,last_heartbeat_at,cpu_cores,memory_bytes)
 VALUES ($1,'online',clock_timestamp(),NULLIF($2::integer,0),NULLIF($3::bigint,0))
 ON CONFLICT(name) DO UPDATE SET status='online',cpu_cores=excluded.cpu_cores,memory_bytes=excluded.memory_bytes,last_heartbeat_at=clock_timestamp()
 WHERE workers.status <> 'draining' RETURNING id`, name, offer.Cores, offer.Bytes).Scan(&id)
	return id, err
}

func (s Store) Heartbeat(ctx context.Context, id string, offer capacity.Offer) error {
	var ok bool
	return s.DB.QueryRowContext(ctx, `UPDATE public.workers SET cpu_cores=NULLIF($2::integer,0),memory_bytes=NULLIF($3::bigint,0),last_heartbeat_at=clock_timestamp()
 WHERE id=$1 AND status='online' RETURNING true`, id, offer.Cores, offer.Bytes).Scan(&ok)
}

func (s Store) Expire(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE public.workers SET status='offline',cpu_cores=NULL,memory_bytes=NULL
 WHERE status='online' AND (last_heartbeat_at IS NULL OR
 last_heartbeat_at < clock_timestamp()- $1 * interval '1 second')`, int(Timeout/time.Second))
	return err
}
