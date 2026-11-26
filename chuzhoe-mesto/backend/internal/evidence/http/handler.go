package evidencehttp

import (
	"net/http"

	"chuzhoe-mesto/backend/internal/evidence"
	"chuzhoe-mesto/backend/internal/identity/http"
	"chuzhoe-mesto/backend/internal/platform/httpapi"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	db            *pgxpool.Pool
	auth          *identityhttp.Handler
	storage       evidence.ObjectStore
	retentionDays int
	uploads       httpapi.RateLimiter
	images        chan struct{}
}

func New(db *pgxpool.Pool, auth *identityhttp.Handler, storage evidence.ObjectStore, retentionDays int) *Handler {
	return &Handler{
		db:            db,
		auth:          auth,
		storage:       storage,
		retentionDays: retentionDays,
		images:        make(chan struct{}, 2),
	}
}

func (s *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/cases/{id}/evidence", s.uploadEvidence)
	mux.HandleFunc("GET /api/v1/cases/{id}/evidence/{eid}/preview", s.previewEvidence)
	mux.HandleFunc("DELETE /api/v1/cases/{id}/evidence/{eid}", s.deleteEvidence)
}
