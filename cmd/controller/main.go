package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/ghanapayeng/PymGrid/internal/command"
	"github.com/ghanapayeng/PymGrid/internal/database"
)

func main() {
	args := os.Args[1:]
	if len(args) == 1 && args[0] == "serve" {
		if err := serve(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(args) == 1 && (args[0] == "migrate" || args[0] == "db-check") {
		if err := runDB(args[0]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(os.Stderr, "Commands: controller serve | controller migrate | controller db-check")
	}
	os.Exit(command.Run("controller", args, os.Stdout, os.Stderr))
}

func runDB(action string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Open(ctx)
	if err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	defer db.Close()
	if action == "migrate" {
		if err := database.Migrate(ctx, db); err != nil {
			return err
		}
	}
	msg, err := database.Check(ctx, db)
	if err == nil {
		fmt.Println(msg)
	}
	return err
}
