// Package database connects the controller to PostgreSQL.
package database

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"os"

	_ "github.com/lib/pq"
)

//go:embed 001_initial.sql
var initial string

//go:embed 002_pipeline.sql
var pipeline string

// Open uses libpq environment variables. Default to the laptop's local server.
func Open(ctx context.Context) (*sql.DB, error) {
	dsn := ""
	for _, setting := range [][2]string{
		{"PGHOST", "host=127.0.0.1"}, {"PGPORT", "port=5432"},
		{"PGUSER", "user=postgres"}, {"PGDATABASE", "dbname=pymgrid"},
	} {
		if os.Getenv(setting[0]) == "" {
			dsn += " " + setting[1]
		}
	}
	host := os.Getenv("PGHOST")
	if os.Getenv("PGSSLMODE") == "" && (host == "" || host == "localhost" || host == "127.0.0.1" || host == "::1") {
		dsn += " sslmode=disable"
	}
	db, err := sql.Open("postgres", dsn+" connect_timeout=5")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(5)
	if err = db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func Migrate(ctx context.Context, db *sql.DB) error {
	// Keep the SQL runnable through psql as well. Roll back on the same
	// connection if a statement fails inside the script's transaction.
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, initial+"\n"+pipeline); err != nil {
		conn.ExecContext(context.Background(), "ROLLBACK")
		return fmt.Errorf("migration: %w", err)
	}
	return nil
}

func Check(ctx context.Context, db *sql.DB) (string, error) {
	var name, user string
	err := db.QueryRowContext(ctx, `SELECT current_database(),current_user
 FROM public.pymgrid_migrations WHERE version=2
 AND to_regclass('public.workers') IS NOT NULL
 AND to_regclass('public.jobs') IS NOT NULL
 AND to_regclass('public.tasks') IS NOT NULL
 AND to_regclass('public.attempts') IS NOT NULL`).Scan(&name, &user)
	if err != nil {
		return "", fmt.Errorf("check schema (run controller migrate): %w", err)
	}
	return fmt.Sprintf("Connected to %s as %s. Pipeline schema verified.", name, user), nil
}
