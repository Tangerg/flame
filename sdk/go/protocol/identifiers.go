package protocol

import (
	"fmt"
	"regexp"
)

const MaximumIdempotencyKeyCharacters = 128
const MinimumIdempotencyKeyCharacters = 22

// Command identities cross JSON, URL and HTTP header boundaries unchanged.
const IdempotencyKeyPattern = `^[A-Za-z0-9_-]+$`

var idempotencyKeyPattern = regexp.MustCompile(IdempotencyKeyPattern)

func ValidateIdempotencyKey(key string) error {
	if len(key) < MinimumIdempotencyKeyCharacters || len(key) > MaximumIdempotencyKeyCharacters || !idempotencyKeyPattern.MatchString(key) {
		return fmt.Errorf("command key must contain %d to %d URL-safe characters", MinimumIdempotencyKeyCharacters, MaximumIdempotencyKeyCharacters)
	}
	return nil
}
