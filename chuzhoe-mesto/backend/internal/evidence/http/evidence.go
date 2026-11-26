package evidencehttp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"chuzhoe-mesto/backend/internal/audit"
	"chuzhoe-mesto/backend/internal/cases"
	"chuzhoe-mesto/backend/internal/cases/http"
	casespostgres "chuzhoe-mesto/backend/internal/cases/postgres"
	"chuzhoe-mesto/backend/internal/evidence"
	evidencepostgres "chuzhoe-mesto/backend/internal/evidence/postgres"
	"chuzhoe-mesto/backend/internal/identity"
	"chuzhoe-mesto/backend/internal/platform/httpapi"
	"chuzhoe-mesto/backend/internal/platform/validation"

	"github.com/jackc/pgx/v5"
)

const maxMultipartBytes = 9 * 1024 * 1024

func (s *Handler) evidenceCapacity(w http.ResponseWriter, r *http.Request, u identity.User) bool {
	if s.storage == nil {
		httpapi.Fail(w, r, 503, "storage_unavailable", "Хранилище фотографий недоступно")
		return false
	}
	if !s.uploads.AllowN(u.ID, time.Now(), 20) {
		w.Header().Set("Retry-After", "60")
		httpapi.Fail(w, r, 429, "rate_limited", "Слишком много загрузок. Повторите позже")
		return false
	}
	select {
	case s.images <- struct{}{}:
		return true
	default:
		httpapi.Fail(w, r, 429, "upload_busy", "Обработка фотографий занята. Повторите позже")
		return false
	}
}
func (s *Handler) uploadEvidence(w http.ResponseWriter, r *http.Request) {
	u, ok := s.auth.Reporter(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !validation.ValidUUID(id) {
		httpapi.Fail(w, r, 404, "case_not_found", "Запись недоступна")
		return
	}
	// Authorize before parsing or decoding attacker-controlled image bytes.
	exists, err := casespostgres.ExistsOwned(r.Context(), s.db, id, u.ID)
	if err != nil {
		httpapi.InternalError(w, r)
		return
	}
	if !exists {
		httpapi.Fail(w, r, 404, "case_not_found", "Запись недоступна")
		return
	}
	if !s.evidenceCapacity(w, r, u) {
		return
	}
	defer func() { <-s.images }()
	r.Body = http.MaxBytesReader(w, r.Body, maxMultipartBytes)
	if err := r.ParseMultipartForm(1024 * 1024); err != nil {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
		httpapi.Fail(w, r, 400, "invalid_upload", "Проверьте файл: JPEG/PNG до 8 МиБ")
		return
	}
	defer r.MultipartForm.RemoveAll()
	form := r.MultipartForm
	if len(form.File) != 1 || len(form.File["file"]) != 1 || len(form.Value) != 2 || len(form.Value["evidence_type"]) != 1 || len(form.Value["revision"]) != 1 {
		httpapi.Fail(w, r, 400, "invalid_upload", "Требуются фотография, её тип и версия черновика")
		return
	}
	kind := form.Value["evidence_type"][0]
	revision, err := strconv.Atoi(form.Value["revision"][0])
	if (kind != evidence.Wide && kind != evidence.Plate && kind != evidence.VehicleRear) || err != nil || revision < 1 {
		httpapi.Fail(w, r, 400, "invalid_upload", "Проверьте тип фотографии и версию черновика")
		return
	}
	fileHeader := form.File["file"][0]
	if fileHeader.Size > evidence.MaxPhotoBytes || fileHeader.Size < 1 {
		httpapi.Fail(w, r, 400, "invalid_upload", "Фотография должна быть размером до 8 МиБ")
		return
	}
	file, err := fileHeader.Open()
	if err != nil {
		httpapi.InternalError(w, r)
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, evidence.MaxPhotoBytes+1))
	_ = file.Close()
	if err != nil || len(data) > evidence.MaxPhotoBytes {
		httpapi.Fail(w, r, 400, "invalid_upload", "Не удалось прочитать фотографию")
		return
	}
	preview, contentType, err := evidence.DecodePhoto(data, fileHeader.Header.Get("Content-Type"))
	if err != nil {
		httpapi.Fail(w, r, 400, "invalid_upload", "Требуется корректная JPEG/PNG фотография до 24 мегапикселей")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		httpapi.InternalError(w, r)
		return
	}
	defer tx.Rollback(r.Context())
	if err = evidencepostgres.LockReporterQuota(r.Context(), tx, u.ID); err != nil {
		httpapi.InternalError(w, r)
		return
	}
	c, err := casespostgres.ReadOwned(r.Context(), tx, id, u.ID, true)
	if err != nil {
		caseshttp.WriteCaseError(w, r, err)
		return
	}
	if !caseshttp.RequireEditable(w, r, c, revision) {
		return
	}
	if kind == evidence.VehicleRear && c.ReportType == cases.OrdinaryParking {
		httpapi.Fail(w, r, 400, "evidence_type_not_allowed", "Для этого вида обращения доступны фото госномера и общий план")
		return
	}
	duplicate, err := evidencepostgres.HasKind(r.Context(), tx, id, kind)
	if err != nil {
		httpapi.InternalError(w, r)
		return
	}
	if duplicate {
		httpapi.Fail(w, r, 409, "evidence_exists", "Фотография этого типа уже добавлена. Сначала удалите её")
		return
	}
	// Bound active storage per reporter as well as per case.
	count, err := evidencepostgres.CountForReporter(r.Context(), tx, u.ID)
	if err != nil {
		httpapi.InternalError(w, r)
		return
	}
	if count >= evidence.ReporterPhotoLimit {
		httpapi.Fail(w, r, 409, "evidence_quota", "Достигнут лимит фотографий. Удалите ненужные материалы")
		return
	}
	key := "evidence/" + httpapi.RandomToken(32)
	previewKey := key + ".preview.jpg"
	attempted := []string{key}
	committing := false
	success := false
	defer func() {
		if !success && !committing {
			s.compensate(attempted)
		}
	}()
	if err = s.storage.Put(r.Context(), key, data, contentType); err != nil {
		httpapi.Fail(w, r, 503, "storage_unavailable", "Не удалось сохранить фотографию")
		return
	}
	attempted = append(attempted, previewKey)
	if err = s.storage.Put(r.Context(), previewKey, preview, "image/jpeg"); err != nil {
		httpapi.Fail(w, r, 503, "storage_unavailable", "Не удалось сохранить фотографию")
		return
	}
	hash := sha256.Sum256(data)
	err = evidencepostgres.Insert(r.Context(), tx, evidencepostgres.Upload{
		CaseID: id, Kind: kind, OriginalKey: key, PreviewKey: previewKey, SHA256: hex.EncodeToString(hash[:]),
		MIME: contentType, ByteSize: len(data), RetentionDays: s.retentionDays,
	})
	if err == nil {
		err = casespostgres.IncrementRevision(r.Context(), tx, id)
		c.Revision++
	}
	if err == nil {
		err = caseshttp.LoadEvidence(r.Context(), tx, &c)
	}
	if err == nil {
		err = casespostgres.AddEvent(r.Context(), tx, c.ID, u.ID, "evidence.added")
	}
	if err == nil {
		err = audit.RecordCase(r.Context(), tx, u.ID, "evidence.upload", id, httpapi.RequestID(r.Context()))
	}
	if err != nil {
		httpapi.InternalError(w, r)
		return
	}
	// COMMIT errors can mean the transaction committed. Never delete these blobs here.
	// The reconciler removes only aged blobs with no committed database reference.
	committing = true
	if err = tx.Commit(r.Context()); err != nil {
		httpapi.InternalError(w, r)
		return
	}
	success = true
	httpapi.Respond(w, 201, map[string]any{"case": c})
}
func (s *Handler) compensate(keys []string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, key := range keys {
		if err := s.storage.Delete(ctx, key); err != nil {
			if e := evidencepostgres.EnqueueDeletion(ctx, s.db, key); e != nil {
				slog.Error("upload cleanup deferred; orphan reconciliation required")
			}
		}
	}
}
func (s *Handler) previewEvidence(w http.ResponseWriter, r *http.Request) {
	u, ok := s.auth.Reporter(w, r)
	if !ok {
		return
	}
	id, eid := r.PathValue("id"), r.PathValue("eid")
	if !validation.ValidUUID(id) || !validation.ValidUUID(eid) {
		httpapi.Fail(w, r, 404, "evidence_not_found", "Фотография недоступна")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		httpapi.InternalError(w, r)
		return
	}
	defer tx.Rollback(r.Context())
	key, err := evidencepostgres.OwnedPreviewKey(r.Context(), tx, eid, id, u.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		httpapi.Fail(w, r, 404, "evidence_not_found", "Фотография недоступна")
		return
	}
	if err != nil {
		httpapi.InternalError(w, r)
		return
	}
	if s.storage == nil {
		httpapi.Fail(w, r, 503, "storage_unavailable", "Хранилище фотографий недоступно")
		return
	}
	data, err := s.storage.Get(r.Context(), key)
	if err != nil {
		httpapi.Fail(w, r, 503, "storage_unavailable", "Не удалось загрузить фотографию")
		return
	}
	if err = audit.RecordCase(r.Context(), tx, u.ID, "evidence.preview", id, httpapi.RequestID(r.Context())); err != nil || tx.Commit(r.Context()) != nil {
		httpapi.InternalError(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Disposition", `inline; filename="preview.jpg"`)
	w.WriteHeader(200)
	_, _ = w.Write(data)
}
func (s *Handler) deleteEvidence(w http.ResponseWriter, r *http.Request) {
	u, ok := s.auth.Reporter(w, r)
	if !ok {
		return
	}
	id, eid := r.PathValue("id"), r.PathValue("eid")
	if !validation.ValidUUID(id) || !validation.ValidUUID(eid) {
		httpapi.Fail(w, r, 404, "evidence_not_found", "Фотография недоступна")
		return
	}
	var in struct {
		Revision int `json:"revision"`
	}
	if !httpapi.Decode(w, r, &in) {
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
		caseshttp.WriteCaseError(w, r, err)
		return
	}
	if !caseshttp.RequireEditable(w, r, c, in.Revision) {
		return
	}
	keys, err := evidencepostgres.Keys(r.Context(), tx, id, eid)
	if errors.Is(err, pgx.ErrNoRows) {
		httpapi.Fail(w, r, 404, "evidence_not_found", "Фотография недоступна")
		return
	}
	if err != nil {
		httpapi.InternalError(w, r)
		return
	}
	for _, k := range keys {
		if err = evidencepostgres.EnqueueDeletion(r.Context(), tx, k); err != nil {
			httpapi.InternalError(w, r)
			return
		}
	}
	if err = evidencepostgres.Delete(r.Context(), tx, id, eid); err == nil {
		err = casespostgres.IncrementRevision(r.Context(), tx, id)
		c.Revision++
	}
	if err == nil {
		err = caseshttp.LoadEvidence(r.Context(), tx, &c)
	}
	if err == nil {
		err = casespostgres.AddEvent(r.Context(), tx, c.ID, u.ID, "evidence.deleted")
	}
	if err == nil {
		err = audit.RecordCase(r.Context(), tx, u.ID, "evidence.delete", id, httpapi.RequestID(r.Context()))
	}
	if err != nil || tx.Commit(r.Context()) != nil {
		httpapi.InternalError(w, r)
		return
	}
	// Committed outbox entries make object deletion retryable and immediately revoke API access.
	if s.storage != nil {
		s.drainKeys(keys)
	}
	httpapi.Respond(w, 200, map[string]any{"case": c})
}
func (s *Handler) drainKeys(keys []string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, key := range keys {
		if s.storage.Delete(ctx, key) == nil {
			_ = evidencepostgres.FinishDeletion(ctx, s.db, key)
		}
	}
}
