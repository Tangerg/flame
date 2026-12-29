package bootstrap

import (
	"context"
	"crypto/rand"
	json "encoding/json/v2"
	"errors"
	"slices"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (f *protocolFixture) exportFile(ctx context.Context, id string, format protocol.ExportFormat) ([]byte, error) {
	info, err := f.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: id})
	if err != nil {
		return nil, err
	}
	endpoint := f.host.Endpoint()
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
func (f *protocolFixture) exportArchive(ctx context.Context, id string) (*protocol.Archive, error) {
	data, err := f.exportFile(ctx, id, protocol.ExportArchive)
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

func TestTrajectoryBudgetIncludesAdmittedInputs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	host, api, stores := openProtocolRuntime(t, newReplyStub("Reviewed."))
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{
		SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home), Title: "Inspect an image"},
	})
	if err != nil {
		t.Fatal(err)
	}
	const encodedSize = 2 << 20
	endpoint := host.Endpoint()
	image := protocol.Upload{
		Scope: endpoint.Scope(ctx), Key: fixtureCommandKey("original"), Purpose: protocol.ContentAttachment,
		MediaType: "image/png", Data: make([]byte, encodedSize*3/4),
	}
	picture, _, err := endpoint.StageContent(ctx, image, image.Key, protocol.ContentDigest(image.Data))
	if err != nil {
		t.Fatal(err)
	}
	_, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{
		{Kind: protocol.InputText, Text: "Which details should I review?"},
		{Kind: protocol.InputImage, Ref: picture.Value.Ref, SHA256: picture.Value.SHA256, Alt: "Review slide"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "image turn")

	// The first turn stores the image in its admission, conversation and
	// model request. Fill the remaining budget with conversation history.
	id := testsupport.MustSessionID(session.ID)
	messages, err := stores.Conversations.Read(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	extra := sessions.MaximumTrajectoryExportBytes/encodedSize - 3
	if err := stores.Conversations.Write(ctx, id, slices.Repeat(messages[:1], extra)...); err != nil {
		t.Fatal(err)
	}
	if data, err := api.exportFile(ctx, session.ID, protocol.ExportTrajectory); !errors.Is(err, protocol.ErrExportTooLarge) {
		t.Fatalf("over-budget trajectory returned %d bytes and %v", len(data), err)
	}
}
