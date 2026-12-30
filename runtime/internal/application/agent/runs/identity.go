package runs

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"

	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/google/uuid"
)

func NewRunID() identity.RunID { return mustIdentity(identity.NewRun(uuid.NewString())) }

func newSegmentID() identity.SegmentID { return mustIdentity(identity.NewSegment(uuid.NewString())) }

// Order belongs to the transcript, even on resume with only the open Items.
func NewItemID() identity.ItemID { return mustIdentity(identity.NewItem(rand.Text())) }

func mustIdentity[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func steerItemID(key string) identity.ItemID {
	digest := sha256.Sum256([]byte(string(CommandSteerInput) + ":" + key))
	return mustIdentity(identity.NewItem(hex.EncodeToString(digest[:])))
}
