package authoring

import (
	"errors"
	"fmt"
	"mime"
	"slices"
	"strings"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const MaxLocalAttachmentBytes int64 = 20 << 20

type Attachment struct {
	ID       string             `json:"id"`
	Kind     protocol.InputKind `json:"kind"`
	Name     string             `json:"name"`
	Path     string             `json:"path"`
	DraftRef string             `json:"draftRef"`
	Digest   string             `json:"digest"`
	Alt      string             `json:"alt,omitzero"`
	MIMEType string             `json:"mimeType"`
	Size     int64              `json:"size"`
}

func (a Attachment) Validate() error {
	var problems []error
	if strings.TrimSpace(a.ID) == "" {
		problems = append(problems, errors.New("id is empty"))
	}
	if !slices.Contains([]protocol.InputKind{protocol.InputImage, protocol.InputAttachment}, a.Kind) {
		problems = append(problems, fmt.Errorf("kind %q is invalid", a.Kind))
	}
	if a.Kind == protocol.InputImage && !IsImageMediaType(a.MIMEType) {
		problems = append(problems, fmt.Errorf("image MIME %q is invalid", a.MIMEType))
	}
	if strings.TrimSpace(a.Name) == "" {
		problems = append(problems, errors.New("name is empty"))
	}
	if a.Size < 0 {
		problems = append(problems, errors.New("size is negative"))
	} else if a.Path != "" && a.Size > MaxLocalAttachmentBytes {
		problems = append(problems, fmt.Errorf("size exceeds %d bytes", MaxLocalAttachmentBytes))
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("attachment: %w", err)
	}
	return nil
}

func IsImageMediaType(value string) bool {
	mediaType, _, err := mime.ParseMediaType(value)
	return err == nil && strings.HasPrefix(mediaType, "image/")
}

func (a Attachment) SourceKey() string {
	if a.DraftRef != "" {
		return "draft:" + a.DraftRef
	}
	return "local:" + a.Path
}
