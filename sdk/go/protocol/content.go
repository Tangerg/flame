package protocol

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"mime"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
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

// Intent describes the bytes before the store assigns a reference and expiry.
func (upload Upload) Intent() (Content, error) {
	media, params, err := mime.ParseMediaType(upload.MediaType)
	name := upload.Name
	if err != nil || !strings.Contains(media, "/") || strings.Contains(media, "*") ||
		!utf8.ValidString(name) || len(name) > 255 || strings.ContainsAny(name, `/\:`) || name == "." || name == ".." || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return Content{}, InvalidParameters(errors.New("invalid upload metadata"))
	}
	return Content{Purpose: upload.Purpose, MediaType: mime.FormatMediaType(media, params), Name: name, SHA256: ContentDigest(upload.Data), Bytes: strconv.Itoa(len(upload.Data))}, nil
}

func (content Content) MatchesUpload(intent Content) bool {
	return content.Ref != "" && content.SHA256 == intent.SHA256 && content.Purpose == intent.Purpose && content.Name == intent.Name && content.Bytes == intent.Bytes && content.MediaType == intent.MediaType
}

func ContentDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
