package protocol

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

type Content struct {
	Source    *Source   `json:"source,omitzero"`
	Ref       string    `json:"ref"`
	Purpose   string    `json:"purpose"`
	SHA256    string    `json:"sha256"`
	Bytes     string    `json:"bytes"`
	MediaType string    `json:"mediaType"`
	Name      string    `json:"name,omitempty"`
	ExpiresAt time.Time `json:"expiresAt,omitzero"`
}

type ContentDecision struct {
	State   string  `json:"state"`
	Receipt Receipt `json:"receipt"`
	Value   Content `json:"value"`
}

// Upload carries bytes directly and must never pass through a JSON-RPC envelope.
type Upload struct {
	Scope, Key, Purpose, Name, MediaType string
	Data                                 []byte
}

func ContentDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
