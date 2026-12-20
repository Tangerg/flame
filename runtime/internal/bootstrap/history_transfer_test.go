package bootstrap

import (
	"context"
	"crypto/rand"
	json "encoding/json/v2"
	"errors"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (a *protocolFixture) exportFile(ctx context.Context, id string, format protocol.ExportFormat) ([]byte, error) {
	info, err := a.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: id})
	if err != nil {
		return nil, err
	}
	endpoint := a.host.Endpoint()
	result, err := endpoint.Call[protocol.ExportHistoryRequest, *protocol.Exported](ctx, "history.export", protocol.ExportHistoryRequest{SessionKey: info.Key(), Format: format}, protocol.CommandOptions{IdempotencyKey: rand.Text()})
	if err != nil {
		return nil, err
	}
	file, err := endpoint.ReadContent(ctx, result.File.Ref)
	if err != nil {
		return nil, err
	}
	if result.SessionKey != info.Key() || result.Format != format || result.File.SHA256 != protocol.ContentDigest(file.Data) {
		return nil, errors.New("exported content did not match its receipt")
	}
	return file.Data, nil
}
func (a *protocolFixture) exportArchive(ctx context.Context, id string) (*protocol.Archive, error) {
	data, err := a.exportFile(ctx, id, protocol.ExportArchive)
	if err != nil {
		return nil, err
	}
	var archive protocol.Archive
	if err := json.Unmarshal(data, &archive, json.RejectUnknownMembers(true)); err != nil {
		return nil, err
	}
	return &archive, nil
}

func previewArchive(ctx context.Context, endpoint *delivery.Endpoint, archive protocol.Archive, workspaceID string) (*protocol.RestorePreview, error) {
	data, err := json.Marshal(archive)
	if err != nil {
		return nil, err
	}
	staged, _, err := endpoint.StageContent(ctx, protocol.Upload{Purpose: "restore", MediaType: "application/json", Scope: endpoint.Scope(ctx), Key: rand.Text(), Data: data}, rand.Text(), protocol.ContentDigest(data))
	if err != nil {
		return nil, err
	}
	input := protocol.PreviewRestoreRequest{Ref: staged.Value.Ref, SHA256: staged.Value.SHA256, Mode: protocol.RestoreCreate, WorkspaceID: workspaceID}
	current, err := endpoint.Call[protocol.GetSessionRequest, *protocol.SessionInfo](ctx, delivery.SessionsGet, protocol.GetSessionRequest{SessionID: archive.Session.ID}, protocol.CommandOptions{})
	if err == nil {
		input.Mode = protocol.RestoreReplace
		input.Existing = new(current.Key())
		if input.WorkspaceID == "" {
			input.WorkspaceID = current.WorkspaceID
		}
	} else if !errors.Is(err, protocol.ErrNotFound) {
		return nil, err
	}
	if input.WorkspaceID == "" {
		workspace, err := endpoint.Call[protocol.ResolveWorkspaceRequest, *protocol.Workspace](ctx, delivery.WorkspacesResolve, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorDefault}}, protocol.CommandOptions{})
		if err != nil {
			return nil, err
		}
		input.WorkspaceID = workspace.ID
	}
	return endpoint.Call[protocol.PreviewRestoreRequest, *protocol.RestorePreview](ctx, "history.previewRestore", input, protocol.CommandOptions{})
}
func reviewArchive(t *testing.T, endpoint *delivery.Endpoint, archive protocol.Archive, workspaceID string) protocol.Confirmation {
	t.Helper()
	preview, err := previewArchive(t.Context(), endpoint, archive, workspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.BlockedBy) != 0 {
		t.Fatalf("blocked by %v", preview.BlockedBy)
	}
	return protocol.Confirmation{Preview: preview.Preview}
}
func restoreArchive(ctx context.Context, endpoint *delivery.Endpoint, archive protocol.Archive) (*protocol.Restored, error) {
	preview, err := previewArchive(ctx, endpoint, archive, "")
	if err != nil {
		return nil, err
	}
	return endpoint.Call[protocol.Confirmation, *protocol.Restored](ctx, "history.restore", protocol.Confirmation{Preview: preview.Preview}, protocol.CommandOptions{IdempotencyKey: rand.Text()})
}
