package reportinghttp

import (
	"errors"
	"net/http"
	"time"

	"chuzhoe-mesto/backend/internal/platform/httpapi"
	"chuzhoe-mesto/backend/internal/reporting"
)

func (s *Handler) adminSearch(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.adminActor(w, r)
	if !ok {
		return
	}
	if !s.searchQueries.Allow(actor.ID, time.Now()) {
		w.Header().Set("Retry-After", "60")
		httpapi.Fail(w, r, 429, "rate_limited", "Слишком много запросов. Повторите позже")
		return
	}
	var input struct {
		User   string `json:"user"`
		Plate  string `json:"plate"`
		Reason string `json:"reason"`
	}
	if !httpapi.Decode(w, r, &input) {
		return
	}
	filter, err := reporting.NewSearchFilter(reporting.SearchCriteria{
		User: input.User, Plate: input.Plate, Reason: input.Reason,
	})
	if err != nil {
		httpapi.Fail(w, r, 400, "invalid_search", "Проверьте имя или UUID, полный госномер и цель поиска")
		return
	}

	select {
	case s.adminReadSlots <- struct{}{}:
		defer func() { <-s.adminReadSlots }()
	default:
		w.Header().Set("Retry-After", "2")
		httpapi.Fail(w, r, 429, "search_busy", "Поиск занят. Повторите позже")
		return
	}
	result, err := s.reportingStore.Search(r.Context(), actor.ID, httpapi.RequestID(r.Context()), filter)
	switch {
	case errors.Is(err, reporting.ErrForbidden):
		httpapi.Fail(w, r, 403, "admin_access_denied", "Доступ к поиску закрыт")
	case err != nil:
		httpapi.InternalError(w, r)
	default:
		httpapi.Respond(w, 200, result)
	}
}
