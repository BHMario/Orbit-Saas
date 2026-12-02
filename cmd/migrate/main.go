package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/BHMario/orbit/db/migrations"
	"github.com/BHMario/orbit/internal/persistence"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "migrate error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	dsn := fs.String("dsn", os.Getenv("DATABASE_URL"), "PostgreSQL connection URL (defaults to DATABASE_URL)")
	timeout := fs.Duration("timeout", 30*time.Second, "command execution timeout")

	if err := fs.Parse(args); err != nil {
		return err
	}

	remaining := fs.Args()
	if len(remaining) == 0 {
		return fmt.Errorf("usage: migrate [-dsn URL] <up|down|status|version>")
	}

	cmd := remaining[0]
	switch cmd {
	case "up", "down", "status", "version":
	default:
		return fmt.Errorf("unknown subcommand %q (expected up, down, status, or version)", cmd)
	}

	if *dsn == "" {
		return fmt.Errorf("DATABASE_URL environment variable or -dsn flag is required")
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()

	pool, err := persistence.NewPool(ctx, persistence.PoolConfig{
		URL:            *dsn,
		MaxConns:       2,
		MinConns:       0,
		ConnectTimeout: 5 * time.Second,
	})
	if err != nil {
		return err
	}
	defer pool.Close()

	migrator, err := persistence.NewMigrator(pool, migrations.FS)
	if err != nil {
		return err
	}
	defer func() {
		_ = migrator.Close()
	}()

	switch cmd {
	case "up":
		results, err := migrator.Up(ctx)
		if err != nil {
			return err
		}
		if len(results) == 0 {
			fmt.Println("no pending migrations")
			return nil
		}
		for _, res := range results {
			fmt.Printf("applied %s (%s)\n", res.Source.Path, res.Duration.Round(time.Millisecond))
		}
	case "down":
		res, err := migrator.Down(ctx)
		if err != nil {
			return err
		}
		if res == nil || res.Source == nil {
			fmt.Println("no migrations to revert")
			return nil
		}
		fmt.Printf("reverted %s (%s)\n", res.Source.Path, res.Duration.Round(time.Millisecond))
	case "status":
		statuses, err := migrator.Status(ctx)
		if err != nil {
			return err
		}
		if len(statuses) == 0 {
			fmt.Println("no migrations found")
			return nil
		}
		for _, st := range statuses {
			appliedAt := "-"
			if !st.AppliedAt.IsZero() {
				appliedAt = st.AppliedAt.UTC().Format(time.RFC3339)
			}
			fmt.Printf("%-10s %5d  %-40s %s\n", st.State, st.Source.Version, st.Source.Path, appliedAt)
		}
	case "version":
		version, err := migrator.Version(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("current version: %d\n", version)
	default:
		return fmt.Errorf("unknown subcommand %q (expected up, down, status, or version)", cmd)
	}

	return nil
}
