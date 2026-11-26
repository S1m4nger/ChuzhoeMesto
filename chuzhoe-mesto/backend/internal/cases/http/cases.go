package caseshttp

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"chuzhoe-mesto/backend/internal/audit"
	"chuzhoe-mesto/backend/internal/cases"
	casespostgres "chuzhoe-mesto/backend/internal/cases/postgres"
	"chuzhoe-mesto/backend/internal/platform/httpapi"
	"chuzhoe-mesto/backend/internal/platform/validation"

	"github.com/jackc/pgx/v5"
)

func (s *Handler) createCase(w http.ResponseWriter, r *http.Request) {
	u, ok := s.auth.Reporter(w, r)
	if !ok {
		return
	}
	var in cases.DraftInput
	if !httpapi.Decode(w, r, &in) {
		return
	}
	if in.Revision != 0 || !in.Validate(time.Now()) {
		httpapi.Fail(w, r, 400, "invalid_input", "Проверьте вид обращения, номер, адрес, время, описание и координаты")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		httpapi.InternalError(w, r)
		return
	}
	defer tx.Rollback(r.Context())
	c, err := casespostgres.Create(r.Context(), tx, u.ID, in)
	if err == nil {
		err = casespostgres.AddEvent(r.Context(), tx, c.ID, u.ID, "created")
	}
	if err == nil {
		err = audit.RecordCase(r.Context(), tx, u.ID, "case.create", c.ID, httpapi.RequestID(r.Context()))
	}
	if err != nil || tx.Commit(r.Context()) != nil {
		httpapi.InternalError(w, r)
		return
	}
	httpapi.Respond(w, 201, map[string]any{"case": c})
}

func (s *Handler) listCases(w http.ResponseWriter, r *http.Request) {
	u, ok := s.auth.Reporter(w, r)
	if !ok {
		return
	}
	limit, offset := 20, 0
	for key := range r.URL.Query() {
		if key != "limit" && key != "offset" {
			httpapi.Fail(w, r, 400, "invalid_query", "Неизвестный параметр")
			return
		}
	}
	var err error
	if v := r.URL.Query().Get("limit"); v != "" {
		limit, err = strconv.Atoi(v)
		if err != nil {
			limit = 0
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		offset, err = strconv.Atoi(v)
		if err != nil {
			offset = -1
		}
	}
	if limit < 1 || limit > 100 || offset < 0 || offset > 10000 {
		httpapi.Fail(w, r, 400, "invalid_query", "Недопустимые параметры страницы")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		httpapi.InternalError(w, r)
		return
	}
	defer tx.Rollback(r.Context())
	items, err := casespostgres.ListOwned(r.Context(), tx, u.ID, limit+1, offset)
	if err != nil {
		httpapi.InternalError(w, r)
		return
	}
	var next *int
	if len(items) > limit {
		n := offset + limit
		next = &n
		items = items[:limit]
	}
	if audit.RecordCase(r.Context(), tx, u.ID, "case.list", "", httpapi.RequestID(r.Context())) != nil || tx.Commit(r.Context()) != nil {
		httpapi.InternalError(w, r)
		return
	}
	httpapi.Respond(w, 200, map[string]any{"items": items, "next_offset": next})
}

func (s *Handler) getCase(w http.ResponseWriter, r *http.Request) {
	u, ok := s.auth.Reporter(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !validation.ValidUUID(id) {
		httpapi.Fail(w, r, 404, "case_not_found", "Запись недоступна")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		httpapi.InternalError(w, r)
		return
	}
	defer tx.Rollback(r.Context())
	c, err := casespostgres.ReadOwned(r.Context(), tx, id, u.ID, false)
	if errors.Is(err, pgx.ErrNoRows) {
		httpapi.Fail(w, r, 404, "case_not_found", "Запись недоступна")
		return
	}
	if err != nil {
		httpapi.InternalError(w, r)
		return
	}
	if err = LoadEvidence(r.Context(), tx, &c); err != nil {
		httpapi.InternalError(w, r)
		return
	}
	if audit.RecordCase(r.Context(), tx, u.ID, "case.read", id, httpapi.RequestID(r.Context())) != nil || tx.Commit(r.Context()) != nil {
		httpapi.InternalError(w, r)
		return
	}
	httpapi.Respond(w, 200, map[string]any{"case": c})
}
