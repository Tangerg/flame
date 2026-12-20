package protocol

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

//flame:enum
type ContentPurpose string

const (
	ContentAttachment ContentPurpose = "attachment"
	ContentRestore    ContentPurpose = "restore"
	ContentPackage    ContentPurpose = "package"
	ContentArchive    ContentPurpose = "archive"
	ContentTrajectory ContentPurpose = "trajectory"
	ContentAsset      ContentPurpose = "asset"
	ContentModule     ContentPurpose = "module"
	ContentFile       ContentPurpose = "file"
	ContentResult     ContentPurpose = "result"
	ContentDraft      ContentPurpose = "draft"
	ContentContract   ContentPurpose = "contract"
)

type Content struct {
	Source    *Source        `json:"source,omitzero"`
	Ref       string         `json:"ref"`
	Purpose   ContentPurpose `json:"purpose"`
	SHA256    string         `json:"sha256"`
	Bytes     string         `json:"bytes"`
	MediaType string         `json:"mediaType"`
	Name      string         `json:"name,omitempty"`
	ExpiresAt time.Time      `json:"expiresAt,omitzero"`
}

type ContentDecision struct {
	State   DecisionState `json:"state"`
	Receipt Receipt       `json:"receipt"`
	Value   Content       `json:"value"`
}

// Upload carries bytes directly and must never pass through a JSON-RPC envelope.
type Upload struct {
	Scope, Key, Name, MediaType string
	Purpose                     ContentPurpose
	Data                        []byte
}

func ContentDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
