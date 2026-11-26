package identityhttp

import (
	"net/http"

	"chuzhoe-mesto/backend/internal/identity"
	"chuzhoe-mesto/backend/internal/platform/httpapi"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	db            *pgxpool.Pool
	secureCookies bool
	hashes        chan struct{}
	dummyHash     string
	limiter       httpapi.RateLimiter
}

func New(db *pgxpool.Pool, secureCookies bool) *Handler {
	return &Handler{
		db:            db,
		secureCookies: secureCookies,
		hashes:        make(chan struct{}, 2),
		dummyHash:     identity.HashPassword("non-user-dummy-password"),
	}
}

func (s *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/auth/register", s.register)
	mux.HandleFunc("POST /api/v1/auth/login", s.login)
	mux.HandleFunc("POST /api/v1/auth/logout", s.logout)
	mux.HandleFunc("GET /api/v1/me", s.me)
}
