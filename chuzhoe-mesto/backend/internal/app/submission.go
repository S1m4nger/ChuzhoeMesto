package app

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	statusReady     = "ready"
	statusSubmitted = "submitted_by_user"
	statusResponse  = "external_response_recorded"
)

type packagePhoto struct {
	Kind       string    `json:"kind"`
	Filename   string    `json:"filename"`
	SHA256     string    `json:"sha256"`
	MIME       string    `json:"mime"`
	Size       int64     `json:"size_bytes"`
	UploadedAt time.Time `json:"uploaded_at"`
	ExpiresAt  time.Time `json:"-"`
	key        string
}

func livePackagePhotos(ctx context.Context, tx pgx.Tx, id string) ([]packagePhoto, error) {
	rows, err := tx.Query(ctx, `
		SELECT evidence_type, private_object_key, content_sha256, mime, byte_size, created_at, expires_at
		FROM evidence WHERE case_id=$1 AND evidence_type IN ('wide', 'plate')
			AND expires_at > clock_timestamp()
		ORDER BY evidence_type`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	photos := make([]packagePhoto, 0, 2)
	for rows.Next() {
		var photo packagePhoto
		if err := rows.Scan(&photo.Kind, &photo.key, &photo.SHA256, &photo.MIME, &photo.Size, &photo.UploadedAt, &photo.ExpiresAt); err != nil {
			return nil, err
		}
		switch photo.MIME {
		case "image/jpeg":
			photo.Filename = "photos/" + photo.Kind + ".jpg"
		case "image/png":
			photo.Filename = "photos/" + photo.Kind + ".png"
		default:
			continue
		}
		if photo.Size > maxPhotoBytes || photo.Size < 1 {
			continue
		}
		hash, err := hex.DecodeString(photo.SHA256)
		if err != nil || len(hash) != sha256.Size {
			continue
		}
		photo.SHA256 = strings.ToLower(photo.SHA256)
		photo.UploadedAt = photo.UploadedAt.UTC()
		photos = append(photos, photo)
	}
	return photos, rows.Err()
}

func submissionMissing(c Case, photos []packagePhoto) []string {
	missing := make([]string, 0, 5)
	if normalizePlate(c.PlateRaw) == "" {
		missing = append(missing, "Укажите госномер.")
	}
	if strings.TrimSpace(c.AddressRaw) == "" {
		missing = append(missing, "Укажите адрес наблюдения.")
	}
	if c.CapturedAt.IsZero() {
		missing = append(missing, "Укажите дату и время наблюдения.")
	}
	var wide, plate bool
	for _, photo := range photos {
		wide = wide || photo.Kind == "wide"
		plate = plate || photo.Kind == "plate"
	}
	if !wide {
		missing = append(missing, "Добавьте доступное фото общего плана.")
	}
	if !plate {
		missing = append(missing, "Добавьте доступное фото госномера.")
	}
	return missing
}

func complaintText(c Case) string {
	var out strings.Builder
	out.WriteString("Сообщение о предполагаемом нарушении\n\n")
	fmt.Fprintf(&out, "Дата и время наблюдения (UTC): %s\nАдрес: %s\nГосномер, указанный заявителем: %s\n",
		c.CapturedAt.UTC().Format(time.RFC3339), c.AddressRaw, c.PlateRaw)
	if c.Latitude != nil && c.Longitude != nil {
		fmt.Fprintf(&out, "Координаты, добавленные заявителем: %.6f, %.6f\n", *c.Latitude, *c.Longitude)
	}
	if notes := strings.TrimSpace(c.Narrative); notes != "" {
		fmt.Fprintf(&out, "\nОписание заявителя:\n%s\n", notes)
	}
	out.WriteString("\nПрошу проверить изложенные обстоятельства и оценить, имеются ли признаки нарушения правил стоянки. Материалы включают общий план и крупный план госномера.\n")
	return out.String()
}

func (s *Server) ownedSubmissionCase(w http.ResponseWriter, r *http.Request, u User, lock bool) (pgx.Tx, Case, bool) {
	id := r.PathValue("id")
	if !validUUID(id) {
		fail(w, r, 404, "case_not_found", "Запись недоступна")
		return nil, Case{}, false
	}
	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		internal(w, r)
		return nil, Case{}, false
	}
	c, err := readCase(ctx, tx, id, u.ID, lock)
	if err != nil {
		_ = tx.Rollback(ctx)
		caseError(w, r, err)
		return nil, Case{}, false
	}
	return tx, c, true
}

func (s *Server) submissionPreview(w http.ResponseWriter, r *http.Request) {
	u, ok := s.actor(w, r)
	if !ok {
		return
	}
	tx, c, ok := s.ownedSubmissionCase(w, r, u, false)
	if !ok {
		return
	}
	ctx := r.Context()
	defer tx.Rollback(ctx)
	photos, err := livePackagePhotos(ctx, tx, c.ID)
	if err == nil {
		err = audit(ctx, tx, u, "case.submission_preview", c.ID, r.Context().Value(requestKey{}).(string))
	}
	if err != nil || tx.Commit(ctx) != nil {
		internal(w, r)
		return
	}
	respond(w, 200, map[string]any{"text": complaintText(c), "missing": submissionMissing(c, photos), "revision": c.Revision})
}

func (s *Server) finalizeCase(w http.ResponseWriter, r *http.Request) {
	u, ok := s.actor(w, r)
	if !ok {
		return
	}
	var input struct {
		Revision  int  `json:"revision"`
		Confirmed bool `json:"confirmed"`
	}
	if !decode(w, r, &input) {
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
		fail(w, r, 400, "confirmation_required", "Проверьте и подтвердите сведения обращения")
		return
	}
	if !editable(w, r, c, input.Revision) {
		return
	}
	photos, err := livePackagePhotos(ctx, tx, c.ID)
	if err != nil {
		internal(w, r)
		return
	}
	if len(submissionMissing(c, photos)) != 0 {
		fail(w, r, 409, "case_incomplete", "Заполните обязательные поля и добавьте два доступных фото")
		return
	}
	if s.storage == nil {
		fail(w, r, 503, "storage_unavailable", "Хранилище фотографий недоступно")
		return
	}
	for _, photo := range photos {
		if _, err := readPackagePhoto(ctx, s.storage, photo); err != nil {
			fail(w, r, 503, "package_unavailable", "Не удалось проверить фотографии. Попробуйте позже")
			return
		}
	}
	if !photosUnexpired(photos) {
		fail(w, r, 409, "case_incomplete", "Обновите фотографии с истекшим сроком хранения")
		return
	}
	saveSubmissionStatus(w, r, tx, c, u, statusReady, "finalized", "case.finalize")
}

func (s *Server) recordSubmissionStatus(w http.ResponseWriter, r *http.Request) {
	u, ok := s.actor(w, r)
	if !ok {
		return
	}
	var input struct {
		Revision int    `json:"revision"`
		Status   string `json:"status"`
	}
	if !decode(w, r, &input) {
		return
	}
	tx, c, ok := s.ownedSubmissionCase(w, r, u, true)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	if input.Status != statusSubmitted && input.Status != statusResponse {
		fail(w, r, 400, "invalid_submission_status", "Неизвестная отметка о подаче обращения")
		return
	}
	if input.Revision < 1 || input.Revision != c.Revision {
		fail(w, r, 409, "revision_conflict", "Обращение изменилось. Обновите страницу и проверьте данные")
		return
	}
	if (input.Status == statusSubmitted && c.Status != statusReady) || (input.Status == statusResponse && c.Status != statusSubmitted) {
		fail(w, r, 409, "invalid_submission_transition", "Эта отметка недоступна на текущем этапе")
		return
	}
	saveSubmissionStatus(w, r, tx, c, u, input.Status, input.Status, "case.submission_status")
}

func saveSubmissionStatus(w http.ResponseWriter, r *http.Request, tx pgx.Tx, c Case, u User, status, event, action string) {
	ctx := r.Context()
	updated, err := scanCase(tx.QueryRow(ctx, `
		UPDATE cases SET case_status=$3, revision=revision+1, updated_at=now()
		WHERE id=$1 AND creator_id=$2 AND deleted_at IS NULL RETURNING `+caseSelect, c.ID, u.ID, status))
	if err == nil {
		err = loadEvidence(ctx, tx, &updated)
	}
	if err == nil {
		err = addCaseEvent(ctx, tx, updated, u, event)
	}
	if err == nil {
		err = audit(ctx, tx, u, action, updated.ID, r.Context().Value(requestKey{}).(string))
	}
	if err != nil || tx.Commit(ctx) != nil {
		internal(w, r)
		return
	}
	respond(w, 200, map[string]Case{"case": updated})
}

var errEvidenceUnavailable = errors.New("package evidence unavailable")

func readPackagePhoto(ctx context.Context, store ObjectStore, photo packagePhoto) ([]byte, error) {
	data, err := store.Get(ctx, photo.key)
	if err != nil || int64(len(data)) != photo.Size || http.DetectContentType(data) != photo.MIME {
		return nil, errEvidenceUnavailable
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != photo.SHA256 {
		return nil, errEvidenceUnavailable
	}
	return data, nil
}

func photosUnexpired(photos []packagePhoto) bool {
	now := time.Now()
	for _, photo := range photos {
		if !now.Before(photo.ExpiresAt) {
			return false
		}
	}
	return true
}

var complaintHTML = template.Must(template.New("complaint").Parse(`<!doctype html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Сообщение о предполагаемом нарушении</title>
<style>body{margin:2rem auto;max-width:50rem;padding:0 1rem;font:1rem/1.6 system-ui,sans-serif}pre{white-space:pre-wrap;overflow-wrap:anywhere;font:inherit}</style>
</head>
<body><main><pre>{{.}}</pre></main></body>
</html>
`))

func buildSubmissionArchive(ctx context.Context, store ObjectStore, c Case, photos []packagePhoto) ([]byte, error) {
	var content bytes.Buffer
	archive := zip.NewWriter(&content)
	defer archive.Close()
	add := func(filename string, data []byte) error {
		// The input photos are compressed already. Store all entries without deflate.
		entry, err := archive.CreateHeader(&zip.FileHeader{Name: filename, Method: zip.Store})
		if err != nil {
			return err
		}
		_, err = entry.Write(data)
		return err
	}
	index, err := json.MarshalIndent(struct {
		ObservedAt time.Time      `json:"observed_at"`
		Source     string         `json:"source"`
		Photos     []packagePhoto `json:"photos"`
	}{c.CapturedAt.UTC(), "Фотографии предоставлены заявителем", photos}, "", "  ")
	if err != nil {
		return nil, err
	}
	text := complaintText(c)
	var html bytes.Buffer
	if err = complaintHTML.Execute(&html, text); err != nil {
		return nil, err
	}
	if err = add("complaint.html", html.Bytes()); err != nil {
		return nil, err
	}
	if err = add("complaint.txt", []byte(text)); err != nil {
		return nil, err
	}
	if err = add("evidence.json", index); err != nil {
		return nil, err
	}
	for _, photo := range photos {
		data, err := readPackagePhoto(ctx, store, photo)
		if err != nil {
			return nil, err
		}
		if err = add(photo.Filename, data); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return content.Bytes(), nil
}

func (s *Server) acquirePackageCapacity(w http.ResponseWriter, r *http.Request, u User) bool {
	if !s.downloads.allowN(u.ID, time.Now(), 6) {
		w.Header().Set("Retry-After", "60")
		fail(w, r, 429, "rate_limited", "Повторите попытку через минуту")
		return false
	}
	select {
	case s.archives <- struct{}{}:
		return true
	default:
		w.Header().Set("Retry-After", "2")
		fail(w, r, 429, "packages_busy", "Сервис занят. Повторите попытку")
		return false
	}
}

func (s *Server) downloadPackage(w http.ResponseWriter, r *http.Request) {
	u, ok := s.actor(w, r)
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
	case statusReady, statusSubmitted, statusResponse:
	default:
		fail(w, r, 409, "package_not_ready", "Сначала проверьте и подтвердите обращение")
		return
	}
	photos, err := livePackagePhotos(ctx, tx, c.ID)
	if err != nil {
		internal(w, r)
		return
	}
	if len(submissionMissing(c, photos)) != 0 {
		fail(w, r, 409, "package_evidence_missing", "Материалы пакета больше недоступны")
		return
	}
	if s.storage == nil {
		fail(w, r, 503, "storage_unavailable", "Хранилище фотографий недоступно")
		return
	}
	data, err := buildSubmissionArchive(ctx, s.storage, c, photos)
	if errors.Is(err, errEvidenceUnavailable) {
		fail(w, r, 503, "package_unavailable", "Не удалось получить фотографии пакета. Попробуйте позже")
		return
	}
	if err != nil {
		internal(w, r)
		return
	}
	if !photosUnexpired(photos) {
		fail(w, r, 409, "package_evidence_missing", "Материалы пакета больше недоступны")
		return
	}
	if audit(ctx, tx, u, "case.package_download", c.ID, r.Context().Value(requestKey{}).(string)) != nil || tx.Commit(ctx) != nil {
		internal(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="incident-package.zip"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}
