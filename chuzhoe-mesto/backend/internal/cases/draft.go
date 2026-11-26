package cases

import (
	"math"
	"strings"
	"time"
	"unicode"

	"chuzhoe-mesto/backend/internal/platform/validation"
)

type DraftInput struct {
	PlateRaw   string      `json:"plate_raw"`
	AddressRaw string      `json:"address_raw"`
	Narrative  string      `json:"narrative"`
	CapturedAt time.Time   `json:"captured_at"`
	Latitude   *float64    `json:"latitude"`
	Longitude  *float64    `json:"longitude"`
	Revision   int         `json:"revision"`
	ReportType *ReportType `json:"report_type"`
}

func (in *DraftInput) Validate(now time.Time) bool {
	if in.ReportType != nil && *in.ReportType != OrdinaryParking && *in.ReportType != AccessibleParking {
		return false
	}
	in.PlateRaw = strings.TrimSpace(in.PlateRaw)
	in.AddressRaw = strings.TrimSpace(in.AddressRaw)
	if !validation.ValidText(in.PlateRaw, 1, 20) || NormalizePlate(in.PlateRaw) == "" || !validation.ValidText(in.AddressRaw, 1, 500) || !validation.ValidText(in.Narrative, 0, 4000) || in.CapturedAt.IsZero() || in.CapturedAt.After(now.Add(5*time.Minute)) {
		return false
	}
	if (in.Latitude == nil) != (in.Longitude == nil) {
		return false
	}
	if in.Latitude != nil {
		if math.IsNaN(*in.Latitude) || math.IsInf(*in.Latitude, 0) || math.IsNaN(*in.Longitude) || math.IsInf(*in.Longitude, 0) || *in.Latitude < -90 || *in.Latitude > 90 || *in.Longitude < -180 || *in.Longitude > 180 {
			return false
		}
	}
	return true
}

func (in DraftInput) EffectiveReportType() ReportType {
	if in.ReportType == nil {
		return AccessibleParking
	}
	return *in.ReportType
}

func NormalizePlate(v string) string {
	return strings.ToUpper(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '-' {
			return -1
		}
		return r
	}, v))
}
