// Package migrations applies explicitly invoked, transactional versioned migrations.
package migrations

import (
	"context"
	"embed"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

const Latest = 5

//go:embed *.sql
var files embed.FS
var names = map[int]string{
	1: "001_initial",
	2: "002_evidence",
	3: "003_vehicle_rear",
	4: "004_admin_plate_search",
	5: "005_report_type",
}

// Run applies all pending migrations with up, or reverses only the latest applied migration with down.
func Run(ctx context.Context, db *pgxpool.Pool, direction string) error {
	if direction != "up" && direction != "down" {
		return fmt.Errorf("expected up or down")
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(824552031)`); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations(version integer PRIMARY KEY)`); err != nil {
		return err
	}
	var version int
	if err = tx.QueryRow(ctx, `SELECT coalesce(max(version),0) FROM schema_migrations`).Scan(&version); err != nil {
		return err
	}
	if version > Latest {
		return fmt.Errorf("database schema is newer than this binary")
	}
	start, end, step := version+1, Latest, 1
	if direction == "down" {
		start, end, step = version, version, -1
	}
	if start == 0 {
		return tx.Commit(ctx)
	}
	for v := start; (step == 1 && v <= end) || (step == -1 && v >= end); v += step {
		sql, e := files.ReadFile(names[v] + "." + direction + ".sql")
		if e != nil {
			return e
		}
		if _, err = tx.Exec(ctx, string(sql)); err != nil {
			return err
		}
		if direction == "up" {
			_, err = tx.Exec(ctx, `INSERT INTO schema_migrations(version) VALUES($1)`, v)
		} else {
			_, err = tx.Exec(ctx, `DELETE FROM schema_migrations WHERE version=$1`, v)
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
