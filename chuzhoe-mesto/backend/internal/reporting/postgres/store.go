package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"chuzhoe-mesto/backend/internal/cases"
	"chuzhoe-mesto/backend/internal/reporting"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Store {
	return &Store{db: db}
}

const accessQuery = `SELECT EXISTS(
	SELECT 1
	FROM user_roles AS role
	JOIN users AS actor ON actor.id = role.user_id
	WHERE role.user_id = $1 AND role.role = 'admin' AND role.scope_code = 'global'
		AND actor.account_state = 'active'
)`

func (s *Store) HasAccess(ctx context.Context, actorID string) (bool, error) {
	var allowed bool
	err := s.db.QueryRow(ctx, accessQuery, actorID).Scan(&allowed)
	return allowed, err
}

func (s *Store) Statistics(ctx context.Context, actorID, requestID string, filter reporting.Filter) (reporting.Statistics, error) {
	var result reporting.Statistics
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return result, fmt.Errorf("begin statistics read: %w", err)
	}
	defer tx.Rollback(ctx)

	var allowed bool
	if err = tx.QueryRow(ctx, accessQuery, actorID).Scan(&allowed); err != nil {
		return result, fmt.Errorf("authorize statistics read: %w", err)
	}
	if !allowed {
		return result, reporting.ErrForbidden
	}

	var latitude, longitude, radius any
	if circle, ok := filter.Circle(); ok {
		latitude, longitude, radius = circle.Latitude, circle.Longitude, float64(circle.RadiusM)
	}
	var byStatus, byDay []byte
	err = tx.QueryRow(ctx, statisticsQuery, filter.Start(), filter.End(), filter.Address(), latitude, longitude, radius).Scan(
		&result.RegisteredUsers, &result.ActiveReporters, &result.Cases,
		&result.MarkedVehicles, &result.SentCases, &result.SentVehicles,
		&result.Addresses, &result.CasesWithCoordinates, &byStatus, &byDay,
	)
	if err != nil {
		return reporting.Statistics{}, fmt.Errorf("read statistics: %w", err)
	}
	if err = json.Unmarshal(byStatus, &result.ByStatus); err != nil {
		return reporting.Statistics{}, fmt.Errorf("decode statistics by status: %w", err)
	}
	if err = json.Unmarshal(byDay, &result.ByDay); err != nil {
		return reporting.Statistics{}, fmt.Errorf("decode statistics by day: %w", err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO audit_events(actor_id,action,target_kind,access_reason,request_id)
		VALUES($1,'admin.statistics','statistics',$2,$3)`, actorID, filter.Reason(), requestID)
	if err != nil {
		return reporting.Statistics{}, fmt.Errorf("audit statistics read: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return reporting.Statistics{}, fmt.Errorf("commit statistics read: %w", err)
	}
	return result, nil
}

// Dates identify the cohort by case creation time. A sent case is a reporter
// assertion, preserved after archiving by the existing case history.
const statisticsQuery = `
WITH matched AS MATERIALIZED (
	SELECT c.creator_id, c.plate_normalized, c.case_status, c.created_at,
		COALESCE(NULLIF(c.address_normalized, ''), lower(btrim(c.address_raw))) AS address,
		c.latitude IS NOT NULL AND c.longitude IS NOT NULL AS coordinates_present,
		c.case_status IN ('` + cases.Submitted + `', '` + cases.ResponseRecorded + `') OR (
			c.case_status = 'archived' AND EXISTS (
				SELECT 1 FROM case_events AS event
				WHERE event.case_id = c.id
					AND event.event_type IN ('` + cases.Submitted + `', '` + cases.ResponseRecorded + `')
			)
		) AS sent
	FROM cases AS c
	WHERE c.deleted_at IS NULL AND c.created_at >= $1::timestamptz AND c.created_at < $2::timestamptz
		AND ($3::text = '' OR strpos(COALESCE(NULLIF(c.address_normalized, ''), lower(btrim(c.address_raw))), $3) > 0)
		AND ($6::double precision IS NULL OR (
			c.latitude IS NOT NULL AND c.longitude IS NOT NULL
			AND 2 * 6371008.8 * asin(sqrt(least(1.0,
				power(sin(radians((c.latitude::double precision - $4::double precision) / 2)), 2)
				+ cos(radians(c.latitude::double precision)) * cos(radians($4))
				* power(sin(radians((c.longitude::double precision - $5::double precision) / 2)), 2)
			))) <= $6
		))
),
status_counts AS (
	SELECT case_status, count(*) AS cases FROM matched GROUP BY case_status
),
day_counts AS (
	SELECT (created_at AT TIME ZONE 'UTC')::date AS day, count(*) AS cases,
		count(*) FILTER (WHERE sent) AS sent_cases
	FROM matched GROUP BY day
),
window_dates AS (
	SELECT ($1 AT TIME ZONE 'UTC')::date AS first_day, ($2 AT TIME ZONE 'UTC')::date AS end_day
)
SELECT (
		SELECT count(*) FROM users AS u JOIN user_roles AS role ON role.user_id = u.id
		WHERE role.role = 'reporter' AND role.scope_code = 'self'
			AND u.created_at >= $1 AND u.created_at < $2
	),
	count(DISTINCT creator_id), count(*), count(DISTINCT NULLIF(plate_normalized, '')),
	count(*) FILTER (WHERE sent), count(DISTINCT NULLIF(plate_normalized, '')) FILTER (WHERE sent),
	count(DISTINCT NULLIF(address, '')), count(*) FILTER (WHERE coordinates_present),
	(
		SELECT jsonb_agg(jsonb_build_object('status', names.status, 'cases', COALESCE(t.cases, 0)) ORDER BY names.position)
		FROM (VALUES ('` + cases.Draft + `',1), ('` + cases.Ready + `',2), ('` + cases.Submitted + `',3),
			('` + cases.ResponseRecorded + `',4), ('archived',5)) AS names(status,position)
		LEFT JOIN status_counts AS t ON t.case_status = names.status
	),
	(
		SELECT jsonb_agg(jsonb_build_object(
			'date', to_char(d.first_day + days.n, 'YYYY-MM-DD'),
			'cases', COALESCE(t.cases, 0), 'sent_cases', COALESCE(t.sent_cases, 0)
		) ORDER BY days.n)
		FROM window_dates AS d
		CROSS JOIN LATERAL generate_series(0, d.end_day - d.first_day - 1) AS days(n)
		LEFT JOIN day_counts AS t ON t.day = d.first_day + days.n
	)
FROM matched
`
