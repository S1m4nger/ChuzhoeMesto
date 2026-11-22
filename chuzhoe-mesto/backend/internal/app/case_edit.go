package app

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type caseInput struct {
	PlateRaw   string    `json:"plate_raw"`
	AddressRaw string    `json:"address_raw"`
	Narrative  string    `json:"narrative"`
	CapturedAt time.Time `json:"captured_at"`
	Latitude   *float64  `json:"latitude"`
	Longitude  *float64  `json:"longitude"`
	Revision   int       `json:"revision"`
}

func (in *caseInput) valid() bool {
	in.PlateRaw = strings.TrimSpace(in.PlateRaw)
	in.AddressRaw = strings.TrimSpace(in.AddressRaw)
	if !validText(in.PlateRaw, 1, 20) || normalizePlate(in.PlateRaw) == "" || !validText(in.AddressRaw, 1, 500) || !validText(in.Narrative, 0, 4000) || in.CapturedAt.IsZero() || in.CapturedAt.After(time.Now().Add(5*time.Minute)) {
		return false
	}
	if (in.Latitude == nil) != (in.Longitude == nil) {
		return false
	}
	if in.Latitude != nil {
		if math.IsNaN(*in.Latitude) || math.IsInf(*in.Latitude, 0) || math.IsNaN(*in.Longitude) || math.IsInf(*in.Longitude, 0) || *in.Latitude < -90 || *in.Latitude > 90 || *in.Longitude < -180 || *in.Longitude > 180 {
			return false
		}
	}
	return true
}

const caseSelect = `id::text,plate_raw,address_raw,narrative,captured_at,case_status,created_at,revision,latitude::float8,longitude::float8`

type scanner interface{ Scan(...any) error }

func scanCase(row scanner) (Case, error) {
	var c Case
	err := row.Scan(&c.ID, &c.PlateRaw, &c.AddressRaw, &c.Narrative, &c.CapturedAt, &c.Status, &c.CreatedAt, &c.Revision, &c.Latitude, &c.Longitude)
	c.Evidence = make([]Evidence, 0)
	return c, err
}
func readCase(ctx context.Context, tx pgx.Tx, id, owner string, lock bool) (Case, error) {
	query := `SELECT ` + caseSelect + ` FROM cases WHERE id=$1 AND creator_id=$2 AND deleted_at IS NULL`
	if lock {
		query += ` FOR UPDATE`
	}
	return scanCase(tx.QueryRow(ctx, query, id, owner))
}
func caseError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, r, 404, "case_not_found", "Запись недоступна")
	} else {
		internal(w, r)
	}
}
func editable(w http.ResponseWriter, r *http.Request, c Case, revision int) bool {
	if c.Status != "draft" {
		fail(w, r, 409, "case_not_editable", "Черновик больше нельзя изменять")
		return false
	}
	if revision < 1 || c.Revision != revision {
		fail(w, r, 409, "revision_conflict", "Черновик изменился. Обновите страницу и проверьте данные")
		return false
	}
	return true
}
func addCaseEvent(ctx context.Context, tx pgx.Tx, c Case, u User, event string) error {
	_, err := tx.Exec(ctx, `INSERT INTO case_events(case_id,actor_id,event_type) VALUES($1,$2,$3)`, c.ID, u.ID, event)
	return err
}
func (s *Server) patchCase(w http.ResponseWriter, r *http.Request) {
	u, ok := s.actor(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !validUUID(id) {
		fail(w, r, 404, "case_not_found", "Запись недоступна")
		return
	}
	var in caseInput
	if !decode(w, r, &in) {
		return
	}
	if !in.valid() {
		fail(w, r, 400, "invalid_input", "Проверьте номер, адрес, время, описание и координаты")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		internal(w, r)
		return
	}
	defer tx.Rollback(r.Context())
	c, err := readCase(r.Context(), tx, id, u.ID, true)
	if err != nil {
		caseError(w, r, err)
		return
	}
	if !editable(w, r, c, in.Revision) {
		return
	}
	c, err = scanCase(tx.QueryRow(r.Context(), `UPDATE cases SET plate_raw=$3,plate_normalized=$4,address_raw=$5,address_normalized=$6,narrative=$7,captured_at=$8,latitude=$9,longitude=$10,revision=revision+1,updated_at=now() WHERE id=$1 AND creator_id=$2 RETURNING `+caseSelect, id, u.ID, in.PlateRaw, normalizePlate(in.PlateRaw), in.AddressRaw, strings.ToLower(in.AddressRaw), in.Narrative, in.CapturedAt, in.Latitude, in.Longitude))
	if err == nil {
		err = loadEvidence(r.Context(), tx, &c)
	}
	if err == nil {
		err = addCaseEvent(r.Context(), tx, c, u, "updated")
	}
	if err == nil {
		err = audit(r.Context(), tx, u, "case.update", id, r.Context().Value(requestKey{}).(string))
	}
	if err != nil || tx.Commit(r.Context()) != nil {
		internal(w, r)
		return
	}
	respond(w, 200, map[string]any{"case": c})
}
