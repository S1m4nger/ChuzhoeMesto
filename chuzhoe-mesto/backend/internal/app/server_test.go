package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"chuzhoe-mesto/backend/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestNormalizationAndValidation(t *testing.T) {
	if got := normalizePlate(" а 123-вс 86 "); got != "А123ВС86" {
		t.Fatal(got)
	}
	if normalizePlate("A123BC86") == normalizePlate("А123ВС86") {
		t.Fatal("must not transliterate scripts")
	}
	for _, v := range []string{"Name <a@example.invalid>", "bad", "a@example.invalid\r\nX: y"} {
		if _, ok := normalizeEmail(v); ok {
			t.Errorf("accepted %q", v)
		}
	}
	if got, ok := normalizeEmail(" A@EXAMPLE.INVALID "); !ok || got != "a@example.invalid" {
		t.Fatal(got, ok)
	}
	if validText("a\x00b", 1, 10) || validText(string([]byte{0xff}), 1, 10) || !validText("Пример", 6, 6) {
		t.Fatal("text validation")
	}
	if validUUID("00000000-0000-0000-0000-00000000000z") || !validUUID("00000000-0000-0000-0000-000000000001") {
		t.Fatal("UUID validation")
	}
}
func TestPasswordHash(t *testing.T) {
	a, b := hashPassword("synthetic-password"), hashPassword("synthetic-password")
	if a == b || !checkPassword("synthetic-password", a) || checkPassword("wrong", a) || checkPassword("synthetic-password", "bad") {
		t.Fatal("password salt or verification")
	}
}
func TestRateLimiter(t *testing.T) {
	var l rateLimiter
	now := time.Now()
	for i := 0; i < 10; i++ {
		if !l.allow("test", now) {
			t.Fatal(i)
		}
	}
	if l.allow("test", now) || !l.allow("other", now) || !l.allow("test", now.Add(time.Minute)) {
		t.Fatal("rate limit expiry/isolation")
	}
}
func TestConfigSecurity(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://unused")
	t.Setenv("APP_ENV", "production")
	t.Setenv("WEB_ORIGIN", "http://localhost:5173")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("production HTTP allowed")
	}
	t.Setenv("WEB_ORIGIN", "https://example.invalid")
	c, err := LoadConfig()
	if err != nil || !c.SecureCookies {
		t.Fatal(c, err)
	}
	t.Setenv("WEB_ORIGIN", "https://example.invalid/path")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("origin path allowed")
	}
}

// Each integration run owns a random PostgreSQL schema and never drops application tables.
func integrationDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; PostgreSQL integration not run")
	}
	ctx := context.Background()
	control, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	schema := "test_" + randomToken(8)
	if _, err = control.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		control.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = control.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); control.Close() })
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err = migrations.Run(ctx, db, "up"); err != nil {
		t.Fatal(err)
	}
	return db
}
func TestPostgresLifecycleAndIsolation(t *testing.T) {
	db := integrationDB(t)
	ctx := context.Background()
	h := New(db, Config{WebOrigin: "http://localhost:5173"})
	request := func(method, path, raw, origin string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("private response cacheable")
		}
		return w
	}
	call := func(method, path, raw string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		return request(method, path, raw, "http://localhost:5173", cookie, want)
	}
	account := func(email string) (User, *http.Cookie) {
		t.Helper()
		raw := fmt.Sprintf(`{"email":%q,"password":"Synthetic-password-2026!","display_name":"Test"}`, email)
		w := call("POST", "/api/v1/auth/register", raw, nil, 201)
		var out struct {
			User User `json:"user"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		cookies := w.Result().Cookies()
		if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteLaxMode {
			t.Fatal("unsafe session cookie")
		}
		return out.User, cookies[0]
	}
	call("GET", "/api/v1/cases", "", nil, 401)
	request("POST", "/api/v1/auth/register", `{}`, "", nil, 403)
	request("POST", "/api/v1/auth/login", `{}`, "https://evil.invalid", nil, 403)
	a, ac := account("A@example.invalid")
	_, bc := account("b@example.invalid")
	var stored []byte
	if err := db.QueryRow(ctx, `SELECT token_hash FROM sessions WHERE user_id=$1`, a.ID).Scan(&stored); err != nil || !bytes.Equal(stored, tokenHash(ac.Value)) {
		t.Fatal("session hash persistence", err)
	}
	draft := `{"plate_raw":" а 123-вс 86 ","address_raw":"Test street","narrative":"Synthetic","captured_at":"2026-01-01T12:00:00Z"}`
	call("POST", "/api/v1/cases", `{"creator_id":"forged"}`, ac, 400)
	call("POST", "/api/v1/cases", `{"plate_raw":"","address_raw":"Test","captured_at":"2026-01-01T12:00:00Z"}`, ac, 400)
	call("POST", "/api/v1/cases", `{"narrative":"`+strings.Repeat("x", 17000)+`"}`, ac, 400)
	w := call("POST", "/api/v1/cases", draft, ac, 201)
	var out struct {
		Case Case `json:"case"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	var plate string
	if err := db.QueryRow(ctx, `SELECT plate_normalized FROM cases WHERE id=$1`, out.Case.ID).Scan(&plate); err != nil || plate != "А123ВС86" {
		t.Fatal(plate, err)
	}
	call("GET", "/api/v1/cases/"+out.Case.ID, "", ac, 200)
	denied := call("GET", "/api/v1/cases/"+out.Case.ID, "", bc, 404)
	missing := call("GET", "/api/v1/cases/00000000-0000-0000-0000-000000000001", "", bc, 404)
	var de, me struct {
		Error struct{ Code, Message string }
	}
	_ = json.Unmarshal(denied.Body.Bytes(), &de)
	_ = json.Unmarshal(missing.Body.Bytes(), &me)
	if de != me {
		t.Fatal("IDOR reveals existence")
	}
	list := call("GET", "/api/v1/cases", "", bc, 200)
	var items struct{ Items []Case }
	_ = json.Unmarshal(list.Body.Bytes(), &items)
	if len(items.Items) != 0 {
		t.Fatal("foreign list data")
	}
	call("GET", "/api/v1/cases?limit=101", "", ac, 400)
	call("GET", "/api/v1/cases?sort=unsafe", "", ac, 400)
	var count int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE actor_id=$1`, a.ID).Scan(&count); err != nil || count < 2 {
		t.Fatal("audit missing", err, count)
	}
	// A failed audit must prevent private reads and roll back the mutation.
	if _, err := db.Exec(ctx, `ALTER TABLE audit_events ADD CONSTRAINT fail_audit CHECK (action='unreachable') NOT VALID`); err != nil {
		t.Fatal(err)
	}
	call("GET", "/api/v1/cases/"+out.Case.ID, "", ac, 500)
	call("POST", "/api/v1/cases", draft, ac, 500)
	if _, err := db.Exec(ctx, `ALTER TABLE audit_events DROP CONSTRAINT fail_audit`); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT count(*) FROM cases WHERE creator_id=$1`, a.ID).Scan(&count); err != nil || count != 1 {
		t.Fatal("failed audit mutation not rolled back", count, err)
	}
	login := `{"email":"a@example.invalid","password":"Synthetic-password-2026!"}`
	rotated := call("POST", "/api/v1/auth/login", login, ac, 200).Result().Cookies()[0]
	call("GET", "/api/v1/me", "", ac, 401)
	ac = rotated
	if _, err := db.Exec(ctx, `UPDATE sessions SET expires_at=now()-interval '1 second' WHERE token_hash=$1`, tokenHash(ac.Value)); err != nil {
		t.Fatal(err)
	}
	call("GET", "/api/v1/me", "", ac, 401)
	ac = call("POST", "/api/v1/auth/login", login, nil, 200).Result().Cookies()[0]
	if _, err := db.Exec(ctx, `UPDATE users SET account_state='disabled' WHERE id=$1`, a.ID); err != nil {
		t.Fatal(err)
	}
	call("GET", "/api/v1/me", "", ac, 401)
	call("POST", "/api/v1/auth/login", login, nil, 401)
	if _, err := db.Exec(ctx, `UPDATE users SET account_state='active' WHERE id=$1`, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `DELETE FROM user_roles WHERE user_id=$1`, a.ID); err != nil {
		t.Fatal(err)
	}
	call("GET", "/api/v1/me", "", ac, 401)
	if _, err := db.Exec(ctx, `INSERT INTO user_roles(user_id,role) VALUES($1,'reporter')`, a.ID); err != nil {
		t.Fatal(err)
	}
	call("POST", "/api/v1/auth/logout", "", ac, 204)
	call("GET", "/api/v1/me", "", ac, 401)
}
func TestPostgresMigrationRoundtrip(t *testing.T) {
	db := integrationDB(t)
	ctx := context.Background()
	if err := migrations.Run(ctx, db, "up"); err != nil {
		t.Fatal("idempotent up", err)
	}
	if err := migrations.Run(ctx, db, "down"); err != nil {
		t.Fatal(err)
	}
	// Reversing migration 002 must preserve the existing initial schema and records.
	var latest int
	if err := db.QueryRow(ctx, `SELECT max(version) FROM schema_migrations`).Scan(&latest); err != nil || latest != 1 {
		t.Fatal("latest-only rollback", latest, err)
	}
	if err := migrations.Run(ctx, db, "down"); err != nil {
		t.Fatal(err)
	}
	var exists bool
	if err := db.QueryRow(ctx, `SELECT to_regclass(current_schema()||'.users') IS NOT NULL`).Scan(&exists); err != nil || exists {
		t.Fatal("rollback tables", exists, err)
	}
	if err := migrations.Run(ctx, db, "up"); err != nil {
		t.Fatal("reapply", err)
	}
	// PostgreSQL CHECK must reject half-filled coordinates rather than passing NULL.
	var id string
	if err := db.QueryRow(ctx, `INSERT INTO users(email,display_name,password_hash) VALUES('test@example.invalid','Test','test') RETURNING id::text`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO cases(creator_id,plate_raw,plate_normalized,captured_at,address_raw,latitude) VALUES($1,'x','X',now(),'Test',1)`, id); err == nil {
		t.Fatal("half-filled coordinates accepted")
	}
}
