package reportinghttp

import (
	"net/http"

	"chuzhoe-mesto/backend/internal/identity/http"
	"chuzhoe-mesto/backend/internal/platform/httpapi"
	"chuzhoe-mesto/backend/internal/reporting"
	reportingpostgres "chuzhoe-mesto/backend/internal/reporting/postgres"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	auth              *identityhttp.Handler
	reporting         reporting.Service
	reportingStore    *reportingpostgres.Store
	statisticsQueries httpapi.RateLimiter
	searchQueries     httpapi.RateLimiter
	adminReadSlots    chan struct{}
}

func New(db *pgxpool.Pool, auth *identityhttp.Handler) *Handler {
	store := reportingpostgres.New(db)
	return &Handler{
		auth:           auth,
		reportingStore: store,
		reporting:      reporting.NewService(store),
		adminReadSlots: make(chan struct{}, 2),
	}
}

func (s *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/me", s.adminMe)
	mux.HandleFunc("POST /api/v1/admin/statistics", s.adminStatistics)
	mux.HandleFunc("POST /api/v1/admin/search", s.adminSearch)
}
