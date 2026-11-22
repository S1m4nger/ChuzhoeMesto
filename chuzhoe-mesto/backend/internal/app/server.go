package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"chuzhoe-mesto/backend/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const cookieName = "cm_session"

type User struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
}
type Case struct {
	ID         string     `json:"id"`
	PlateRaw   string     `json:"plate_raw"`
	AddressRaw string     `json:"address_raw"`
	Narrative  string     `json:"narrative"`
	CapturedAt time.Time  `json:"captured_at"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"created_at"`
	Revision   int        `json:"revision"`
	Latitude   *float64   `json:"latitude,omitempty"`
	Longitude  *float64   `json:"longitude,omitempty"`
	Evidence   []Evidence `json:"evidence"`
}
type requestKey struct{}
type Server struct {
	db        *pgxpool.Pool
	cfg       Config
	hashes    chan struct{}
	dummyHash string
	limiter   rateLimiter
	uploads   rateLimiter
	images    chan struct{}
	downloads rateLimiter
	archives  chan struct{}
	storage   ObjectStore
}
type rateWindow struct {
	start time.Time
	count int
}
type rateLimiter struct {
	mu      sync.Mutex
	entries map[string]rateWindow
}

func (l *rateLimiter) allow(key string, now time.Time) bool { return l.allowN(key, now, 10) }
func (l *rateLimiter) allowN(key string, now time.Time, limit int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.entries == nil {
		l.entries = make(map[string]rateWindow)
	}
	for k, v := range l.entries {
		if now.Sub(v.start) >= time.Minute {
			delete(l.entries, k)
		}
	}
	v, ok := l.entries[key]
	if !ok {
		if len(l.entries) >= 10000 {
			return false
		}
		v = rateWindow{start: now}
	}
	if v.count >= limit {
		return false
	}
	v.count++
	l.entries[key] = v
	return true
}
func New(db *pgxpool.Pool, cfg Config, stores ...ObjectStore) http.Handler {
	s := &Server{db: db, cfg: cfg, hashes: make(chan struct{}, 2), dummyHash: hashPassword("non-user-dummy-password"), images: make(chan struct{}, 2), archives: make(chan struct{}, 2)}
	if len(stores) > 0 {
		s.storage = stores[0]
	}
	if s.cfg.EvidenceRetentionDays == 0 {
		s.cfg.EvidenceRetentionDays = 30
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { respond(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		var ready bool
		err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=$1)`, migrations.Latest).Scan(&ready)
		if err == nil && ready && s.storage != nil {
			err = s.storage.Ready(ctx)
		}
		if err != nil || !ready {
			fail(w, r, 503, "not_ready", "Сервис ещё не готов")
			return
		}
		respond(w, 200, map[string]string{"status": "ready"})
	})
	mux.HandleFunc("POST /api/v1/auth/register", s.register)
	mux.HandleFunc("POST /api/v1/auth/login", s.login)
	mux.HandleFunc("POST /api/v1/auth/logout", s.logout)
	mux.HandleFunc("GET /api/v1/me", s.me)
	mux.HandleFunc("POST /api/v1/cases", s.createCase)
	mux.HandleFunc("GET /api/v1/cases", s.listCases)
	mux.HandleFunc("GET /api/v1/cases/{id}", s.getCase)
	mux.HandleFunc("PATCH /api/v1/cases/{id}", s.patchCase)
	mux.HandleFunc("POST /api/v1/cases/{id}/evidence", s.uploadEvidence)
	mux.HandleFunc("GET /api/v1/cases/{id}/evidence/{eid}/preview", s.previewEvidence)
	mux.HandleFunc("DELETE /api/v1/cases/{id}/evidence/{eid}", s.deleteEvidence)
	mux.HandleFunc("GET /api/v1/cases/{id}/submission-preview", s.submissionPreview)
	mux.HandleFunc("POST /api/v1/cases/{id}/finalize", s.finalizeCase)
	mux.HandleFunc("GET /api/v1/cases/{id}/package", s.downloadPackage)
	mux.HandleFunc("POST /api/v1/cases/{id}/submission-status", s.recordSubmissionStatus)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fail(w, r, 404, "not_found", "Ресурс недоступен")
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := randomToken(16)
		r = r.WithContext(context.WithValue(r.Context(), requestKey{}, id))
		w.Header().Set("X-Request-ID", id)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		r = r.WithContext(ctx)
		if r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS" && r.Header.Get("Origin") != cfg.WebOrigin {
			fail(w, r, 403, "origin_denied", "Источник запроса недопустим")
			return
		}
		mux.ServeHTTP(w, r)
	})
}
func randomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func tokenHash(token string) []byte { b := sha256.Sum256([]byte(token)); return b[:] }
func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func fail(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	respond(w, status, map[string]any{"error": map[string]any{"code": code, "message": message, "request_id": r.Context().Value(requestKey{})}})
}
func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		fail(w, r, 415, "json_required", "Требуется JSON")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if dec.Decode(dst) != nil || dec.Decode(&struct{}{}) != io.EOF {
		fail(w, r, 400, "invalid_input", "Проверьте формат и размер данных")
		return false
	}
	return true
}
func (s *Server) authCapacity(w http.ResponseWriter, r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if !s.limiter.allow(host, time.Now()) {
		w.Header().Set("Retry-After", "60")
		fail(w, r, 429, "rate_limited", "Слишком много попыток. Повторите позже")
		return false
	}
	select {
	case s.hashes <- struct{}{}:
		return true
	default:
		w.Header().Set("Retry-After", "2")
		fail(w, r, 429, "auth_busy", "Повторите позже")
		return false
	}
}
func normalizeEmail(raw string) (string, bool) {
	email := strings.ToLower(strings.TrimSpace(raw))
	a, err := mail.ParseAddress(email)
	return email, err == nil && a.Address == email && len(email) <= 254 && !strings.ContainsAny(email, "\r\n")
}
func validText(v string, min, max int) bool {
	n := utf8.RuneCountInString(v)
	return utf8.ValidString(v) && n >= min && n <= max && !strings.ContainsRune(v, 0)
}
func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	if !s.authCapacity(w, r) {
		return
	}
	defer func() { <-s.hashes }()
	var in struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
	}
	if !decode(w, r, &in) {
		return
	}
	email, ok := normalizeEmail(in.Email)
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if !ok || !validText(in.Password, 12, 128) || !validText(in.DisplayName, 1, 100) {
		fail(w, r, 400, "invalid_input", "Проверьте email, имя и пароль (12–128 символов)")
		return
	}
	passwordHash := hashPassword(in.Password)
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		internal(w, r)
		return
	}
	defer tx.Rollback(r.Context())
	var u User
	err = tx.QueryRow(r.Context(), `INSERT INTO users(email,display_name,password_hash) VALUES($1,$2,$3) RETURNING id::text,email,display_name`, email, in.DisplayName, passwordHash).Scan(&u.ID, &u.Email, &u.DisplayName)
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			fail(w, r, 409, "registration_unavailable", "Не удалось создать учётную запись с этими данными")
			return
		}
		internal(w, r)
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO user_roles(user_id,role) VALUES($1,'reporter')`, u.ID); err != nil {
		internal(w, r)
		return
	}
	token, err := s.issueSession(r, tx, u.ID)
	if err != nil {
		internal(w, r)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		internal(w, r)
		return
	}
	s.setCookie(w, token)
	respond(w, 201, map[string]any{"user": u})
}
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if !s.authCapacity(w, r) {
		return
	}
	defer func() { <-s.hashes }()
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	email, ok := normalizeEmail(in.Email)
	if !ok || !validText(in.Password, 1, 128) {
		fail(w, r, 401, "invalid_credentials", "Неверный email или пароль")
		return
	}
	var u User
	var passwordHash, state string
	err := s.db.QueryRow(r.Context(), `SELECT id::text,email,display_name,password_hash,account_state FROM users WHERE email=$1`, email).Scan(&u.ID, &u.Email, &u.DisplayName, &passwordHash, &state)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		internal(w, r)
		return
	}
	if err != nil {
		passwordHash = s.dummyHash
	}
	matched := checkPassword(in.Password, passwordHash)
	if !matched || err != nil || state != "active" {
		fail(w, r, 401, "invalid_credentials", "Неверный email или пароль")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		internal(w, r)
		return
	}
	defer tx.Rollback(r.Context())
	token, err := s.issueSession(r, tx, u.ID)
	if err != nil || tx.Commit(r.Context()) != nil {
		internal(w, r)
		return
	}
	s.setCookie(w, token)
	respond(w, 200, map[string]any{"user": u})
}
func (s *Server) issueSession(r *http.Request, tx pgx.Tx, userID string) (string, error) {
	if old, err := r.Cookie(cookieName); err == nil {
		if _, err = tx.Exec(r.Context(), `DELETE FROM sessions WHERE token_hash=$1`, tokenHash(old.Value)); err != nil {
			return "", err
		}
	}
	token := randomToken(32)
	_, err := tx.Exec(r.Context(), `INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,now()+interval '24 hours')`, tokenHash(token), userID)
	return token, err
}
func (s *Server) setCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, Secure: s.cfg.SecureCookies, SameSite: http.SameSiteLaxMode, MaxAge: 86400})
}
func (s *Server) actor(w http.ResponseWriter, r *http.Request) (User, bool) {
	var u User
	cookie, err := r.Cookie(cookieName)
	if err != nil || len(cookie.Value) != 64 {
		fail(w, r, 401, "unauthenticated", "Войдите в учётную запись")
		return u, false
	}
	err = s.db.QueryRow(r.Context(), `SELECT u.id::text,u.email,u.display_name FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.expires_at>now() AND u.account_state='active' AND EXISTS(SELECT 1 FROM user_roles ur WHERE ur.user_id=u.id AND ur.role='reporter' AND ur.scope_code='self')`, tokenHash(cookie.Value)).Scan(&u.ID, &u.Email, &u.DisplayName)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			fail(w, r, 401, "unauthenticated", "Войдите в учётную запись")
		} else {
			internal(w, r)
		}
		return u, false
	}
	return u, true
}
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.actor(w, r); !ok {
		return
	}
	cookie, _ := r.Cookie(cookieName)
	if _, err := s.db.Exec(r.Context(), `DELETE FROM sessions WHERE token_hash=$1`, tokenHash(cookie.Value)); err != nil {
		internal(w, r)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.cfg.SecureCookies, SameSite: http.SameSiteLaxMode})
	w.WriteHeader(204)
}
func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	u, ok := s.actor(w, r)
	if !ok {
		return
	}
	respond(w, 200, map[string]any{"user": u})
}
func internal(w http.ResponseWriter, r *http.Request) {
	fail(w, r, 500, "internal_error", "Не удалось выполнить запрос")
}
func audit(ctx context.Context, tx pgx.Tx, u User, action, target, requestID string) error {
	_, err := tx.Exec(ctx, `INSERT INTO audit_events(actor_id,action,target_kind,target_id,request_id) VALUES($1,$2,'case',$3,$4)`, u.ID, action, target, requestID)
	return err
}
func normalizePlate(v string) string {
	return strings.ToUpper(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '-' {
			return -1
		}
		return r
	}, v))
}
func validUUID(v string) bool {
	if len(v) != 36 || v[8] != '-' || v[13] != '-' || v[18] != '-' || v[23] != '-' {
		return false
	}
	raw := strings.ReplaceAll(v, "-", "")
	_, err := hex.DecodeString(raw)
	return len(raw) == 32 && err == nil
}
func (s *Server) createCase(w http.ResponseWriter, r *http.Request) {
	u, ok := s.actor(w, r)
	if !ok {
		return
	}
	var in caseInput
	if !decode(w, r, &in) {
		return
	}
	if in.Revision != 0 || !in.valid() {
		fail(w, r, 400, "invalid_input", "Проверьте номер, адрес, время, описание и координаты")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		internal(w, r)
		return
	}
	defer tx.Rollback(r.Context())
	c, err := scanCase(tx.QueryRow(r.Context(), `INSERT INTO cases(creator_id,plate_raw,plate_normalized,address_raw,address_normalized,narrative,captured_at,latitude,longitude) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING `+caseSelect, u.ID, in.PlateRaw, normalizePlate(in.PlateRaw), in.AddressRaw, strings.ToLower(in.AddressRaw), in.Narrative, in.CapturedAt, in.Latitude, in.Longitude))
	if err == nil {
		_, err = tx.Exec(r.Context(), `INSERT INTO case_events(case_id,actor_id,event_type) VALUES($1,$2,'created')`, c.ID, u.ID)
	}
	if err == nil {
		err = audit(r.Context(), tx, u, "case.create", c.ID, r.Context().Value(requestKey{}).(string))
	}
	if err != nil || tx.Commit(r.Context()) != nil {
		internal(w, r)
		return
	}
	respond(w, 201, map[string]any{"case": c})
}
func (s *Server) listCases(w http.ResponseWriter, r *http.Request) {
	u, ok := s.actor(w, r)
	if !ok {
		return
	}
	limit, offset := 20, 0
	for key := range r.URL.Query() {
		if key != "limit" && key != "offset" {
			fail(w, r, 400, "invalid_query", "Неизвестный параметр")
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
		fail(w, r, 400, "invalid_query", "Недопустимые параметры страницы")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		internal(w, r)
		return
	}
	defer tx.Rollback(r.Context())
	rows, err := tx.Query(r.Context(), `SELECT id::text,plate_raw,address_raw,narrative,captured_at,case_status,created_at,revision,NULL::float8,NULL::float8 FROM cases WHERE creator_id=$1 AND deleted_at IS NULL ORDER BY created_at DESC,id DESC LIMIT $2 OFFSET $3`, u.ID, limit+1, offset)
	if err != nil {
		internal(w, r)
		return
	}
	items := make([]Case, 0)
	for rows.Next() {
		c, e := scanCase(rows)
		err = e
		if err != nil {
			break
		}
		items = append(items, c)
	}
	rowErr := rows.Err()
	rows.Close()
	if err != nil || rowErr != nil {
		internal(w, r)
		return
	}
	var next *int
	if len(items) > limit {
		n := offset + limit
		next = &n
		items = items[:limit]
	}
	if audit(r.Context(), tx, u, "case.list", "", r.Context().Value(requestKey{}).(string)) != nil || tx.Commit(r.Context()) != nil {
		internal(w, r)
		return
	}
	respond(w, 200, map[string]any{"items": items, "next_offset": next})
}
func (s *Server) getCase(w http.ResponseWriter, r *http.Request) {
	u, ok := s.actor(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !validUUID(id) {
		fail(w, r, 404, "case_not_found", "Запись недоступна")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		internal(w, r)
		return
	}
	defer tx.Rollback(r.Context())
	c, err := readCase(r.Context(), tx, id, u.ID, false)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, r, 404, "case_not_found", "Запись недоступна")
		return
	}
	if err != nil {
		internal(w, r)
		return
	}
	if err = loadEvidence(r.Context(), tx, &c); err != nil {
		internal(w, r)
		return
	}
	if audit(r.Context(), tx, u, "case.read", id, r.Context().Value(requestKey{}).(string)) != nil || tx.Commit(r.Context()) != nil {
		internal(w, r)
		return
	}
	respond(w, 200, map[string]any{"case": c})
}
