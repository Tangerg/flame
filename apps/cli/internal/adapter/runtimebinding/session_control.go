package runtimebinding

import (
	"cmp"
	"context"
	json "encoding/json/v2"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/failure"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

var _ session.TransferService = (*Connection)(nil)

func (r *Connection) ReviewRollback(ctx context.Context, target conversation.RollbackTarget) (conversation.RollbackSession, error) {
	var out conversation.RollbackSession
	session, err := r.client.GetSession(ctx, protocol.GetSessionRequest{SessionID: target.SessionID})
	if err != nil {
		return out, classifyError(err)
	}
	boundary := protocol.Boundary{Position: protocol.BoundaryBeginning}
	if target.ToRunID != "" {
		boundary = protocol.Boundary{Position: protocol.BoundaryThrough, RunID: target.ToRunID}
	}
	review, err := r.client.PreviewHistory(ctx, protocol.HistoryProposal{
		SessionKey: protocol.SessionKey{SessionID: target.SessionID, HistoryID: session.HistoryID},
		Kind:       protocol.HistoryRollback, Boundary: boundary, Scope: target.Scope,
	})
	if err != nil {
		return out, classifyError(err)
	}
	return conversation.RollbackSession{RollbackTarget: target, Preview: review.Preview, Removed: review.Removed}, nil
}

func (r *Connection) RollbackSession(input conversation.RollbackSession) mutation.Delivery[conversation.RollbackRestoration] {
	return r.command("history.rollback", protocol.Confirmation{Preview: input.Preview}, r.client.RollbackHistory).
		Reading(func(result *protocol.RollbackResult) (conversation.RollbackRestoration, error) {
			if result.Maintenance.SessionID != input.SessionID || result.Maintenance.State != protocol.MaintenanceCommitted {
				return conversation.RollbackRestoration{}, runtimeContractViolation("rollback returned an unrelated operation")
			}
			restoration := conversation.RollbackRestoration{DroppedCount: input.Removed}
			if draft := result.Draft; draft != nil {
				opening, err := openingDraft(*draft)
				if err != nil {
					return conversation.RollbackRestoration{}, err
				}
				restoration.Opening = opening
			}
			if err := restoration.Validate(); err != nil {
				return conversation.RollbackRestoration{}, runtimeContractViolation("%v", err)
			}
			return restoration, nil
		})
}

func openingDraft(draft protocol.RestoredDraft) (authoring.Message, error) {
	var message authoring.Message
	for _, part := range draft.Blocks {
		switch part.Kind {
		case protocol.BlockText:
			message.Text += part.Text
		case protocol.BlockLink:
			message.Text += part.Label + " " + part.URL
		case protocol.BlockImage, protocol.BlockAttachment:
			c := part.Content
			if c == nil || c.Purpose != "draft" {
				return authoring.Message{}, runtimeContractViolation("rollback attachment has no draft authority")
			}
			size, err := strconv.ParseInt(c.Bytes, 10, 64)
			if err != nil {
				return authoring.Message{}, runtimeContractViolation("rollback attachment has no size: %v", err)
			}
			kind := protocol.InputAttachment
			if part.Kind == protocol.BlockImage {
				kind = protocol.InputImage
			}
			file := authoring.Attachment{ID: draft.ID + "." + c.Ref, Kind: kind, Name: cmp.Or(c.Name, part.Label, "attachment"), MimeType: c.MediaType, Size: size, DraftRef: c.Ref, Digest: c.SHA256}
			message.Attachments = append(message.Attachments, authoring.PlacedAttachment{Attachment: file, Offset: len(message.Text)})
		default:
			return authoring.Message{}, runtimeContractViolation("unsupported opening draft block %q", part.Kind)
		}
	}
	return message, nil
}

func (r *Connection) ExportSession(ctx context.Context, request protocol.ExportHistoryRequest) (session.Document, error) {
	if err := r.requireFeature(protocol.FeatureSessionExport); err != nil {
		return session.Document{}, err
	}
	result, err := r.submit(ctx, "history.export", request, r.client.ExportHistory)
	if err != nil {
		return session.Document{}, err
	}
	if result == nil || result.SessionKey != request.SessionKey || result.Format != request.Format {
		return session.Document{}, runtimeContractViolation("export returned a different session, history or format")
	}
	data, err := r.readContent(ctx, &result.File)
	if err != nil {
		return session.Document{}, err
	}
	document, err := session.NewDocument(result.Format, data)
	if err != nil {
		return session.Document{}, runtimeContractViolation("export session returned an invalid document: %v", err)
	}
	return document, nil
}

func (r *Connection) PreviewImport(ctx context.Context, source session.Document, workspaceID string) (session.ImportChoices, error) {
	var empty session.ImportChoices
	if err := r.requireFeature(protocol.FeatureSessionExport); err != nil {
		return empty, err
	}
	if !source.Importable() {
		return empty, errors.New("import requires a session archive")
	}
	if workspaceID == "" {
		workspace, err := r.Resolve(ctx, "")
		if err != nil {
			return empty, err
		}
		workspaceID = workspace.ID
	}
	data := source.Bytes()
	var archive struct {
		ExportedAt time.Time `json:"exportedAt"`
		Session    struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"session"`
	}
	if err := json.Unmarshal(data, &archive); err != nil || archive.Session.ID == "" {
		return empty, classifyError(protocol.ErrArchiveInvalid)
	}
	commands, err := r.Journal()
	if err != nil {
		return empty, err
	}
	pending, err := commands.Pending()
	if err != nil {
		return empty, err
	}
	in := protocol.PreviewRestoreRequest{Mode: protocol.RestoreCreate, WorkspaceID: workspaceID}
	current, err := r.client.GetSession(ctx, protocol.GetSessionRequest{SessionID: archive.Session.ID})
	if err == nil {
		in.Mode = protocol.RestoreReplace
		in.Existing = &protocol.SessionKey{SessionID: current.ID, HistoryID: current.HistoryID}
	} else if !errors.Is(err, protocol.ErrNotFound) {
		return empty, classifyError(err)
	}
	staged, err := r.stage(ctx, protocol.Upload{Purpose: protocol.ContentRestore, MediaType: "application/json", Data: data})
	if err != nil {
		return empty, err
	}
	in.Ref, in.SHA256 = staged.Ref, staged.SHA256
	preview, err := r.client.PreviewRestore(ctx, in)
	if err != nil {
		return empty, classifyError(err)
	}
	if preview == nil || preview.SessionID != archive.Session.ID || preview.Mode != in.Mode || preview.SHA256 != in.SHA256 || preview.WorkspaceID != workspaceID {
		return empty, runtimeContractViolation("import preview does not match the selected archive or destination")
	}
	choices := session.ImportChoices{
		Title: archive.Session.Title, ExportedAt: archive.ExportedAt, Turns: preview.Roots,
		Current: journal.RestoreSelection{
			SessionID: preview.SessionID, WorkspaceID: preview.WorkspaceID, SHA256: preview.SHA256,
			Mode: preview.Mode, Existing: preview.Existing, Preview: preview.Preview,
		},
		Refusal: refusedImport(preview.BlockedBy),
	}
	for _, entry := range pending {
		original := entry.Restore
		if original != nil && original.SessionID == preview.SessionID && original.WorkspaceID == workspaceID && original.SHA256 == preview.SHA256 {
			choices.Originals = append(choices.Originals, *original)
		}
	}
	if choices.Refusal != nil && len(choices.Originals) == 0 {
		return empty, choices.Refusal
	}
	return choices, nil
}

func refusedImport(blockedBy []string) error {
	if len(blockedBy) == 0 {
		return nil
	}
	reasons := make([]string, len(blockedBy))
	for i, code := range blockedBy {
		reasons[i] = failure.Explain(&protocol.FailureData{Code: code})
	}
	return errors.New(strings.Join(reasons, ", "))
}

func (r *Connection) ImportSession(ctx context.Context, selection journal.RestoreSelection) (conversation.Session, error) {
	const method = "history.restore"
	request := protocol.Confirmation{Preview: selection.Preview}
	result, err := r.carryOut(ctx, journal.Write{Method: method, Action: request, Restore: &selection}, r.command(method, request, r.client.RestoreHistory))
	if err != nil {
		return conversation.Session{}, err
	}
	return r.projectSessionResult(ctx, "import session", selection.SessionID, &result.Session, nil)
}
