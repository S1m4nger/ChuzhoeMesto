package caseshttp

import (
	"errors"
	"net/http"
	"time"

	"chuzhoe-mesto/backend/internal/audit"
	"chuzhoe-mesto/backend/internal/cases"
	casespostgres "chuzhoe-mesto/backend/internal/cases/postgres"
	"chuzhoe-mesto/backend/internal/platform/httpapi"
	"chuzhoe-mesto/backend/internal/platform/validation"

	"github.com/jackc/pgx/v5"
)

func WriteCaseError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		httpapi.Fail(w, r, 404, "case_not_found", "Запись недоступна")
	} else {
		httpapi.InternalError(w, r)
	}
}
func RequireEditable(w http.ResponseWriter, r *http.Request, c cases.Case, revision int) bool {
	if c.Status != cases.Draft {
		httpapi.Fail(w, r, 409, "case_not_editable", "Черновик больше нельзя изменять")
		return false
	}
	if !cases.CurrentRevision(c.Revision, revision) {
		httpapi.Fail(w, r, 409, "revision_conflict", "Черновик изменился. Обновите страницу и проверьте данные")
		return false
	}
	return true
}
func (s *Handler) patchCase(w http.ResponseWriter, r *http.Request) {
	u, ok := s.auth.Reporter(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !validation.ValidUUID(id) {
		httpapi.Fail(w, r, 404, "case_not_found", "Запись недоступна")
		return
	}
	var in cases.DraftInput
	if !httpapi.Decode(w, r, &in) {
		return
	}
	if !in.Validate(time.Now()) {
		httpapi.Fail(w, r, 400, "invalid_input", "Проверьте вид обращения, номер, адрес, время, описание и координаты")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		httpapi.InternalError(w, r)
		return
	}
	defer tx.Rollback(r.Context())
	c, err := casespostgres.ReadOwned(r.Context(), tx, id, u.ID, true)
	if err != nil {
		WriteCaseError(w, r, err)
		return
	}
	if !RequireEditable(w, r, c, in.Revision) {
		return
	}
	if in.ReportType != nil && *in.ReportType != c.ReportType {
		httpapi.Fail(w, r, 400, "report_type_immutable", "Вид обращения задаётся при создании черновика")
		return
	}
	c, err = casespostgres.UpdateDraft(r.Context(), tx, id, u.ID, in)
	if err == nil {
		err = LoadEvidence(r.Context(), tx, &c)
	}
	if err == nil {
		err = casespostgres.AddEvent(r.Context(), tx, c.ID, u.ID, "updated")
	}
	if err == nil {
		err = audit.RecordCase(r.Context(), tx, u.ID, "case.update", id, httpapi.RequestID(r.Context()))
	}
	if err != nil || tx.Commit(r.Context()) != nil {
		httpapi.InternalError(w, r)
		return
	}
	httpapi.Respond(w, 200, map[string]any{"case": c})
}
