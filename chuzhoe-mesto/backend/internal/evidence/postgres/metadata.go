package postgres

import (
	"context"

	"chuzhoe-mesto/backend/internal/evidence"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func List(ctx context.Context, tx pgx.Tx, caseID string) ([]evidence.Metadata, error) {
	rows, err := tx.Query(ctx, `
		SELECT id::text,evidence_type,mime,byte_size,created_at,expires_at
		FROM evidence WHERE case_id=$1 ORDER BY created_at,id`, caseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]evidence.Metadata, 0)
	for rows.Next() {
		var item evidence.Metadata
		if err := rows.Scan(&item.ID, &item.Type, &item.MIME, &item.ByteSize, &item.CreatedAt, &item.ExpiresAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func LockReporterQuota(ctx context.Context, tx pgx.Tx, actorID string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, actorID)
	return err
}

func HasKind(ctx context.Context, tx pgx.Tx, caseID, kind string) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM evidence WHERE case_id=$1 AND evidence_type=$2)`,
		caseID, kind).Scan(&exists)
	return exists, err
}

func CountForReporter(ctx context.Context, tx pgx.Tx, actorID string) (int, error) {
	var count int
	err := tx.QueryRow(ctx, `SELECT count(*) FROM evidence e JOIN cases c ON c.id=e.case_id WHERE c.creator_id=$1`,
		actorID).Scan(&count)
	return count, err
}

type Upload struct {
	CaseID, Kind, OriginalKey, PreviewKey, SHA256, MIME string
	ByteSize, RetentionDays                             int
}

func Insert(ctx context.Context, tx pgx.Tx, photo Upload) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO evidence(case_id,evidence_type,private_object_key,preview_object_key,content_sha256,mime,byte_size,expires_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,now()+make_interval(days=>$8))`,
		photo.CaseID, photo.Kind, photo.OriginalKey, photo.PreviewKey, photo.SHA256, photo.MIME, photo.ByteSize, photo.RetentionDays)
	return err
}

func OwnedPreviewKey(ctx context.Context, tx pgx.Tx, evidenceID, caseID, actorID string) (string, error) {
	var key string
	err := tx.QueryRow(ctx, `
		SELECT e.preview_object_key FROM evidence e JOIN cases c ON c.id=e.case_id
		WHERE e.id=$1 AND c.id=$2 AND c.creator_id=$3 AND c.deleted_at IS NULL
			AND e.expires_at>now() AND e.preview_object_key IS NOT NULL`, evidenceID, caseID, actorID).Scan(&key)
	return key, err
}

func Keys(ctx context.Context, tx pgx.Tx, caseID, evidenceID string) ([]string, error) {
	var key string
	var preview *string
	err := tx.QueryRow(ctx, `SELECT private_object_key,preview_object_key FROM evidence WHERE id=$1 AND case_id=$2`,
		evidenceID, caseID).Scan(&key, &preview)
	if err != nil {
		return nil, err
	}
	keys := []string{key}
	if preview != nil {
		keys = append(keys, *preview)
	}
	return keys, nil
}

func Delete(ctx context.Context, tx pgx.Tx, caseID, evidenceID string) error {
	_, err := tx.Exec(ctx, `DELETE FROM evidence WHERE id=$1 AND case_id=$2`, evidenceID, caseID)
	return err
}

type executor interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func EnqueueDeletion(ctx context.Context, db executor, key string) error {
	_, err := db.Exec(ctx, `INSERT INTO object_deletions(object_key) VALUES($1) ON CONFLICT DO NOTHING`, key)
	return err
}

func FinishDeletion(ctx context.Context, db executor, key string) error {
	_, err := db.Exec(ctx, `DELETE FROM object_deletions WHERE object_key=$1`, key)
	return err
}
