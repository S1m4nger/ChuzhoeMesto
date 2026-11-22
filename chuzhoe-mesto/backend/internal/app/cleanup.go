package app

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// CleanupEvidence bounds each invocation to 100 expired rows, 1000 queued deletes,
// and 1000 scanned object names. Run repeatedly from a trusted scheduler.
// Only the object key and expiry metadata are used; no personal facts are logged.
func CleanupEvidence(ctx context.Context, db *pgxpool.Pool, store ObjectStore) error {
	if store == nil {
		return errors.New("storage is not configured")
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Mutations lock the case before touching evidence. Use the same order here.
	rows, err := tx.Query(ctx, `
		WITH candidates AS MATERIALIZED (
			SELECT id, case_id FROM evidence
			WHERE expires_at <= now() ORDER BY expires_at, id LIMIT 100
		), locked_cases AS MATERIALIZED (
			SELECT c.id FROM cases c
			WHERE c.id IN (SELECT case_id FROM candidates)
			ORDER BY c.id FOR UPDATE OF c SKIP LOCKED
		)
		SELECT e.id::text, e.case_id::text, e.private_object_key, e.preview_object_key
		FROM locked_cases c JOIN candidates x ON x.case_id = c.id
		JOIN evidence e ON e.id = x.id
		WHERE e.expires_at <= now() FOR UPDATE OF e SKIP LOCKED`)
	if err != nil {
		return err
	}
	type expired struct {
		id, caseID, key string
		preview         *string
	}
	records := make([]expired, 0)
	for rows.Next() {
		var e expired
		if err = rows.Scan(&e.id, &e.caseID, &e.key, &e.preview); err != nil {
			break
		}
		records = append(records, e)
	}
	rowErr := rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if rowErr != nil {
		return rowErr
	}
	for _, e := range records {
		keys := []string{e.key}
		if e.preview != nil {
			keys = append(keys, *e.preview)
		}
		for _, key := range keys {
			if _, err = tx.Exec(ctx, `INSERT INTO object_deletions(object_key) VALUES($1) ON CONFLICT DO NOTHING`, key); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, `DELETE FROM evidence WHERE id=$1`, e.id); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE cases SET revision=revision+1,updated_at=now() WHERE id=$1`, e.caseID); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO audit_events(action,target_kind,target_id) VALUES('evidence.expired','case',$1)`, e.caseID); err != nil {
			return err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	rows, err = db.Query(ctx, `SELECT object_key FROM object_deletions ORDER BY queued_at,object_key LIMIT 1000`)
	if err != nil {
		return err
	}
	keys := make([]string, 0)
	for rows.Next() {
		var key string
		if err = rows.Scan(&key); err != nil {
			break
		}
		keys = append(keys, key)
	}
	rowErr = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if rowErr != nil {
		return rowErr
	}
	var failed bool
	for _, key := range keys {
		// Defensive check also protects a queue entry left by an interrupted compensation.
		var referenced bool
		if err = db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM evidence WHERE private_object_key=$1 OR preview_object_key=$1)`, key).Scan(&referenced); err != nil {
			return err
		}
		if referenced {
			continue
		}
		if store.Delete(ctx, key) != nil {
			failed = true
			continue
		}
		if _, err = db.Exec(ctx, `DELETE FROM object_deletions WHERE object_key=$1`, key); err != nil {
			return err
		}
	}
	// Aged, immutable, random keys cannot belong to an in-flight (<60s) upload.
	// COMMIT-unknown uploads are retained unless the database proves no reference exists.
	var cursor string
	if _, err = db.Exec(ctx, `INSERT INTO maintenance_cursors(name) VALUES('evidence_orphans') ON CONFLICT DO NOTHING`); err != nil {
		return err
	}
	if err = db.QueryRow(ctx, `SELECT object_key FROM maintenance_cursors WHERE name='evidence_orphans'`).Scan(&cursor); err != nil {
		return err
	}
	orphans, next, err := store.Older(ctx, time.Now().Add(-24*time.Hour), cursor, 1000)
	if err != nil {
		return errors.New("orphan reconciliation failed")
	}
	for _, key := range orphans {
		var referenced bool
		if err = db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM evidence WHERE private_object_key=$1 OR preview_object_key=$1)`, key).Scan(&referenced); err != nil {
			return err
		}
		if !referenced && store.Delete(ctx, key) != nil {
			failed = true
		}
	}
	if !failed {
		if _, err = db.Exec(ctx, `UPDATE maintenance_cursors SET object_key=$1 WHERE name='evidence_orphans'`, next); err != nil {
			return err
		}
	}
	if failed {
		return errors.New("some objects remain queued; retry cleanup")
	}
	return nil
}
