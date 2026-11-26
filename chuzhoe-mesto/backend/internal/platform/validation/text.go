package validation

import (
	"strings"
	"unicode/utf8"
)

func ValidText(v string, min, max int) bool {
	n := utf8.RuneCountInString(v)
	return utf8.ValidString(v) && n >= min && n <= max && !strings.ContainsRune(v, 0)
}
