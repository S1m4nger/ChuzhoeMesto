package identityhttp

import (
	"crypto/sha256"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"chuzhoe-mesto/backend/internal/identity"
	identitypostgres "chuzhoe-mesto/backend/internal/identity/postgres"
	"chuzhoe-mesto/backend/internal/platform/httpapi"
	"chuzhoe-mesto/backend/internal/platform/validation"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const cookieName = "cm_session"

func (s *Handler) authCapacity(w http.ResponseWriter, r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if !s.limiter.Allow(host, time.Now()) {
		w.Header().Set("Retry-After", "60")
		httpapi.Fail(w, r, 429, "rate_limited", "Слишком много попыток. Повторите позже")
		return false
	}
	select {
	case s.hashes <- struct{}{}:
		return true
	default:
		w.Header().Set("Retry-After", "2")
		httpapi.Fail(w, r, 429, "auth_busy", "Повторите позже")
		return false
	}
}

func (s *Handler) register(w http.ResponseWriter, r *http.Request) {
	if !s.authCapacity(w, r) {
		return
	}
	defer func() { <-s.hashes }()
	var in struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
	}
	if !httpapi.Decode(w, r, &in) {
		return
	}
	email, ok := identity.NormalizeEmail(in.Email)
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if !ok || !validation.ValidText(in.Password, 12, 128) || !validation.ValidText(in.DisplayName, 1, 100) {
		httpapi.Fail(w, r, 400, "invalid_input", "Проверьте email, имя и пароль (12–128 символов)")
		return
	}
	passwordHash := identity.HashPassword(in.Password)
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		httpapi.InternalError(w, r)
		return
	}
	defer tx.Rollback(r.Context())
	u, err := identitypostgres.CreateReporter(r.Context(), tx, email, in.DisplayName, passwordHash)
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			httpapi.Fail(w, r, 409, "registration_unavailable", "Не удалось создать учётную запись с этими данными")
			return
		}
		httpapi.InternalError(w, r)
		return
	}
	token, err := s.issueSession(r, tx, u.ID)
	if err != nil {
		httpapi.InternalError(w, r)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpapi.InternalError(w, r)
		return
	}
	s.setCookie(w, token)
	httpapi.Respond(w, 201, map[string]any{"user": u})
}

func (s *Handler) login(w http.ResponseWriter, r *http.Request) {
	if !s.authCapacity(w, r) {
		return
	}
	defer func() { <-s.hashes }()
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !httpapi.Decode(w, r, &in) {
		return
	}
	email, ok := identity.NormalizeEmail(in.Email)
	if !ok || !validation.ValidText(in.Password, 1, 128) {
		httpapi.Fail(w, r, 401, "invalid_credentials", "Неверный email или пароль")
		return
	}
	u, passwordHash, state, err := identitypostgres.ReadCredentials(r.Context(), s.db, email)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		httpapi.InternalError(w, r)
		return
	}
	if err != nil {
		passwordHash = s.dummyHash
	}
	matched := identity.CheckPassword(in.Password, passwordHash)
	if !matched || err != nil || state != "active" {
		httpapi.Fail(w, r, 401, "invalid_credentials", "Неверный email или пароль")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		httpapi.InternalError(w, r)
		return
	}
	defer tx.Rollback(r.Context())
	token, err := s.issueSession(r, tx, u.ID)
	if err != nil || tx.Commit(r.Context()) != nil {
		httpapi.InternalError(w, r)
		return
	}
	s.setCookie(w, token)
	httpapi.Respond(w, 200, map[string]any{"user": u})
}

func (s *Handler) issueSession(r *http.Request, tx pgx.Tx, userID string) (string, error) {
	if old, err := r.Cookie(cookieName); err == nil {
		if err = identitypostgres.RevokeSession(r.Context(), tx, tokenHash(old.Value)); err != nil {
			return "", err
		}
	}
	token := httpapi.RandomToken(32)
	err := identitypostgres.IssueSession(r.Context(), tx, userID, tokenHash(token))
	return token, err
}

func (s *Handler) setCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, Secure: s.secureCookies, SameSite: http.SameSiteLaxMode, MaxAge: 86400})
}

func (s *Handler) Reporter(w http.ResponseWriter, r *http.Request) (identity.User, bool) {
	return s.SessionActor(w, r, true)
}

func (s *Handler) SessionActor(w http.ResponseWriter, r *http.Request, reporterOnly bool) (identity.User, bool) {
	cookie, err := r.Cookie(cookieName)
	if err != nil || len(cookie.Value) != 64 {
		httpapi.Fail(w, r, 401, "unauthenticated", "Войдите в учётную запись")
		return identity.User{}, false
	}
	u, err := identitypostgres.SessionUser(r.Context(), s.db, tokenHash(cookie.Value), reporterOnly)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpapi.Fail(w, r, 401, "unauthenticated", "Войдите в учётную запись")
		} else {
			httpapi.InternalError(w, r)
		}
		return u, false
	}
	return u, true
}

func (s *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.SessionActor(w, r, false); !ok {
		return
	}
	cookie, _ := r.Cookie(cookieName)
	if err := identitypostgres.RevokeSession(r.Context(), s.db, tokenHash(cookie.Value)); err != nil {
		httpapi.InternalError(w, r)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.secureCookies, SameSite: http.SameSiteLaxMode})
	w.WriteHeader(204)
}

func (s *Handler) me(w http.ResponseWriter, r *http.Request) {
	u, ok := s.Reporter(w, r)
	if !ok {
		return
	}
	httpapi.Respond(w, 200, map[string]any{"user": u})
}

func tokenHash(token string) []byte { b := sha256.Sum256([]byte(token)); return b[:] }
