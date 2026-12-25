package session

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	MaximumDocumentBytes = protocol.MaximumArchiveBytes
)

func ParseDocumentFormat(value string) (protocol.ExportFormat, error) {
	format := protocol.ExportFormat(strings.ToLower(strings.TrimSpace(value)))
	if documentExtension(format) == "" {
		return "", fmt.Errorf("the export format %q is not supported, use archive, markdown or trajectory", strings.TrimSpace(value))
	}
	return format, nil
}

func documentExtension(format protocol.ExportFormat) string {
	switch format {
	case protocol.ExportMarkdown:
		return ".md"
	case protocol.ExportArchive, protocol.ExportTrajectory:
		return ".json"
	default:
		return ""
	}
}

type Document struct {
	format protocol.ExportFormat
	body   []byte
}

func NewDocument(format protocol.ExportFormat, body []byte) (Document, error) {
	body, err := validateDocumentBody(format, body)
	if err != nil {
		return Document{}, err
	}
	return Document{format: format, body: slices.Clone(body)}, nil
}

func validateDocumentBody(format protocol.ExportFormat, body []byte) ([]byte, error) {
	switch format {
	case protocol.ExportMarkdown, protocol.ExportArchive, protocol.ExportTrajectory:
	default:
		return nil, fmt.Errorf("the document format %q is not supported", format)
	}
	if len(body) > MaximumDocumentBytes {
		return nil, fmt.Errorf("the document is larger than %d MiB", MaximumDocumentBytes>>20)
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, errors.New("the document is empty")
	}
	if !utf8.Valid(body) {
		return nil, errors.New("the document is not valid UTF-8")
	}
	if format != protocol.ExportMarkdown && !jsontext.Value(body).IsValid() {
		return nil, errors.New("the document is not valid JSON")
	}
	return body, nil
}

func (d Document) Format() protocol.ExportFormat { return d.format }
func (d Document) Extension() string             { return documentExtension(d.format) }
func (d Document) Bytes() []byte                 { return slices.Clone(d.body) }

func (d Document) Validate() error {
	_, err := validateDocumentBody(d.format, d.body)
	return err
}

func (d Document) Importable() bool {
	return d.format == protocol.ExportArchive && d.Validate() == nil
}

type ImportReview struct {
	workbench.RestoreSelection
	Original authoring.CommandID
}

type ImportChoices struct {
	Title      string
	ExportedAt time.Time
	Turns      int
	Current    ImportReview
	// Originals are earlier imports of the same document without an answer. A
	// refusal of the current one leaves only these.
	Originals []ImportReview
	Refusal   error
}

type TransferService interface {
	ExportSession(context.Context, protocol.ExportHistoryRequest) (Document, error)
	PreviewImport(ctx context.Context, source Document, workspaceID string) (ImportChoices, error)
	ImportSession(context.Context, ImportReview) (conversation.Session, error)
}
