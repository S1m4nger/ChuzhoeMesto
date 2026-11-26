package evidence

import (
	"context"
	"time"
)

const MaxPhotoBytes = 8 * 1024 * 1024
const ReporterPhotoLimit = 200

const (
	Plate       = "plate"
	VehicleRear = "vehicle_rear"
	Wide        = "wide"
)

// ObjectStore is private: object names never come from a request or enter an API response.
type ObjectStore interface {
	Ready(context.Context) error
	Put(context.Context, string, []byte, string) error
	Get(context.Context, string) ([]byte, error)
	Delete(context.Context, string) error
	Older(context.Context, time.Time, string, int) ([]string, string, error)
}
type Metadata struct {
	ID         string    `json:"id"`
	Type       string    `json:"evidence_type"`
	MIME       string    `json:"mime"`
	ByteSize   int64     `json:"byte_size"`
	CreatedAt  time.Time `json:"created_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	PreviewURL string    `json:"preview_url"`
}
