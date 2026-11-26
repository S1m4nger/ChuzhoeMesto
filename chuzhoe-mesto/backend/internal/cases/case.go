package cases

import (
	"time"

	"chuzhoe-mesto/backend/internal/evidence"
)

type ReportType string

const (
	OrdinaryParking   ReportType = "parking"
	AccessibleParking ReportType = "accessible_parking"
)

type Case struct {
	ID                  string              `json:"id"`
	PlateRaw            string              `json:"plate_raw"`
	AddressRaw          string              `json:"address_raw"`
	Narrative           string              `json:"narrative"`
	CapturedAt          time.Time           `json:"captured_at"`
	Status              string              `json:"status"`
	CreatedAt           time.Time           `json:"created_at"`
	Revision            int                 `json:"revision"`
	ReportType          ReportType          `json:"report_type"`
	Latitude            *float64            `json:"latitude,omitempty"`
	Longitude           *float64            `json:"longitude,omitempty"`
	Evidence            []evidence.Metadata `json:"evidence"`
	RequiresVehicleRear bool                `json:"-"`
}

func (c Case) RearPhotoRequired() bool {
	// Older finalized accessibility reports can still have a two-photo package.
	return c.ReportType != OrdinaryParking && (c.Status == Draft || c.RequiresVehicleRear)
}
