package validation

import (
	"encoding/hex"
	"strings"
)

func ValidUUID(v string) bool {
	if len(v) != 36 || v[8] != '-' || v[13] != '-' || v[18] != '-' || v[23] != '-' {
		return false
	}
	raw := strings.ReplaceAll(v, "-", "")
	_, err := hex.DecodeString(raw)
	return len(raw) == 32 && err == nil
}
