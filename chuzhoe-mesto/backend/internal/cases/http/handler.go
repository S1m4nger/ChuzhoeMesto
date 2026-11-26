package caseshttp

import (
	"net/http"

	"chuzhoe-mesto/backend/internal/identity/http"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	db   *pgxpool.Pool
	auth *identityhttp.Handler
}

func New(db *pgxpool.Pool, auth *identityhttp.Handler) *Handler {
	return &Handler{
		db:   db,
		auth: auth,
	}
}

func (s *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/cases", s.createCase)
	mux.HandleFunc("GET /api/v1/cases", s.listCases)
	mux.HandleFunc("GET /api/v1/cases/{id}", s.getCase)
	mux.HandleFunc("PATCH /api/v1/cases/{id}", s.patchCase)
}
