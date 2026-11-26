package reporting

import (
	"context"
	"errors"
)

var ErrForbidden = errors.New("statistics access denied")

type StatusCount struct {
	Status string `json:"status"`
	Cases  *int64 `json:"cases"`
}

type DayCount struct {
	Date      string `json:"date"`
	Cases     *int64 `json:"cases"`
	SentCases *int64 `json:"sent_cases"`
}

type Statistics struct {
	RegisteredUsers      int64         `json:"registered_users"`
	ActiveReporters      int64         `json:"active_reporters"`
	Cases                int64         `json:"cases"`
	MarkedVehicles       int64         `json:"marked_vehicles"`
	SentCases            int64         `json:"sent_cases"`
	SentVehicles         int64         `json:"sent_vehicles"`
	Addresses            int64         `json:"addresses"`
	CasesWithCoordinates int64         `json:"cases_with_coordinates"`
	ByStatus             []StatusCount `json:"by_status"`
	ByDay                []DayCount    `json:"by_day"`
}

// Repository returns a consistent snapshot only after authorizing and auditing
// the request. A failed authorization returns ErrForbidden.
type Repository interface {
	Statistics(ctx context.Context, actorID, requestID string, filter Filter) (Statistics, error)
}

type Service struct {
	repository Repository
}

func NewService(repository Repository) Service {
	return Service{repository: repository}
}

func (s Service) Statistics(ctx context.Context, actorID, requestID string, filter Filter) (Statistics, error) {
	if filter.reason == "" {
		return Statistics{}, ErrInvalidFilter
	}
	result, err := s.repository.Statistics(ctx, actorID, requestID, filter)
	if err != nil {
		return Statistics{}, err
	}
	byStatus := make([]**int64, 0, len(result.ByStatus))
	byDay := make([]**int64, 0, len(result.ByDay))
	sentByDay := make([]**int64, 0, len(result.ByDay))
	for i := range result.ByStatus {
		byStatus = append(byStatus, &result.ByStatus[i].Cases)
	}
	for i := range result.ByDay {
		byDay = append(byDay, &result.ByDay[i].Cases)
		sentByDay = append(sentByDay, &result.ByDay[i].SentCases)
	}
	suppressSmallCounts(byStatus, result.Cases)
	suppressSmallCounts(byDay, result.Cases)
	suppressSmallCounts(sentByDay, result.SentCases)
	return result, nil
}

func suppressSmallCounts(counts []**int64, total int64) {
	const minimum = 5
	if total > 0 && total < minimum {
		for _, count := range counts {
			*count = nil
		}
		return
	}
	hidden := 0
	var smallestVisible **int64
	var smallestCount int64
	for _, count := range counts {
		if *count == nil || **count == 0 {
			continue
		}
		if **count < minimum {
			*count = nil
			hidden++
			continue
		}
		if smallestVisible == nil || **count < smallestCount {
			smallestVisible = count
			smallestCount = **count
		}
	}
	// Hide a second bucket when the known total would reveal the first exactly.
	if hidden == 1 && smallestVisible != nil {
		*smallestVisible = nil
	}
}
