package complainthttp

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"chuzhoe-mesto/backend/internal/audit"
	"chuzhoe-mesto/backend/internal/cases"
	"chuzhoe-mesto/backend/internal/cases/http"
	casespostgres "chuzhoe-mesto/backend/internal/cases/postgres"
	"chuzhoe-mesto/backend/internal/complaint"
	complaintpostgres "chuzhoe-mesto/backend/internal/complaint/postgres"
	"chuzhoe-mesto/backend/internal/identity"
	"chuzhoe-mesto/backend/internal/platform/httpapi"
	"chuzhoe-mesto/backend/internal/platform/validation"

	"github.com/jackc/pgx/v5"
)

func (s *Handler) ownedSubmissionCase(w http.ResponseWriter, r *http.Request, u identity.User, lock bool) (pgx.Tx, cases.Case, bool) {
	id := r.PathValue("id")
	if !validation.ValidUUID(id) {
		httpapi.Fail(w, r, 404, "case_not_found", "Запись недоступна")
		return nil, cases.Case{}, false
	}
	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		httpapi.InternalError(w, r)
		return nil, cases.Case{}, false
	}
	c, err := casespostgres.ReadOwned(ctx, tx, id, u.ID, lock)
	if err != nil {
		_ = tx.Rollback(ctx)
		caseshttp.WriteCaseError(w, r, err)
		return nil, cases.Case{}, false
	}
	return tx, c, true
}

func (s *Handler) submissionPreview(w http.ResponseWriter, r *http.Request) {
	u, ok := s.auth.Reporter(w, r)
	if !ok {
		return
	}
	tx, c, ok := s.ownedSubmissionCase(w, r, u, false)
	if !ok {
		return
	}
	ctx := r.Context()
	defer tx.Rollback(ctx)
	photos, err := complaintpostgres.LivePhotos(ctx, tx, c)
	if err == nil {
		err = audit.RecordCase(ctx, tx, u.ID, "case.submission_preview", c.ID, httpapi.RequestID(r.Context()))
	}
	if err != nil || tx.Commit(ctx) != nil {
		httpapi.InternalError(w, r)
		return
	}
	httpapi.Respond(w, 200, map[string]any{"text": complaint.Text(c, photos), "missing": complaint.Missing(c, photos), "revision": c.Revision})
}

func (s *Handler) finalizeCase(w http.ResponseWriter, r *http.Request) {
	u, ok := s.auth.Reporter(w, r)
	if !ok {
		return
	}
	var input struct {
		Revision  int  `json:"revision"`
		Confirmed bool `json:"confirmed"`
	}
	if !httpapi.Decode(w, r, &input) {
		return
	}
	if !s.acquirePackageCapacity(w, r, u) {
		return
	}
	defer func() { <-s.archives }()
	tx, c, ok := s.ownedSubmissionCase(w, r, u, true)
	if !ok {
		return
	}
	ctx := r.Context()
	defer tx.Rollback(ctx)
	if !input.Confirmed {
		httpapi.Fail(w, r, 400, "confirmation_required", "Проверьте и подтвердите сведения обращения")
		return
	}
	if !caseshttp.RequireEditable(w, r, c, input.Revision) {
		return
	}
	photos, err := complaintpostgres.LivePhotos(ctx, tx, c)
	if err != nil {
		httpapi.InternalError(w, r)
		return
	}
	if len(complaint.Missing(c, photos)) != 0 {
		httpapi.Fail(w, r, 409, "case_incomplete", "Заполните обязательные поля и добавьте нужные фотографии")
		return
	}
	if s.storage == nil {
		httpapi.Fail(w, r, 503, "storage_unavailable", "Хранилище фотографий недоступно")
		return
	}
	for _, photo := range photos {
		if _, err := complaint.ReadPhoto(ctx, s.storage, photo); err != nil {
			httpapi.Fail(w, r, 503, "package_unavailable", "Не удалось проверить фотографии. Попробуйте позже")
			return
		}
	}
	if !complaint.PhotosUnexpired(photos) {
		httpapi.Fail(w, r, 409, "case_incomplete", "Обновите фотографии с истекшим сроком хранения")
		return
	}
	saveSubmissionStatus(w, r, tx, c, u, cases.Ready, "finalized", "case.finalize")
}

func (s *Handler) recordSubmissionStatus(w http.ResponseWriter, r *http.Request) {
	u, ok := s.auth.Reporter(w, r)
	if !ok {
		return
	}
	var input struct {
		Revision int    `json:"revision"`
		Status   string `json:"status"`
	}
	if !httpapi.Decode(w, r, &input) {
		return
	}
	tx, c, ok := s.ownedSubmissionCase(w, r, u, true)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	if !cases.IsSubmissionMark(input.Status) {
		httpapi.Fail(w, r, 400, "invalid_submission_status", "Неизвестная отметка о подаче обращения")
		return
	}
	if !cases.CurrentRevision(c.Revision, input.Revision) {
		httpapi.Fail(w, r, 409, "revision_conflict", "Обращение изменилось. Обновите страницу и проверьте данные")
		return
	}
	if !cases.CanRecordSubmissionMark(c.Status, input.Status) {
		httpapi.Fail(w, r, 409, "invalid_submission_transition", "Эта отметка недоступна на текущем этапе")
		return
	}
	saveSubmissionStatus(w, r, tx, c, u, input.Status, input.Status, "case.submission_status")
}

func saveSubmissionStatus(w http.ResponseWriter, r *http.Request, tx pgx.Tx, c cases.Case, u identity.User, status, event, action string) {
	ctx := r.Context()
	updated, err := casespostgres.UpdateStatus(ctx, tx, c.ID, u.ID, status)
	if err == nil {
		err = caseshttp.LoadEvidence(ctx, tx, &updated)
	}
	if err == nil {
		err = casespostgres.AddEvent(ctx, tx, updated.ID, u.ID, event)
	}
	if err == nil {
		err = audit.RecordCase(ctx, tx, u.ID, action, updated.ID, httpapi.RequestID(r.Context()))
	}
	if err != nil || tx.Commit(ctx) != nil {
		httpapi.InternalError(w, r)
		return
	}
	httpapi.Respond(w, 200, map[string]cases.Case{"case": updated})
}

func (s *Handler) acquirePackageCapacity(w http.ResponseWriter, r *http.Request, u identity.User) bool {
	if !s.downloads.AllowN(u.ID, time.Now(), 6) {
		w.Header().Set("Retry-After", "60")
		httpapi.Fail(w, r, 429, "rate_limited", "Повторите попытку через минуту")
		return false
	}
	select {
	case s.archives <- struct{}{}:
		return true
	default:
		w.Header().Set("Retry-After", "2")
		httpapi.Fail(w, r, 429, "packages_busy", "Сервис занят. Повторите попытку")
		return false
	}
}

func (s *Handler) downloadPackage(w http.ResponseWriter, r *http.Request) {
	u, ok := s.auth.Reporter(w, r)
	if !ok {
		return
	}
	if !s.acquirePackageCapacity(w, r, u) {
		return
	}
	defer func() { <-s.archives }()
	tx, c, ok := s.ownedSubmissionCase(w, r, u, true)
	if !ok {
		return
	}
	ctx := r.Context()
	defer tx.Rollback(ctx)
	switch c.Status {
	case cases.Ready, cases.Submitted, cases.ResponseRecorded:
	default:
		httpapi.Fail(w, r, 409, "package_not_ready", "Сначала проверьте и подтвердите обращение")
		return
	}
	photos, err := complaintpostgres.LivePhotos(ctx, tx, c)
	if err != nil {
		httpapi.InternalError(w, r)
		return
	}
	if len(complaint.Missing(c, photos)) != 0 {
		httpapi.Fail(w, r, 409, "package_evidence_missing", "Материалы пакета больше недоступны")
		return
	}
	if s.storage == nil {
		httpapi.Fail(w, r, 503, "storage_unavailable", "Хранилище фотографий недоступно")
		return
	}
	data, err := complaint.BuildArchive(ctx, s.storage, c, photos)
	if errors.Is(err, complaint.ErrEvidenceUnavailable) {
		httpapi.Fail(w, r, 503, "package_unavailable", "Не удалось получить фотографии пакета. Попробуйте позже")
		return
	}
	if err != nil {
		httpapi.InternalError(w, r)
		return
	}
	if !complaint.PhotosUnexpired(photos) {
		httpapi.Fail(w, r, 409, "package_evidence_missing", "Материалы пакета больше недоступны")
		return
	}
	if audit.RecordCase(ctx, tx, u.ID, "case.package_download", c.ID, httpapi.RequestID(r.Context())) != nil || tx.Commit(ctx) != nil {
		httpapi.InternalError(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="incident-package.zip"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}
