package reporting

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"

	"chuzhoe-mesto/backend/internal/platform/validation"
)

const (
	MaxDays    = 366
	MinRadiusM = 100
	MaxRadiusM = 100_000
)

var ErrInvalidFilter = errors.New("invalid statistics filter")

type Criteria struct {
	From, To, Reason, Address string
	Latitude, Longitude       *float64
	RadiusM                   *int
}

type Circle struct {
	Latitude, Longitude float64
	RadiusM             int
}

// Filter is a validated query with an inclusive start and exclusive end, in UTC.
type Filter struct {
	start, end time.Time
	reason     string
	address    string
	circle     *Circle
}

func NewFilter(input Criteria) (Filter, error) {
	start, fromErr := time.Parse(time.DateOnly, input.From)
	last, toErr := time.Parse(time.DateOnly, input.To)
	end := last.AddDate(0, 0, 1)
	if fromErr != nil || toErr != nil || start.Year() < 1 || last.Before(start) ||
		end.After(start.AddDate(0, 0, MaxDays)) {
		return Filter{}, fmt.Errorf("%w: укажите период от 1 до %d дней", ErrInvalidFilter, MaxDays)
	}
	reason := strings.TrimSpace(input.Reason)
	if !validText(reason, 10, 250) {
		return Filter{}, fmt.Errorf("%w: поясните цель запроса (10–250 символов)", ErrInvalidFilter)
	}
	address := strings.TrimSpace(input.Address)
	if address != "" && !validText(address, 3, 120) {
		return Filter{}, fmt.Errorf("%w: введите от 3 до 120 символов адреса", ErrInvalidFilter)
	}
	filter := Filter{start: start, end: end, reason: reason, address: strings.ToLower(address)}
	if input.Latitude == nil && input.Longitude == nil && input.RadiusM == nil {
		return filter, nil
	}
	if input.Latitude == nil || input.Longitude == nil || input.RadiusM == nil ||
		!within(*input.Latitude, 90) || !within(*input.Longitude, 180) ||
		*input.RadiusM < MinRadiusM || *input.RadiusM > MaxRadiusM {
		return Filter{}, fmt.Errorf("%w: укажите широту, долготу и радиус от %d до %d м", ErrInvalidFilter, MinRadiusM, MaxRadiusM)
	}
	filter.circle = &Circle{Latitude: *input.Latitude, Longitude: *input.Longitude, RadiusM: *input.RadiusM}
	return filter, nil
}

func (f Filter) Start() time.Time { return f.start }
func (f Filter) End() time.Time   { return f.end }
func (f Filter) Reason() string   { return f.reason }
func (f Filter) Address() string  { return f.address }

func (f Filter) Circle() (Circle, bool) {
	if f.circle == nil {
		return Circle{}, false
	}
	return *f.circle, true
}

func within(value, limit float64) bool {
	return !math.IsNaN(value) && value >= -limit && value <= limit
}

func validText(value string, minLength, maxLength int) bool {
	return validation.ValidText(value, minLength, maxLength) &&
		strings.IndexFunc(value, unicode.IsControl) < 0
}
