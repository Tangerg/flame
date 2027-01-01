package bootstrap

import (
	"context"
	"crypto/rand"
	json "encoding/json/v2"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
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
	staged, _, err := endpoint.StageContent(ctx, protocol.Upload{Purpose: "restore", MediaType: "application/json", Scope: endpoint.Scope(ctx), Key: rand.Text(), Data: data}, rand.Text(), nil)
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
	picture, _, err := endpoint.StageContent(ctx, image, image.Key, nil)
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

func TestRestoredInputStaysSettledWhenTheRunEndedAtTheUnixEpoch(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	ctx := t.Context()
	_, api, _ := openProtocolRuntime(t, chat.ModelFunc(func(context.Context, *chat.Request) (*chat.Response, error) {
		return nil, errors.New("reply lost after dispatch")
	}))
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "No answer"}})
	if err != nil {
		t.Fatal(err)
	}
	_, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Answer this."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "unanswered input")
	archive, err := api.exportArchive(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(archive.Runs) != 1 || len(archive.UnappliedInputs) != 0 || len(archive.Items) != 1 || archive.Items[0].Body.Delivery == nil || archive.Items[0].Body.Delivery.Observation != protocol.ObservationUnknown {
		t.Fatalf("expected one unanswered input: %+v", archive.Items)
	}
	item := &archive.Items[0]
	admission := item.Body.Delivery
	item.Body.Delivery = nil
	if _, err := previewArchive(ctx, api.host.Endpoint(), *archive, session.WorkspaceID); !errors.Is(err, protocol.ErrArchiveInvalid) {
		t.Fatalf("user message without an admission: %v", err)
	}
	item.Body.Delivery = admission
	end := time.Unix(0, 0).UTC()
	start := end.Add(-time.Minute)
	archive.Session.CreatedAt, archive.Session.UpdatedAt = start, end
	archive.Runs[0].StartedAt, archive.Runs[0].EndedAt = start, end
	want := *admission
	want.AcceptedAt, want.ResolvedAt = start, start
	item.CreatedAt, item.FinishedAt = start, start
	item.Body.Delivery = &want
	t.Setenv("FLAME_HOME", t.TempDir())
	destination, reader, _ := openProtocolRuntime(t, newReplyStub("unused"))
	restored, err := restoreArchive(ctx, destination.Endpoint(), *archive)
	if err != nil {
		t.Fatal(err)
	}
	input, err := reader.query[*protocol.InputRecord](ctx, "inputs.get", protocol.GetInputRequest{SessionKey: restored.Session.Key(), UserItemID: want.UserItemID})
	if err != nil || input.Delivery != want {
		t.Errorf("restored input: %+v, %v, want %+v", input, err, want)
	}
	again, err := reader.exportArchive(ctx, restored.Session.ID)
	if err != nil || len(again.UnappliedInputs) != 0 || len(again.Items) != 1 || again.Items[0].Body.Delivery == nil || *again.Items[0].Body.Delivery != want {
		t.Fatalf("settled input changed across export: %+v, %v", again, err)
	}
}
