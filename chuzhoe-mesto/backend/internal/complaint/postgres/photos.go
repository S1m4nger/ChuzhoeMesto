package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"chuzhoe-mesto/backend/internal/cases"
	"chuzhoe-mesto/backend/internal/complaint"
	"chuzhoe-mesto/backend/internal/evidence"
	"github.com/jackc/pgx/v5"
)

func LivePhotos(ctx context.Context, tx pgx.Tx, c cases.Case) ([]complaint.Photo, error) {
	rows, err := tx.Query(ctx, `
		SELECT evidence_type, private_object_key, content_sha256, mime, byte_size, created_at, expires_at
		FROM evidence WHERE case_id=$1 AND (evidence_type IN ($2, $3) OR ($4 AND evidence_type=$5))
			AND expires_at > clock_timestamp()
		ORDER BY evidence_type`, c.ID, evidence.Plate, evidence.Wide, c.ReportType != cases.OrdinaryParking, evidence.VehicleRear)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	photos := make([]complaint.Photo, 0, 3)
	for rows.Next() {
		var photo complaint.Photo
		if err := rows.Scan(&photo.Kind, &photo.ObjectKey, &photo.SHA256, &photo.MIME, &photo.Size, &photo.UploadedAt, &photo.ExpiresAt); err != nil {
			return nil, err
		}
		switch photo.MIME {
		case "image/jpeg":
			photo.Filename = "photos/" + photo.Kind + ".jpg"
		case "image/png":
			photo.Filename = "photos/" + photo.Kind + ".png"
		default:
			continue
		}
		if photo.Size > evidence.MaxPhotoBytes || photo.Size < 1 {
			continue
		}
		hash, err := hex.DecodeString(photo.SHA256)
		if err != nil || len(hash) != sha256.Size {
			continue
		}
		photo.SHA256 = strings.ToLower(photo.SHA256)
		photo.UploadedAt = photo.UploadedAt.UTC()
		photos = append(photos, photo)
	}
	return photos, rows.Err()
}
