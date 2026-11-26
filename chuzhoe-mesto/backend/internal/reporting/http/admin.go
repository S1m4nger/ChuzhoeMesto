package reportinghttp

import (
	"errors"
	"net/http"
	"time"

	"chuzhoe-mesto/backend/internal/identity"
	"chuzhoe-mesto/backend/internal/platform/httpapi"
	"chuzhoe-mesto/backend/internal/reporting"
)

func (s *Handler) adminMe(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.adminActor(w, r)
	if ok {
		httpapi.Respond(w, 200, map[string]identity.User{"user": actor})
	}
}

func (s *Handler) adminActor(w http.ResponseWriter, r *http.Request) (identity.User, bool) {
	actor, ok := s.auth.SessionActor(w, r, false)
	if !ok {
		return actor, false
	}
	allowed, err := s.reportingStore.HasAccess(r.Context(), actor.ID)
	if err != nil {
		httpapi.InternalError(w, r)
		return actor, false
	}
	if !allowed {
		httpapi.Fail(w, r, 403, "admin_access_denied", "Доступ к статистике закрыт")
		return actor, false
	}
	return actor, true
}

func (s *Handler) adminStatistics(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.adminActor(w, r)
	if !ok {
		return
	}
	if !s.statisticsQueries.Allow(actor.ID, time.Now()) {
		w.Header().Set("Retry-After", "60")
		httpapi.Fail(w, r, 429, "rate_limited", "Слишком много запросов. Повторите позже")
		return
	}
	var input struct {
		From      string   `json:"from"`
		To        string   `json:"to"`
		Reason    string   `json:"reason"`
		Address   string   `json:"address"`
		Latitude  *float64 `json:"latitude"`
		Longitude *float64 `json:"longitude"`
		RadiusM   *int     `json:"radius_m"`
	}
	if !httpapi.Decode(w, r, &input) {
		return
	}
	filter, err := reporting.NewFilter(reporting.Criteria{
		From: input.From, To: input.To, Reason: input.Reason, Address: input.Address,
		Latitude: input.Latitude, Longitude: input.Longitude, RadiusM: input.RadiusM,
	})
	if err != nil {
		httpapi.Fail(w, r, 400, "invalid_statistics_filter", "Проверьте период, цель запроса, адрес и параметры радиуса")
		return
	}
	select {
	case s.adminReadSlots <- struct{}{}:
		defer func() { <-s.adminReadSlots }()
	default:
		w.Header().Set("Retry-After", "2")
		httpapi.Fail(w, r, 429, "statistics_busy", "Статистика занята. Повторите позже")
		return
	}
	result, err := s.reporting.Statistics(r.Context(), actor.ID, httpapi.RequestID(r.Context()), filter)
	switch {
	case errors.Is(err, reporting.ErrForbidden):
		httpapi.Fail(w, r, 403, "admin_access_denied", "Доступ к статистике закрыт")
	case err != nil:
		httpapi.InternalError(w, r)
	default:
		httpapi.Respond(w, 200, map[string]reporting.Statistics{"statistics": result})
	}
}
