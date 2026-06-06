package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"juegoimpostor.local/backend/internal/config"
)

// Migrador minimal: aplica todos los .up.sql en orden alfabético dentro del directorio
// migrations/. Mantiene una tabla schema_migrations con los archivos ya aplicados.
func main() {
	dir := "migrations"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}

	cfg, err := config.Load("")
	if err != nil {
		fail("config: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	conn, err := pgx.Connect(ctx, cfg.Postgres.DSN())
	if err != nil {
		fail("connect: %v", err)
	}
	defer conn.Close(ctx)

	if _, err := conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
		    file TEXT PRIMARY KEY,
		    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`); err != nil {
		fail("init schema_migrations: %v", err)
	}

	files, err := os.ReadDir(dir)
	if err != nil {
		fail("read dir %s: %v", dir, err)
	}
	var ups []string
	for _, f := range files {
		if f.IsDir() {
			continue
		}
		if strings.HasSuffix(f.Name(), ".up.sql") {
			ups = append(ups, f.Name())
		}
	}
	sort.Strings(ups)

	for _, name := range ups {
		var applied bool
		err := conn.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE file = $1)`, name,
		).Scan(&applied)
		if err != nil {
			fail("check migration: %v", err)
		}
		if applied {
			fmt.Println("skip", name)
			continue
		}
		path := filepath.Join(dir, name)
		body, err := os.ReadFile(path)
		if err != nil {
			fail("read %s: %v", path, err)
		}
		tx, err := conn.Begin(ctx)
		if err != nil {
			fail("begin: %v", err)
		}
		if _, err := tx.Exec(ctx, string(body)); err != nil {
			_ = tx.Rollback(ctx)
			fail("apply %s: %v", name, err)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO schema_migrations(file) VALUES ($1)`, name); err != nil {
			_ = tx.Rollback(ctx)
			fail("record %s: %v", name, err)
		}
		if err := tx.Commit(ctx); err != nil {
			fail("commit %s: %v", name, err)
		}
		fmt.Println("apply", name)
	}
	fmt.Println("done")
	_ = errors.New
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
