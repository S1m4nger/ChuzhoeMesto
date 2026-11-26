package app

import (
	"context"
	"net/http"
	"time"

	"chuzhoe-mesto/backend/internal/cases/http"
	"chuzhoe-mesto/backend/internal/complaint/http"
	"chuzhoe-mesto/backend/internal/evidence/http"
	"chuzhoe-mesto/backend/internal/identity/http"
	"chuzhoe-mesto/backend/internal/platform/httpapi"
	"chuzhoe-mesto/backend/internal/reporting/http"
	"chuzhoe-mesto/backend/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

func New(db *pgxpool.Pool, cfg Config, stores ...ObjectStore) http.Handler {
	var storage ObjectStore
	if len(stores) > 0 {
		storage = stores[0]
	}
	if cfg.EvidenceRetentionDays == 0 {
		cfg.EvidenceRetentionDays = 30
	}

	mux := http.NewServeMux()
	auth := identityhttp.New(db, cfg.SecureCookies)
	auth.RegisterRoutes(mux)
	caseshttp.New(db, auth).RegisterRoutes(mux)
	evidencehttp.New(db, auth, storage, cfg.EvidenceRetentionDays).RegisterRoutes(mux)
	complainthttp.New(db, auth, storage).RegisterRoutes(mux)
	if cfg.AdminEnabled {
		reportinghttp.New(db, auth).RegisterRoutes(mux)
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		httpapi.Respond(w, 200, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		var ready bool
		err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=$1)`, migrations.Latest).Scan(&ready)
		if err == nil && ready && storage != nil {
			err = storage.Ready(ctx)
		}
		if err != nil || !ready {
			httpapi.Fail(w, r, 503, "not_ready", "Сервис ещё не готов")
			return
		}
		httpapi.Respond(w, 200, map[string]string{"status": "ready"})
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		httpapi.Fail(w, r, 404, "not_found", "Ресурс недоступен")
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := httpapi.RandomToken(16)
		r = r.WithContext(httpapi.WithRequestID(r.Context(), id))
		w.Header().Set("X-Request-ID", id)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		r = r.WithContext(ctx)
		if r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS" && r.Header.Get("Origin") != cfg.WebOrigin {
			httpapi.Fail(w, r, 403, "origin_denied", "Источник запроса недопустим")
			return
		}
		mux.ServeHTTP(w, r)
	})
}
