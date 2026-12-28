package session

import (
	"errors"
	"strings"
	"unicode/utf8"
)

const MaximumCatalogSearchCharacters = 1024

func NormalizeCatalogText(value string) (string, error) {
	if !utf8.ValidString(value) {
		return "", errors.New("text is not valid UTF-8")
	}
	if strings.ContainsRune(value, 0) {
		return "", errors.New("text contains NUL")
	}
	return strings.ToLower(value), nil
}
