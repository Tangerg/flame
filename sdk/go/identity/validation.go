package identity

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

func ValidateResource(kind, value string, maximumCharacters int) error {
	if err := ValidateText(value, maximumCharacters); err != nil {
		return fmt.Errorf("%s identity %w", kind, err)
	}
	return nil
}

func ValidateText(value string, maximumCharacters int) error {
	if value == "" {
		return errors.New("is empty")
	}
	if !utf8.ValidString(value) {
		return errors.New("is not valid UTF-8")
	}
	if len(value) > maximumCharacters {
		if characters := utf8.RuneCountInString(value); characters > maximumCharacters {
			return fmt.Errorf("has %d characters, maximum is %d", characters, maximumCharacters)
		}
	}
	for _, character := range value {
		if unicode.IsSpace(character) || !unicode.IsPrint(character) {
			return errors.New("contains whitespace or a non-printing character")
		}
	}
	return nil
}

func ValidateURISafeASCII(value string, maximumBytes int) error {
	const allowed = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._:-"
	if value == "" || len(value) > maximumBytes || strings.TrimLeft(value, allowed) != "" {
		return fmt.Errorf("must contain 1 to %d URI-safe ASCII bytes", maximumBytes)
	}
	return nil
}

// Hex identities encode whole bytes, two digits per byte.
func ValidateLowercaseHex(value string, characters int) error {
	if len(value) != characters || characters%2 != 0 || strings.TrimLeft(value, "0123456789abcdef") != "" {
		return fmt.Errorf("must contain exactly %d lowercase hexadecimal characters", characters)
	}
	return nil
}
