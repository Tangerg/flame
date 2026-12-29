package runs

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"
)

// NewItemID issues an opaque identity. Order belongs to the transcript,
// even when a resumed executor loads only the Items it can still change.
func NewItemID() identity.ItemID { return derivedItemID(rand.Text()) }

func derivedItemID(entropy string) identity.ItemID {
	id, err := identity.NewItem(entropy)
	if err != nil {
		panic(fmt.Sprintf("runs: derived item identity %q is invalid: %v", entropy, err))
	}
	return id
}

func steerItemID(key string) identity.ItemID {
	digest := sha256.Sum256([]byte(string(CommandSteerInput) + ":" + key))
	return derivedItemID(hex.EncodeToString(digest[:]))
}
