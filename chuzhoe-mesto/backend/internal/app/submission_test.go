package app

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPostgresSubmissionLifecycle(t *testing.T) {
	db := integrationDB(t)
	ctx := context.Background()
	store := newMemoryStore()
	const origin = "http://localhost:5173"
	handler := New(db, Config{WebOrigin: origin}, store)
	call := func(method, path, body string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s returned %d, expected %d: %s", method, path, w.Code, want, w.Body)
		}
		if got := w.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("private endpoint Cache-Control = %q", got)
		}
		return w
	}
	register := func(email string) *http.Cookie {
		t.Helper()
		body := fmt.Sprintf(`{"email":%q,"password":"Synthetic-package-password!","display_name":"Synthetic"}`, email)
		return call("POST", "/api/v1/auth/register", body, nil, 201).Result().Cookies()[0]
	}
	parseCase := func(w *httptest.ResponseRecorder) Case {
		t.Helper()
		var body struct{ Case Case }
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body.Case
	}
	alice := register("package-a@example.invalid")
	bob := register("package-b@example.invalid")
	c := parseCase(call("POST", "/api/v1/cases", `{
		"plate_raw":"А123ВС96","address_raw":"Тестовый адрес","captured_at":"2026-01-01T10:20:00+05:00",
		"narrative":"<script>private marker</script>","latitude":56.1,"longitude":60.2
	}`, alice, 201))
	path := "/api/v1/cases/" + c.ID
	previewPath := path + "/submission-preview"
	finalizePath := path + "/finalize"
	packagePath := path + "/package"
	statusPath := path + "/submission-status"
	confirm := fmt.Sprintf(`{"confirmed":true,"revision":%d}`, c.Revision)
	call("GET", previewPath, "", nil, 401)
	call("GET", previewPath, "", bob, 404)
	call("POST", finalizePath, confirm, bob, 404)
	call("GET", packagePath, "", bob, 404)
	call("POST", statusPath, `{"revision":1,"status":"submitted_by_user"}`, bob, 404)
	var preview struct {
		Text     string
		Missing  []string
		Revision int
	}
	if err := json.Unmarshal(call("GET", previewPath, "", alice, 200).Body.Bytes(), &preview); err != nil {
		t.Fatal(err)
	}
	if len(preview.Missing) != 2 || preview.Revision != c.Revision || !strings.Contains(preview.Text, "2026-01-01T05:20:00Z") {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	call("POST", finalizePath, `{"confirmed":false,"revision":1}`, alice, 400)
	call("POST", finalizePath, confirm, alice, 409)
	call("GET", packagePath, "", alice, 409)

	raw := syntheticJPEG(t)
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	for _, kind := range []string{"wide", "plate"} {
		key := "private-test-key-" + kind
		if err := store.Put(ctx, key, raw, "image/jpeg"); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, `
			INSERT INTO evidence(case_id,evidence_type,private_object_key,content_sha256,mime,byte_size,expires_at)
			VALUES($1,$2,$3,$4,'image/jpeg',$5,now()+interval '1 day')`,
			c.ID, kind, key, hash, int64(len(raw))); err != nil {
			t.Fatal(err)
		}
	}
	store.failGet = true
	call("POST", finalizePath, confirm, alice, 503)
	store.failGet = false
	call("POST", finalizePath, `{"confirmed":true,"revision":99}`, alice, 409)
	ready := parseCase(call("POST", finalizePath, confirm, alice, 200))
	if ready.Status != "ready" || ready.Revision != c.Revision+1 {
		t.Fatalf("unexpected finalized case: %+v", ready)
	}
	call("POST", statusPath, fmt.Sprintf(`{"revision":%d,"status":"external_response_recorded"}`, ready.Revision), alice, 409)
	call("POST", statusPath, fmt.Sprintf(`{"revision":%d,"status":"ready"}`, ready.Revision), alice, 400)

	w := call("GET", packagePath, "", alice, 200)
	if w.Header().Get("Content-Type") != "application/zip" || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatalf("unexpected package headers: %v", w.Header())
	}
	archive, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	entries := make(map[string][]byte)
	for _, entry := range archive.File {
		f, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(f)
		_ = f.Close()
		if err != nil {
			t.Fatal(err)
		}
		entries[entry.Name] = data
	}
	if len(entries) != 5 || !bytes.Equal(entries["photos/wide.jpg"], raw) || !bytes.Equal(entries["photos/plate.jpg"], raw) {
		t.Fatal("archive did not contain both intact originals and documents")
	}
	if !strings.Contains(string(entries["complaint.html"]), "&lt;script&gt;private marker&lt;/script&gt;") ||
		strings.Contains(string(entries["complaint.html"]), "<script>") {
		t.Fatal("HTML did not escape reporter-provided text")
	}
	if string(entries["complaint.txt"]) != preview.Text {
		t.Fatal("exported text differs from the preview")
	}
	var index struct{ Photos []packagePhoto }
	if err := json.Unmarshal(entries["evidence.json"], &index); err != nil || len(index.Photos) != 2 {
		t.Fatalf("unexpected evidence manifest: %+v (%v)", index, err)
	}
	for _, photo := range index.Photos {
		if photo.SHA256 != hash || photo.UploadedAt.IsZero() || len(entries[photo.Filename]) != len(raw) {
			t.Fatalf("incorrect evidence manifest entry: %+v", photo)
		}
	}
	if bytes.Contains(entries["evidence.json"], []byte("private-test-key")) {
		t.Fatal("manifest leaked a storage key")
	}

	broken := append([]byte(nil), raw...)
	broken[len(broken)-1] ^= 1
	if err := store.Put(ctx, "private-test-key-plate", broken, "image/jpeg"); err != nil {
		t.Fatal(err)
	}
	w = call("GET", packagePath, "", alice, 503)
	if w.Header().Get("Content-Disposition") != "" {
		t.Fatal("failed downloads must not return a partial ZIP")
	}
	if err := store.Put(ctx, "private-test-key-plate", raw, "image/jpeg"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `ALTER TABLE audit_events ADD CONSTRAINT block_download CHECK (action <> 'case.package_download') NOT VALID`); err != nil {
		t.Fatal(err)
	}
	call("GET", packagePath, "", alice, 500)
	if _, err := db.Exec(ctx, `UPDATE evidence SET expires_at=now()-interval '1 day' WHERE case_id=$1`, c.ID); err != nil {
		t.Fatal(err)
	}
	call("GET", packagePath, "", alice, 409)

	submitted := parseCase(call("POST", statusPath, fmt.Sprintf(`{"revision":%d,"status":"submitted_by_user"}`, ready.Revision), alice, 200))
	response := parseCase(call("POST", statusPath, fmt.Sprintf(`{"revision":%d,"status":"external_response_recorded"}`, submitted.Revision), alice, 200))
	if submitted.Status != "submitted_by_user" || response.Status != "external_response_recorded" || response.Revision != ready.Revision+2 {
		t.Fatalf("unexpected status progression: %s => %s", submitted.Status, response.Status)
	}
	var audited int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE action IN ('case.finalize','case.package_download','case.submission_status') AND target_id=$1`, c.ID).Scan(&audited); err != nil || audited != 4 {
		t.Fatalf("expected 4 audit events, got %d (%v)", audited, err)
	}
}
