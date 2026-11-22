package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

type storedPhoto struct {
	data    []byte
	created time.Time
}
type memoryStore struct {
	mu                           sync.Mutex
	objects                      map[string]storedPhoto
	failPut, failDelete, failGet bool
}

func newMemoryStore() *memoryStore                 { return &memoryStore{objects: make(map[string]storedPhoto)} }
func (s *memoryStore) Ready(context.Context) error { return nil }
func (s *memoryStore) Put(_ context.Context, key string, data []byte, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failPut {
		return errors.New("put failure")
	}
	s.objects[key] = storedPhoto{append([]byte(nil), data...), time.Now()}
	return nil
}
func (s *memoryStore) Get(_ context.Context, key string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failGet {
		return nil, errors.New("get failure")
	}
	v, ok := s.objects[key]
	if !ok {
		return nil, errors.New("missing")
	}
	return append([]byte(nil), v.data...), nil
}
func (s *memoryStore) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failDelete {
		return errors.New("delete failure")
	}
	delete(s.objects, key)
	return nil
}
func (s *memoryStore) Older(_ context.Context, before time.Time, after string, limit int) ([]string, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := make([]string, 0)
	for key := range s.objects {
		if key > after {
			all = append(all, key)
		}
	}
	sort.Strings(all)
	cursor := ""
	if len(all) >= limit {
		all = all[:limit]
		cursor = all[len(all)-1]
	}
	keys := make([]string, 0)
	for _, key := range all {
		if s.objects[key].created.Before(before) {
			keys = append(keys, key)
		}
	}
	return keys, cursor, nil
}
func (s *memoryStore) size() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.objects) }

func syntheticJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 20, 12))
	for y := 0; y < 12; y++ {
		for x := 0; x < 20; x++ {
			img.Set(x, y, color.RGBA{80, 120, 180, 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	raw := b.Bytes()
	payload := []byte("Exif\x00\x00synthetic-private-location")
	app1 := []byte{0xff, 0xe1, 0, byte(len(payload) + 2)}
	out := append([]byte{}, raw[:2]...)
	out = append(out, app1...)
	out = append(out, payload...)
	return append(out, raw[2:]...)
}
func TestDecodePhotoBoundaries(t *testing.T) {
	original := syntheticJPEG(t)
	preview, mime, err := decodePhoto(original, "image/jpeg")
	if err != nil || mime != "image/jpeg" {
		t.Fatal(err, mime)
	}
	if bytes.Contains(preview, []byte("Exif\x00\x00")) {
		t.Fatal("preview copied EXIF")
	}
	if _, err = jpeg.Decode(bytes.NewReader(preview)); err != nil {
		t.Fatal(err)
	}
	if _, _, err = decodePhoto(original, "image/png"); err == nil {
		t.Fatal("MIME mismatch accepted")
	}
	if _, _, err = decodePhoto([]byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), "image/jpeg"); err == nil {
		t.Fatal("SVG accepted")
	}
	if _, _, err = decodePhoto(original[:len(original)/2], "image/jpeg"); err == nil {
		t.Fatal("truncated image accepted")
	}
	var p bytes.Buffer
	_ = png.Encode(&p, image.NewRGBA(image.Rect(0, 0, 1300, 4)))
	large := p.Bytes()
	resized, _, err := decodePhoto(large, "image/png")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(resized))
	if err != nil || cfg.Width > 1200 || cfg.Height > 1200 {
		t.Fatal("thumbnail bounds", cfg, err)
	}
	// Valid PNG signature/IHDR with excessive dimensions, rejected before pixel allocation.
	bomb := append([]byte(nil), large...)
	binary.BigEndian.PutUint32(bomb[16:20], 100000)
	binary.BigEndian.PutUint32(bomb[29:33], crc32.ChecksumIEEE(bomb[12:29]))
	if _, _, err = decodePhoto(bomb, "image/png"); err == nil {
		t.Fatal("dimension bomb accepted")
	}
}

func TestPostgresEvidenceLifecycle(t *testing.T) {
	db := integrationDB(t)
	store := newMemoryStore()
	handler := New(db, Config{WebOrigin: "http://localhost:5173", EvidenceRetentionDays: 7}, store)
	ctx := context.Background()
	call := func(method, path, raw string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://localhost:5173")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got%d want%d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	register := func(email string) (User, *http.Cookie) {
		t.Helper()
		w := call("POST", "/api/v1/auth/register", fmt.Sprintf(`{"email":%q,"display_name":"Synthetic","password":"Synthetic-password-2026!"}`, email), nil, 201)
		var out struct{ User User }
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return out.User, w.Result().Cookies()[0]
	}
	a, ac := register("photo-a@example.invalid")
	_, bc := register("photo-b@example.invalid")
	form := `{"plate_raw":"А000АА00","address_raw":"Synthetic address","captured_at":"2026-01-01T12:00:00Z","narrative":"Synthetic","latitude":55.5,"longitude":60.5}`
	w := call("POST", "/api/v1/cases", form, ac, 201)
	var out struct{ Case Case }
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	c := out.Case
	if c.Revision != 1 || c.Latitude == nil || len(c.Evidence) != 0 {
		t.Fatal("create DTO", c)
	}
	path := "/api/v1/cases/" + c.ID
	patch := func(revision int) string {
		return fmt.Sprintf(`{"plate_raw":"А001АА00","address_raw":"Edited synthetic address","captured_at":"2026-01-01T12:00:00Z","narrative":"Edited","latitude":null,"longitude":null,"revision":%d}`, revision)
	}
	call("PATCH", path, patch(1), bc, 404)
	w = call("PATCH", path, patch(1), ac, 200)
	out.Case = Case{}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	c = out.Case
	if c.Revision != 2 || c.Latitude != nil {
		t.Fatal(c)
	}
	call("PATCH", path, patch(1), ac, 409)
	call("PATCH", path, strings.Replace(patch(2), `"latitude":null`, `"latitude":91`, 1), ac, 400)
	original := syntheticJPEG(t)
	upload := func(kind string, revision int, data []byte, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		var b bytes.Buffer
		mp := multipart.NewWriter(&b)
		_ = mp.WriteField("evidence_type", kind)
		_ = mp.WriteField("revision", fmt.Sprint(revision))
		header := make(textproto.MIMEHeader)
		header.Set("Content-Disposition", `form-data; name="file"; filename="../../unsafe.jpg"`)
		header.Set("Content-Type", "image/jpeg")
		part, _ := mp.CreatePart(header)
		_, _ = part.Write(data)
		_ = mp.Close()
		r := httptest.NewRequest("POST", path+"/evidence", &b)
		r.Header.Set("Content-Type", mp.FormDataContentType())
		r.Header.Set("Origin", "http://localhost:5173")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("upload got%d want%d: %s", w.Code, want, w.Body.String())
		}
		return w
	}
	upload("wide", 2, original, nil, 401)
	upload("wide", 2, original, bc, 404)
	upload("wide", 2, []byte("<svg></svg>"), ac, 400)
	upload("wide", 2, bytes.Repeat([]byte("x"), maxPhotoBytes+1), ac, 400)
	w = upload("wide", 2, original, ac, 201)
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	c = out.Case
	if c.Revision != 3 || len(c.Evidence) != 1 || c.Evidence[0].Type != "wide" {
		t.Fatal(c)
	}
	if c.Evidence[0].ExpiresAt.Sub(c.Evidence[0].CreatedAt) < 6*24*time.Hour {
		t.Fatal("retention not configured")
	}
	photo := c.Evidence[0]
	if strings.Contains(w.Body.String(), "private_object_key") || strings.Contains(w.Body.String(), "content_sha256") {
		t.Fatal("private metadata leaked")
	}
	var key, hash string
	if err := db.QueryRow(ctx, `SELECT private_object_key,content_sha256 FROM evidence WHERE id=$1`, photo.ID).Scan(&key, &hash); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(original)
	stored, err := store.Get(ctx, key)
	if err != nil || !bytes.Equal(stored, original) || hash != hex.EncodeToString(sum[:]) {
		t.Fatal("original integrity")
	}
	preview := call("GET", photo.PreviewURL, "", ac, 200)
	if preview.Header().Get("Content-Type") != "image/jpeg" || preview.Header().Get("Cache-Control") != "no-store" || bytes.Contains(preview.Body.Bytes(), []byte("Exif\x00\x00")) {
		t.Fatal("preview privacy")
	}
	call("GET", photo.PreviewURL, "", bc, 404)
	call("GET", photo.PreviewURL, "", nil, 401)
	upload("wide", 3, original, ac, 409)
	upload("plate", 2, original, ac, 409)
	// The application must fail closed on an audit failure and compensate uploaded objects.
	if _, err = db.Exec(ctx, `ALTER TABLE audit_events ADD CONSTRAINT fail_photo_audit CHECK(action='never') NOT VALID`); err != nil {
		t.Fatal(err)
	}
	call("GET", photo.PreviewURL, "", ac, 500)
	upload("plate", 3, original, ac, 500)
	if store.size() != 2 {
		t.Fatal("failed upload leaked objects", store.size())
	}
	if _, err = db.Exec(ctx, `ALTER TABLE audit_events DROP CONSTRAINT fail_photo_audit`); err != nil {
		t.Fatal(err)
	}
	store.failPut = true
	upload("plate", 3, original, ac, 503)
	store.failPut = false
	w = upload("plate", 3, original, ac, 201)
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	c = out.Case
	if c.Revision != 4 || len(c.Evidence) != 2 {
		t.Fatal(c)
	}
	deletion := path + "/evidence/" + photo.ID
	call("DELETE", deletion, `{"revision":4}`, bc, 404)
	call("DELETE", deletion, `{"revision":3}`, ac, 409)
	store.failDelete = true
	w = call("DELETE", deletion, `{"revision":4}`, ac, 200)
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	c = out.Case
	if c.Revision != 5 || len(c.Evidence) != 1 {
		t.Fatal(c)
	}
	call("GET", photo.PreviewURL, "", ac, 404)
	var queued int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM object_deletions`).Scan(&queued); err != nil || queued != 2 {
		t.Fatal("deletion outbox", queued, err)
	}
	store.failDelete = false
	// Age an unreferenced object to exercise COMMIT-unknown orphan reconciliation.
	store.mu.Lock()
	store.objects["evidence/orphan"] = storedPhoto{[]byte("unused"), time.Now().Add(-25 * time.Hour)}
	store.mu.Unlock()
	if err = CleanupEvidence(ctx, db, store); err != nil {
		t.Fatal(err)
	}
	if store.size() != 2 {
		t.Fatal("cleanup removed referenced originals or left orphan", store.size())
	}
	var remaining int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM evidence WHERE case_id=$1`, c.ID).Scan(&remaining); err != nil || remaining != 1 {
		t.Fatal(remaining, err)
	}
	if _, err = db.Exec(ctx, `UPDATE evidence SET expires_at=now()-interval '1 second' WHERE case_id=$1`, c.ID); err != nil {
		t.Fatal(err)
	}
	call("GET", c.Evidence[0].PreviewURL, "", ac, 404)
	if err = CleanupEvidence(ctx, db, store); err != nil {
		t.Fatal(err)
	}
	if store.size() != 0 {
		t.Fatal("expired material retained", store.size())
	}
	if err = db.QueryRow(ctx, `SELECT count(*) FROM evidence WHERE case_id=$1`, c.ID).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatal(remaining, err)
	}
	var auditCount int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE actor_id=$1 AND action LIKE 'evidence.%'`, a.ID).Scan(&auditCount); err != nil || auditCount < 4 {
		t.Fatal("evidence audit", auditCount, err)
	}
}
