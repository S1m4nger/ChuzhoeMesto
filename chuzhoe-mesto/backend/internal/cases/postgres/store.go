package postgres

import (
	"context"
	"strings"

	"chuzhoe-mesto/backend/internal/cases"
	"chuzhoe-mesto/backend/internal/evidence"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const caseColumns = `id::text,plate_raw,address_raw,narrative,captured_at,case_status,created_at,revision,latitude::float8,longitude::float8,requires_vehicle_rear,report_type`

type scanner interface{ Scan(...any) error }

func scanCase(row scanner) (cases.Case, error) {
	var c cases.Case
	err := row.Scan(&c.ID, &c.PlateRaw, &c.AddressRaw, &c.Narrative, &c.CapturedAt, &c.Status, &c.CreatedAt, &c.Revision, &c.Latitude, &c.Longitude, &c.RequiresVehicleRear, &c.ReportType)
	c.Evidence = make([]evidence.Metadata, 0)
	return c, err
}
func ReadOwned(ctx context.Context, tx pgx.Tx, id, owner string, lock bool) (cases.Case, error) {
	query := `SELECT ` + caseColumns + ` FROM cases WHERE id=$1 AND creator_id=$2 AND deleted_at IS NULL`
	if lock {
		query += ` FOR UPDATE`
	}
	return scanCase(tx.QueryRow(ctx, query, id, owner))
}
func AddEvent(ctx context.Context, tx pgx.Tx, caseID, actorID, event string) error {
	_, err := tx.Exec(ctx, `INSERT INTO case_events(case_id,actor_id,event_type) VALUES($1,$2,$3)`, caseID, actorID, event)
	return err
}

func Create(ctx context.Context, tx pgx.Tx, owner string, in cases.DraftInput) (cases.Case, error) {
	return scanCase(tx.QueryRow(ctx, `INSERT INTO cases(creator_id,plate_raw,plate_normalized,address_raw,address_normalized,narrative,captured_at,latitude,longitude,report_type)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING `+caseColumns,
		owner, in.PlateRaw, cases.NormalizePlate(in.PlateRaw), in.AddressRaw, strings.ToLower(in.AddressRaw),
		in.Narrative, in.CapturedAt, in.Latitude, in.Longitude, in.EffectiveReportType()))
}

func UpdateDraft(ctx context.Context, tx pgx.Tx, id, owner string, in cases.DraftInput) (cases.Case, error) {
	return scanCase(tx.QueryRow(ctx, `UPDATE cases SET plate_raw=$3,plate_normalized=$4,address_raw=$5,address_normalized=$6,
		narrative=$7,captured_at=$8,latitude=$9,longitude=$10,revision=revision+1,updated_at=now()
		WHERE id=$1 AND creator_id=$2 RETURNING `+caseColumns,
		id, owner, in.PlateRaw, cases.NormalizePlate(in.PlateRaw), in.AddressRaw, strings.ToLower(in.AddressRaw),
		in.Narrative, in.CapturedAt, in.Latitude, in.Longitude))
}

func UpdateStatus(ctx context.Context, tx pgx.Tx, id, owner, status string) (cases.Case, error) {
	return scanCase(tx.QueryRow(ctx, `
		UPDATE cases SET case_status=$3, revision=revision+1, updated_at=now(),
			requires_vehicle_rear=requires_vehicle_rear OR ($3='ready' AND report_type=$4)
		WHERE id=$1 AND creator_id=$2 AND deleted_at IS NULL RETURNING `+caseColumns, id, owner, status, cases.AccessibleParking))
}

func ListOwned(ctx context.Context, tx pgx.Tx, owner string, limit, offset int) ([]cases.Case, error) {
	rows, err := tx.Query(ctx, `SELECT id::text,plate_raw,address_raw,narrative,captured_at,case_status,created_at,revision,
		NULL::float8,NULL::float8,requires_vehicle_rear,report_type FROM cases WHERE creator_id=$1 AND deleted_at IS NULL
		ORDER BY created_at DESC,id DESC LIMIT $2 OFFSET $3`, owner, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]cases.Case, 0)
	for rows.Next() {
		c, err := scanCase(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, c)
	}
	return items, rows.Err()
}

func ExistsOwned(ctx context.Context, db *pgxpool.Pool, id, owner string) (bool, error) {
	var exists bool
	err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM cases WHERE id=$1 AND creator_id=$2 AND deleted_at IS NULL)`,
		id, owner).Scan(&exists)
	return exists, err
}

func IncrementRevision(ctx context.Context, tx pgx.Tx, id string) error {
	_, err := tx.Exec(ctx, `UPDATE cases SET revision=revision+1,updated_at=now() WHERE id=$1`, id)
	return err
}
