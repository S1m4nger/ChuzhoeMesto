package postgres

import (
	"context"
	"fmt"

	"chuzhoe-mesto/backend/internal/reporting"
	"github.com/jackc/pgx/v5"
)

func (s *Store) Search(ctx context.Context, actorID, requestID string, filter reporting.SearchFilter) (reporting.SearchResults, error) {
	var result reporting.SearchResults
	if filter.Reason() == "" {
		return result, reporting.ErrInvalidSearch
	}
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return result, fmt.Errorf("begin admin search: %w", err)
	}
	defer tx.Rollback(ctx)

	var allowed bool
	if err = tx.QueryRow(ctx, accessQuery, actorID).Scan(&allowed); err != nil {
		return result, fmt.Errorf("authorize admin search: %w", err)
	}
	if !allowed {
		return result, reporting.ErrForbidden
	}

	result.Users = []reporting.SearchUser{}
	if filter.UserID() != "" || filter.Name() != "" {
		result.Users, err = searchUsers(ctx, tx, filter)
		if err != nil {
			return reporting.SearchResults{}, fmt.Errorf("find users: %w", err)
		}
		if len(result.Users) > reporting.SearchLimit {
			result.Users = result.Users[:reporting.SearchLimit]
			result.UsersTruncated = true
		}
	}
	result.Cases, err = searchCases(ctx, tx, filter)
	if err != nil {
		return reporting.SearchResults{}, fmt.Errorf("find cases: %w", err)
	}
	if len(result.Cases) > reporting.SearchLimit {
		result.Cases = result.Cases[:reporting.SearchLimit]
		result.CasesTruncated = true
	}

	// The reason is supplied for case handling. Search text and private row data
	// are deliberately kept out of the audit record.
	_, err = tx.Exec(ctx, `INSERT INTO audit_events(actor_id,action,target_kind,access_reason,request_id)
		VALUES($1,'admin.search','search',$2,$3)`, actorID, filter.Reason(), requestID)
	if err != nil {
		return reporting.SearchResults{}, fmt.Errorf("audit admin search: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return reporting.SearchResults{}, fmt.Errorf("commit admin search: %w", err)
	}
	return result, nil
}

const nameMatches = `strpos(lower(u.display_name), lower($2::text)) > 0`

func searchUsers(ctx context.Context, tx pgx.Tx, filter reporting.SearchFilter) ([]reporting.SearchUser, error) {
	rows, err := tx.Query(ctx, `
		SELECT u.id::text, u.display_name FROM users u
		WHERE u.id = NULLIF($1, '')::uuid OR ($2::text <> '' AND `+nameMatches+`)
		ORDER BY u.created_at DESC, u.id DESC LIMIT $3`,
		filter.UserID(), filter.Name(), reporting.SearchLimit+1)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[reporting.SearchUser])
}

// Keep the plate expression in sync with the index in migration 004. It
// equates visual Latin/Cyrillic variants for lookup and leaves stored numbers alone.
const canonicalPlate = `translate(c.plate_normalized, 'ABEKMHOPCTYX', 'АВЕКМНОРСТУХ')`

func searchCases(ctx context.Context, tx pgx.Tx, filter reporting.SearchFilter) ([]reporting.SearchCase, error) {
	rows, err := tx.Query(ctx, `
		SELECT c.id::text, c.creator_id::text, u.display_name, c.plate_normalized, c.case_status, c.created_at
		FROM cases c JOIN users u ON u.id = c.creator_id
		WHERE c.deleted_at IS NULL
			AND ($1::text = '' OR c.creator_id = NULLIF($1, '')::uuid)
			AND ($2::text = '' OR `+nameMatches+`)
			AND ($3::text = '' OR `+canonicalPlate+` = translate($3, 'ABEKMHOPCTYX', 'АВЕКМНОРСТУХ'))
		ORDER BY c.created_at DESC, c.id DESC LIMIT $4`,
		filter.UserID(), filter.Name(), filter.Plate(), reporting.SearchLimit+1)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[reporting.SearchCase])
}
