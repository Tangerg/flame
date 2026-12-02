package runtimebinding

import (
	"context"
	"encoding/base64"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

var _ session.TransferService = (*Connection)(nil)

func (r *Connection) RollbackSession(ctx context.Context, input conversation.RollbackSession) (conversation.RollbackRestoration, error) {
	if err := input.Validate(); err != nil {
		return conversation.RollbackRestoration{}, err
	}
	options, err := r.commandOptionsFor(input.CommandID)
	if err != nil {
		return conversation.RollbackRestoration{}, err
	}
	response, err := r.client.RollbackSession(ctx, input.Parameters(), options)
	if err != nil {
		return conversation.RollbackRestoration{}, classifyError(err)
	}
	return rollbackRestoration(input.RollbackTarget, response)
}

func rollbackRestoration(target conversation.RollbackTarget, response *protocol.RollbackSessionResponse) (conversation.RollbackRestoration, error) {
	if response == nil || response.Session == nil {
		return conversation.RollbackRestoration{}, runtimeContractViolation("rollback session returned an incomplete result")
	}
	if response.Session.ID != target.SessionID {
		return conversation.RollbackRestoration{}, runtimeContractViolation("rollback session returned session %q for %q", response.Session.ID, target.SessionID)
	}
	seen := make(map[string]struct{}, len(response.DroppedRuns))
	var opening []protocol.ContentBlock
	for _, dropped := range response.DroppedRuns {
		if dropped.Run.SessionID != target.SessionID {
			return conversation.RollbackRestoration{}, runtimeContractViolation("rollback session %q returned dropped run %q from %q", target.SessionID, dropped.Run.ID, dropped.Run.SessionID)
		}
		if _, duplicate := seen[dropped.Run.ID]; duplicate {
			return conversation.RollbackRestoration{}, runtimeContractViolation("rollback session repeats dropped run %q", dropped.Run.ID)
		}
		seen[dropped.Run.ID] = struct{}{}
		for index, part := range dropped.UserInput {
			if part.Type != protocol.ContentBlockImage {
				continue
			}
			if err := validateRollbackImage(part.Data); err != nil {
				return conversation.RollbackRestoration{}, runtimeContractViolation("rollback dropped run %s image %d: %v", dropped.Run.ID, index+1, err)
			}
		}
		if len(opening) == 0 {
			opening = dropped.UserInput
		}
	}
	restoration := conversation.RollbackRestoration{DroppedCount: len(response.DroppedRuns)}
	var text []string
	for _, part := range opening {
		switch part.Type {
		case protocol.ContentBlockText:
			text = append(text, part.Text)
		case protocol.ContentBlockReference:
			text = append(text, conversation.ReferenceText(part))
		case protocol.ContentBlockImage:
			restoration.OpeningImages++
		}
	}
	restoration.OpeningText = strings.Join(text, "\n\n")
	if err := restoration.ValidateFor(target); err != nil {
		return conversation.RollbackRestoration{}, runtimeContractViolation("rollback session: %v", err)
	}
	return restoration, nil
}

func validateRollbackImage(encoded string) error {
	encoded = strings.ReplaceAll(encoded, "\r", "")
	encoded = strings.ReplaceAll(encoded, "\n", "")
	if encoded == "" {
		return errors.New("empty image data")
	}
	// A receipt needs only the image count. Full chunks end on a base64
	// quantum and only the final chunk may contain padding.
	const decodedChunkBytes = 3 << 10
	var decoded [decodedChunkBytes]byte
	width := base64.StdEncoding.EncodedLen(len(decoded))
	for len(encoded) > width {
		if _, err := base64.RawStdEncoding.Decode(decoded[:], []byte(encoded[:width])); err != nil {
			return err
		}
		encoded = encoded[width:]
	}
	_, err := base64.StdEncoding.Decode(decoded[:], []byte(encoded))
	return err
}

func (r *Connection) ExportSession(ctx context.Context, request session.ExportRequest) (session.Document, error) {
	if err := request.Validate(); err != nil {
		return session.Document{}, err
	}
	if err := r.requireFeature(protocol.FeatureSessionExport); err != nil {
		return session.Document{}, err
	}
	response, err := r.client.ExportSession(ctx, protocol.ExportSessionRequest{
		SessionID: request.SessionID, Format: request.Format,
	}, r.callOptions())
	if err != nil {
		return session.Document{}, classifyError(err)
	}
	if response == nil {
		return session.Document{}, runtimeContractViolation("export session returned nil")
	}
	if request.Format != response.Format {
		return session.Document{}, runtimeContractViolation("export session returned format %q, want %q", response.Format, request.Format)
	}
	var body []byte
	switch request.Format {
	case protocol.ExportFormatMarkdown:
		if response.Artifact != nil || response.Markdown == "" {
			return session.Document{}, runtimeContractViolation("export session returned a malformed Markdown result")
		}
		body = []byte(response.Markdown)
	case protocol.ExportFormatJSON:
		if response.Artifact == nil || response.Markdown != "" {
			return session.Document{}, runtimeContractViolation("export session returned a malformed JSON result")
		}
		if response.Artifact.Session.ID != request.SessionID {
			return session.Document{}, runtimeContractViolation(
				"export session returned artifact for %q, want %q",
				response.Artifact.Session.ID, request.SessionID,
			)
		}
		body, err = json.Marshal(response.Artifact, json.Deterministic(true))
		if err != nil {
			return session.Document{}, runtimeContractViolation("export session artifact cannot be encoded: %v", err)
		}
	}
	document, err := session.NewDocument(request.Format, body)
	if err != nil {
		return session.Document{}, runtimeContractViolation("export session returned an invalid document: %v", err)
	}
	return document, nil
}

func (r *Connection) ImportSession(ctx context.Context, request session.ImportRequest) (conversation.Session, error) {
	if err := request.Validate(); err != nil {
		return conversation.Session{}, err
	}
	if err := r.requireFeature(protocol.FeatureSessionExport); err != nil {
		return conversation.Session{}, err
	}
	var artifact protocol.SessionArtifact
	if _, err := protocol.DecodeRequest(request.Artifact.Bytes(), &artifact); err != nil {
		return conversation.Session{}, fmt.Errorf("import session: decode artifact: %w", err)
	}
	options := r.commandOptions()
	response, err := r.client.ImportSession(ctx, protocol.ImportSessionRequest{Artifact: artifact}, options)
	if err != nil {
		return conversation.Session{}, classifyError(err)
	}
	if response == nil || response.Session == nil {
		return conversation.Session{}, runtimeContractViolation("import session returned an incomplete result")
	}
	return projectSessionResult("import session", artifact.Session.ID, response.Session, nil)
}
