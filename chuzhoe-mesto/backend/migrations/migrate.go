// Package migrations applies the explicitly invoked, transactional schema migration.
package migrations

import (
	"context"
	"embed"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed *.sql
var files embed.FS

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
	var applied bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=1)`).Scan(&applied); err != nil {
		return err
	}
	if direction == "up" && !applied || direction == "down" && applied {
		sql, e := files.ReadFile("001_initial." + direction + ".sql")
		if e != nil {
			return e
		}
		if _, err = tx.Exec(ctx, string(sql)); err != nil {
			return err
		}
		if direction == "up" {
			_, err = tx.Exec(ctx, `INSERT INTO schema_migrations VALUES(1)`)
		} else {
			_, err = tx.Exec(ctx, `DELETE FROM schema_migrations WHERE version=1`)
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
