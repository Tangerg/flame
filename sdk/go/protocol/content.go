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

// MaximumContentBytes bounds a complete binary response, including plugin
// archives which can be larger than an RPC envelope.
const MaximumContentBytes = 256 << 20

//flame:enum
type ContentPurpose string

const (
	ContentAttachment ContentPurpose = "attachment"
	ContentRestore    ContentPurpose = "restore"
	ContentPackage    ContentPurpose = "package"
	ContentArchive    ContentPurpose = "archive"
	ContentTrajectory ContentPurpose = "trajectory"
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
func (u Upload) Intent() (Content, error) {
	media, params, err := mime.ParseMediaType(u.MediaType)
	name := u.Name
	if err != nil || !strings.Contains(media, "/") || strings.Contains(media, "*") ||
		!utf8.ValidString(name) || len(name) > 255 || strings.ContainsAny(name, `/\:`) || name == "." || name == ".." || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return Content{}, InvalidParameters(errors.New("invalid upload metadata"))
	}
	return Content{Purpose: u.Purpose, MediaType: mime.FormatMediaType(media, params), Name: name, SHA256: ContentDigest(u.Data), Bytes: strconv.Itoa(len(u.Data))}, nil
}

func (c Content) MatchesUpload(intent Content) bool {
	return c.Ref != "" && c.SHA256 == intent.SHA256 && c.Purpose == intent.Purpose && c.Name == intent.Name && c.Bytes == intent.Bytes && c.MediaType == intent.MediaType
}

func (c Content) MatchesRepresentation(size int64, digest string) bool {
	return c.Bytes == strconv.FormatInt(size, 10) && c.SHA256 == digest
}

func ContentDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
