package registry

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/ghanapayeng/PymGrid/internal/capacity"
	"os"
	"testing"
	"time"

	"github.com/ghanapayeng/PymGrid/internal/database"
)

func TestLifecycle(t *testing.T) {
	if os.Getenv("PYMGRID_TEST_DB") != "1" {
		t.Skip("requires isolated migrated PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := database.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := Store{db}
	name := fmt.Sprintf("test-%d", time.Now().UnixNano())
	id, err := s.Register(ctx, name, capacity.Offer{Cores: 2, Bytes: 1024})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DELETE FROM public.workers WHERE id=$1", id)
	if err = s.Heartbeat(ctx, id, capacity.Offer{Cores: 1, Bytes: 512}); err != nil {
		t.Fatal(err)
	}
	var ok bool
	if err = db.QueryRowContext(ctx, "SELECT cpu_cores=1 AND memory_bytes=512 FROM workers WHERE id=$1", id).Scan(&ok); err != nil || !ok {
		t.Fatalf("capacity update: %v", err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE public.workers SET last_heartbeat_at=now()-interval '1 minute' WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	if err = s.Expire(ctx); err != nil {
		t.Fatal(err)
	}
	if err = s.Heartbeat(ctx, id, capacity.Offer{Cores: 1, Bytes: 512}); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expired heartbeat: %v", err)
	}
	if again, err := s.Register(ctx, name, capacity.Offer{Cores: 2, Bytes: 1024}); err != nil || again != id {
		t.Fatalf("reconnect: %q %v", again, err)
	}
}
