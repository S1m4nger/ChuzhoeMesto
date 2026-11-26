package identity

import (
	"errors"

	"chuzhoe-mesto/backend/internal/platform/validation"
)

func BootstrapEmail(rawEmail, password string) (string, error) {
	email, ok := NormalizeEmail(rawEmail)
	if !ok || !validation.ValidText(password, 16, 128) {
		return "", errors.New("ADMIN_EMAIL and ADMIN_PASSWORD (16–128 characters) must both be valid")
	}
	return email, nil
}
