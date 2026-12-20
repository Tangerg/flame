package operation

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/sdk/go/identity"
)

const (
	ReplayNamespacePrefix        = "idp_"
	ReplayNamespaceEntropyBytes  = 16
	replayNamespaceHexCharacters = ReplayNamespaceEntropyBytes * 2
)

var replayNamespacePattern = fmt.Sprintf(
	`^%s[0-9a-f]{%d}$`,
	ReplayNamespacePrefix,
	replayNamespaceHexCharacters,
)

var errIdempotencyNamespaceForm = errors.New("idempotency namespace must use the canonical idp lowercase-hex form")

// The store and its writable generation survive process restarts. Renewing a
// grant or a Realm must not change the principal's command or receipt domain.
type StoreIdentity struct {
	ID, Generation string
}

func (i StoreIdentity) Validate() error {
	for _, value := range []string{i.ID, i.Generation} {
		if err := identity.ValidateLowercaseHex(value, replayNamespaceHexCharacters); err != nil {
			return err
		}
	}
	return nil
}

func (i StoreIdentity) Scope(ctx context.Context) string {
	source := ScopedKey(ctx, i.ID+"\x00"+i.Generation)
	return ReplayNamespacePrefix + scopedIdentity("flame.scope", source)[:replayNamespaceHexCharacters]
}

func ValidateReplayNamespace(text string) error {
	digest, ok := strings.CutPrefix(text, ReplayNamespacePrefix)
	if !ok || identity.ValidateLowercaseHex(digest, replayNamespaceHexCharacters) != nil {
		return errIdempotencyNamespaceForm
	}
	return nil
}

func ReplayNamespacePattern() string { return replayNamespacePattern }
