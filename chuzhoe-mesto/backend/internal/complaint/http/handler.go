package complainthttp

import (
	"net/http"

	"chuzhoe-mesto/backend/internal/evidence"
	"chuzhoe-mesto/backend/internal/identity/http"
	"chuzhoe-mesto/backend/internal/platform/httpapi"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	db        *pgxpool.Pool
	auth      *identityhttp.Handler
	storage   evidence.ObjectStore
	downloads httpapi.RateLimiter
	archives  chan struct{}
}

func New(db *pgxpool.Pool, auth *identityhttp.Handler, storage evidence.ObjectStore) *Handler {
	return &Handler{
		db:       db,
		auth:     auth,
		storage:  storage,
		archives: make(chan struct{}, 2),
	}
}

func (s *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/cases/{id}/submission-preview", s.submissionPreview)
	mux.HandleFunc("POST /api/v1/cases/{id}/finalize", s.finalizeCase)
	mux.HandleFunc("GET /api/v1/cases/{id}/package", s.downloadPackage)
	mux.HandleFunc("POST /api/v1/cases/{id}/submission-status", s.recordSubmissionStatus)
}
