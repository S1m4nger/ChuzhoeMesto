package reporting

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"chuzhoe-mesto/backend/internal/cases"
	"chuzhoe-mesto/backend/internal/platform/validation"
)

const SearchLimit = 20

var ErrInvalidSearch = errors.New("invalid admin search")

type SearchCriteria struct {
	User, Plate, Reason string
}

type SearchFilter struct {
	userID, name, plate, reason string
}

func NewSearchFilter(input SearchCriteria) (SearchFilter, error) {
	user := strings.TrimSpace(input.User)
	plate := strings.TrimSpace(input.Plate)
	reason := strings.TrimSpace(input.Reason)
	if !validText(reason, 10, 250) {
		return SearchFilter{}, fmt.Errorf("%w: цель должна содержать 10–250 символов", ErrInvalidSearch)
	}
	if user == "" && plate == "" {
		return SearchFilter{}, fmt.Errorf("%w: укажите имя, ID или госномер", ErrInvalidSearch)
	}
	filter := SearchFilter{reason: reason}
	if user != "" {
		if validation.ValidUUID(user) {
			filter.userID = strings.ToLower(user)
		} else if validText(user, 3, 100) {
			filter.name = user
		} else {
			return SearchFilter{}, fmt.Errorf("%w: укажите UUID или имя длиной 3–100 символов", ErrInvalidSearch)
		}
	}
	if plate != "" {
		normalized := cases.NormalizePlate(plate)
		if !validText(plate, 4, 20) || utf8.RuneCountInString(normalized) < 4 || strings.IndexFunc(normalized, func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r)
		}) >= 0 {
			return SearchFilter{}, fmt.Errorf("%w: укажите полный госномер", ErrInvalidSearch)
		}
		filter.plate = normalized
	}
	return filter, nil
}

func (f SearchFilter) UserID() string { return f.userID }
func (f SearchFilter) Name() string   { return f.name }
func (f SearchFilter) Plate() string  { return f.plate }
func (f SearchFilter) Reason() string { return f.reason }

type SearchUser struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

type SearchCase struct {
	ID          string    `json:"id"`
	CreatorID   string    `json:"creator_id"`
	CreatorName string    `json:"creator_name"`
	Plate       string    `json:"plate"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
}

type SearchResults struct {
	Users          []SearchUser `json:"users"`
	Cases          []SearchCase `json:"cases"`
	UsersTruncated bool         `json:"users_truncated"`
	CasesTruncated bool         `json:"cases_truncated"`
}
