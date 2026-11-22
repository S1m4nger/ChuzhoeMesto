package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

const maxPhotoBytes = 8 * 1024 * 1024
const maxMultipartBytes = 9 * 1024 * 1024

type Evidence struct {
	ID         string    `json:"id"`
	Type       string    `json:"evidence_type"`
	MIME       string    `json:"mime"`
	ByteSize   int64     `json:"byte_size"`
	CreatedAt  time.Time `json:"created_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	PreviewURL string    `json:"preview_url"`
}

func loadEvidence(ctx context.Context, tx pgx.Tx, c *Case) error {
	c.Evidence = make([]Evidence, 0)
	rows, err := tx.Query(ctx, `SELECT id::text,evidence_type,mime,byte_size,created_at,expires_at FROM evidence WHERE case_id=$1 ORDER BY created_at,id`, c.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var e Evidence
		if err = rows.Scan(&e.ID, &e.Type, &e.MIME, &e.ByteSize, &e.CreatedAt, &e.ExpiresAt); err != nil {
			return err
		}
		e.PreviewURL = "/api/v1/cases/" + c.ID + "/evidence/" + e.ID + "/preview"
		c.Evidence = append(c.Evidence, e)
	}
	return rows.Err()
}
func decodePhoto(data []byte, declared string) ([]byte, string, error) {
	detected := http.DetectContentType(data)
	if detected != "image/jpeg" && detected != "image/png" {
		return nil, "", errors.New("unsupported image")
	}
	supplied, _, err := mime.ParseMediaType(declared)
	if err != nil || supplied != detected {
		return nil, "", errors.New("image MIME mismatch")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8192 || cfg.Height > 8192 || int64(cfg.Width)*int64(cfg.Height) > 24_000_000 {
		return nil, "", errors.New("image dimensions invalid")
	}
	original, format, err := image.Decode(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") {
		return nil, "", errors.New("image invalid")
	}
	width, height := cfg.Width, cfg.Height
	if width > 1200 || height > 1200 {
		if width >= height {
			height = height * 1200 / width
			width = 1200
		} else {
			width = width * 1200 / height
			height = 1200
		}
		if width < 1 {
			width = 1
		}
		if height < 1 {
			height = 1
		}
	}
	preview := image.NewRGBA(image.Rect(0, 0, width, height))
	// A bounded nearest-neighbour derivative avoids decoding metadata or copying EXIF.
	// Flatten transparency onto white rather than introducing black backgrounds.
	bounds := original.Bounds()
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			r, g, b, a := original.At(bounds.Min.X+x*cfg.Width/width, bounds.Min.Y+y*cfg.Height/height).RGBA()
			preview.SetRGBA(x, y, color.RGBA{uint8((r + 65535 - a) >> 8), uint8((g + 65535 - a) >> 8), uint8((b + 65535 - a) >> 8), 255})
		}
	}
	var out bytes.Buffer
	if err = jpeg.Encode(&out, preview, &jpeg.Options{Quality: 85}); err != nil {
		return nil, "", err
	}
	return out.Bytes(), detected, nil
}
func (s *Server) evidenceCapacity(w http.ResponseWriter, r *http.Request, u User) bool {
	if s.storage == nil {
		fail(w, r, 503, "storage_unavailable", "Хранилище фотографий недоступно")
		return false
	}
	if !s.uploads.allowN(u.ID, time.Now(), 20) {
		w.Header().Set("Retry-After", "60")
		fail(w, r, 429, "rate_limited", "Слишком много загрузок. Повторите позже")
		return false
	}
	select {
	case s.images <- struct{}{}:
		return true
	default:
		fail(w, r, 429, "upload_busy", "Обработка фотографий занята. Повторите позже")
		return false
	}
}
func (s *Server) uploadEvidence(w http.ResponseWriter, r *http.Request) {
	u, ok := s.actor(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !validUUID(id) {
		fail(w, r, 404, "case_not_found", "Запись недоступна")
		return
	}
	// Authorize before parsing or decoding attacker-controlled image bytes.
	var exists bool
	if err := s.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cases WHERE id=$1 AND creator_id=$2 AND deleted_at IS NULL)`, id, u.ID).Scan(&exists); err != nil {
		internal(w, r)
		return
	}
	if !exists {
		fail(w, r, 404, "case_not_found", "Запись недоступна")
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
		fail(w, r, 400, "invalid_upload", "Проверьте файл: JPEG/PNG до 8 МиБ")
		return
	}
	defer r.MultipartForm.RemoveAll()
	form := r.MultipartForm
	if len(form.File) != 1 || len(form.File["file"]) != 1 || len(form.Value) != 2 || len(form.Value["evidence_type"]) != 1 || len(form.Value["revision"]) != 1 {
		fail(w, r, 400, "invalid_upload", "Требуются фотография, её тип и версия черновика")
		return
	}
	kind := form.Value["evidence_type"][0]
	revision, err := strconv.Atoi(form.Value["revision"][0])
	if (kind != "wide" && kind != "plate") || err != nil || revision < 1 {
		fail(w, r, 400, "invalid_upload", "Проверьте тип фотографии и версию черновика")
		return
	}
	fileHeader := form.File["file"][0]
	if fileHeader.Size > maxPhotoBytes || fileHeader.Size < 1 {
		fail(w, r, 400, "invalid_upload", "Фотография должна быть размером до 8 МиБ")
		return
	}
	file, err := fileHeader.Open()
	if err != nil {
		internal(w, r)
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, maxPhotoBytes+1))
	_ = file.Close()
	if err != nil || len(data) > maxPhotoBytes {
		fail(w, r, 400, "invalid_upload", "Не удалось прочитать фотографию")
		return
	}
	preview, contentType, err := decodePhoto(data, fileHeader.Header.Get("Content-Type"))
	if err != nil {
		fail(w, r, 400, "invalid_upload", "Требуется корректная JPEG/PNG фотография до 24 мегапикселей")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		internal(w, r)
		return
	}
	defer tx.Rollback(r.Context())
	if _, err = tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, u.ID); err != nil {
		internal(w, r)
		return
	}
	c, err := readCase(r.Context(), tx, id, u.ID, true)
	if err != nil {
		caseError(w, r, err)
		return
	}
	if !editable(w, r, c, revision) {
		return
	}
	var duplicate bool
	if err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM evidence WHERE case_id=$1 AND evidence_type=$2)`, id, kind).Scan(&duplicate); err != nil {
		internal(w, r)
		return
	}
	if duplicate {
		fail(w, r, 409, "evidence_exists", "Фотография этого типа уже добавлена. Сначала удалите её")
		return
	}
	var count int
	// Bound active storage per reporter as well as per case.
	if err = tx.QueryRow(r.Context(), `SELECT count(*) FROM evidence e JOIN cases c ON c.id=e.case_id WHERE c.creator_id=$1`, u.ID).Scan(&count); err != nil {
		internal(w, r)
		return
	}
	if count >= 200 {
		fail(w, r, 409, "evidence_quota", "Достигнут лимит фотографий. Удалите ненужные материалы")
		return
	}
	key := "evidence/" + randomToken(32)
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
		fail(w, r, 503, "storage_unavailable", "Не удалось сохранить фотографию")
		return
	}
	attempted = append(attempted, previewKey)
	if err = s.storage.Put(r.Context(), previewKey, preview, "image/jpeg"); err != nil {
		fail(w, r, 503, "storage_unavailable", "Не удалось сохранить фотографию")
		return
	}
	hash := sha256.Sum256(data)
	_, err = tx.Exec(r.Context(), `INSERT INTO evidence(case_id,evidence_type,private_object_key,preview_object_key,content_sha256,mime,byte_size,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7,now()+make_interval(days=>$8))`, id, kind, key, previewKey, hex.EncodeToString(hash[:]), contentType, len(data), s.cfg.EvidenceRetentionDays)
	if err == nil {
		_, err = tx.Exec(r.Context(), `UPDATE cases SET revision=revision+1,updated_at=now() WHERE id=$1`, id)
		c.Revision++
	}
	if err == nil {
		err = loadEvidence(r.Context(), tx, &c)
	}
	if err == nil {
		err = addCaseEvent(r.Context(), tx, c, u, "evidence.added")
	}
	if err == nil {
		err = audit(r.Context(), tx, u, "evidence.upload", id, r.Context().Value(requestKey{}).(string))
	}
	if err != nil {
		internal(w, r)
		return
	}
	// COMMIT errors can mean the transaction committed. Never delete these blobs here.
	// The reconciler removes only aged blobs with no committed database reference.
	committing = true
	if err = tx.Commit(r.Context()); err != nil {
		internal(w, r)
		return
	}
	success = true
	respond(w, 201, map[string]any{"case": c})
}
func (s *Server) compensate(keys []string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, key := range keys {
		if err := s.storage.Delete(ctx, key); err != nil {
			if _, e := s.db.Exec(ctx, `INSERT INTO object_deletions(object_key) VALUES($1) ON CONFLICT DO NOTHING`, key); e != nil {
				slog.Error("upload cleanup deferred; orphan reconciliation required")
			}
		}
	}
}
func (s *Server) previewEvidence(w http.ResponseWriter, r *http.Request) {
	u, ok := s.actor(w, r)
	if !ok {
		return
	}
	id, eid := r.PathValue("id"), r.PathValue("eid")
	if !validUUID(id) || !validUUID(eid) {
		fail(w, r, 404, "evidence_not_found", "Фотография недоступна")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		internal(w, r)
		return
	}
	defer tx.Rollback(r.Context())
	var key string
	err = tx.QueryRow(r.Context(), `SELECT e.preview_object_key FROM evidence e JOIN cases c ON c.id=e.case_id WHERE e.id=$1 AND c.id=$2 AND c.creator_id=$3 AND c.deleted_at IS NULL AND e.expires_at>now() AND e.preview_object_key IS NOT NULL`, eid, id, u.ID).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, r, 404, "evidence_not_found", "Фотография недоступна")
		return
	}
	if err != nil {
		internal(w, r)
		return
	}
	if s.storage == nil {
		fail(w, r, 503, "storage_unavailable", "Хранилище фотографий недоступно")
		return
	}
	data, err := s.storage.Get(r.Context(), key)
	if err != nil {
		fail(w, r, 503, "storage_unavailable", "Не удалось загрузить фотографию")
		return
	}
	if err = audit(r.Context(), tx, u, "evidence.preview", id, r.Context().Value(requestKey{}).(string)); err != nil || tx.Commit(r.Context()) != nil {
		internal(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Disposition", `inline; filename="preview.jpg"`)
	w.WriteHeader(200)
	_, _ = w.Write(data)
}
func (s *Server) deleteEvidence(w http.ResponseWriter, r *http.Request) {
	u, ok := s.actor(w, r)
	if !ok {
		return
	}
	id, eid := r.PathValue("id"), r.PathValue("eid")
	if !validUUID(id) || !validUUID(eid) {
		fail(w, r, 404, "evidence_not_found", "Фотография недоступна")
		return
	}
	var in struct {
		Revision int `json:"revision"`
	}
	if !decode(w, r, &in) {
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
	var key string
	var preview *string
	err = tx.QueryRow(r.Context(), `SELECT private_object_key,preview_object_key FROM evidence WHERE id=$1 AND case_id=$2`, eid, id).Scan(&key, &preview)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, r, 404, "evidence_not_found", "Фотография недоступна")
		return
	}
	if err != nil {
		internal(w, r)
		return
	}
	keys := []string{key}
	if preview != nil {
		keys = append(keys, *preview)
	}
	for _, k := range keys {
		if _, err = tx.Exec(r.Context(), `INSERT INTO object_deletions(object_key) VALUES($1) ON CONFLICT DO NOTHING`, k); err != nil {
			internal(w, r)
			return
		}
	}
	if _, err = tx.Exec(r.Context(), `DELETE FROM evidence WHERE id=$1 AND case_id=$2`, eid, id); err == nil {
		_, err = tx.Exec(r.Context(), `UPDATE cases SET revision=revision+1,updated_at=now() WHERE id=$1`, id)
		c.Revision++
	}
	if err == nil {
		err = loadEvidence(r.Context(), tx, &c)
	}
	if err == nil {
		err = addCaseEvent(r.Context(), tx, c, u, "evidence.deleted")
	}
	if err == nil {
		err = audit(r.Context(), tx, u, "evidence.delete", id, r.Context().Value(requestKey{}).(string))
	}
	if err != nil || tx.Commit(r.Context()) != nil {
		internal(w, r)
		return
	}
	// Committed outbox entries make object deletion retryable and immediately revoke API access.
	if s.storage != nil {
		s.drainKeys(keys)
	}
	respond(w, 200, map[string]any{"case": c})
}
func (s *Server) drainKeys(keys []string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, key := range keys {
		if s.storage.Delete(ctx, key) == nil {
			_, _ = s.db.Exec(ctx, `DELETE FROM object_deletions WHERE object_key=$1`, key)
		}
	}
}
