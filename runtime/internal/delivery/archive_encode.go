package delivery

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
)

func makeArchive(ctx context.Context, snapshot sessions.ExportSnapshot, includeChildren bool) (*protocol.Archive, error) {
	session := snapshot.Info.Session
	art := &protocol.Archive{Format: protocol.ArchiveFormat, Revision: protocol.Version, ExportedAt: time.Now().UTC(), Session: protocol.ArchiveSession{
		ID: session.ID().String(), InheritedThrough: snapshot.Info.InheritedThrough.String(), Title: session.Title(), CreatedAt: session.CreatedAt(), UpdatedAt: session.UpdatedAt(), Isolated: session.Isolated(), Favorite: snapshot.Info.Preferences.Favorite, WorkspaceLabel: filepath.Base(session.Workspace().Path()), Model: presentDefaults(session.Defaults()).Model,
	}}
	if current, authored := snapshot.Info.Plan.Authored(); authored {
		art.Plan = presentPlan(art.Session.ID, current.Snapshot())
	}
	blobs := archiveBlobs{}
	projection := itemProjection{reference: blobs.reference, children: includeChildren}
	for _, input := range snapshot.UnappliedInputs {
		delivery := presentDelivery(input)
		blocks, err := projection.blocks(ctx, protocol.SessionKey{}, delivery.UserItemID, input.Body.Content)
		if err != nil {
			return nil, err
		}
		art.UnappliedInputs = append(art.UnappliedInputs, protocol.InputRecord{Delivery: delivery, Blocks: blocks})
	}
	through := 0
	hiddenRuns := map[string]bool{}
	for _, r := range snapshot.Runs {
		if !includeChildren && !r.Lineage().IsRoot() {
			hiddenRuns[r.ID().String()] = true
			continue
		}
		value, err := archiveRun(r)
		if err != nil {
			return nil, err
		}
		if r.Lineage().IsRoot() {
			end, ok := r.MessageMark().Count()
			if !ok || end < through || end > len(snapshot.Messages) {
				return nil, fmt.Errorf("invalid conversation watermark for run %q", r.ID())
			}
			value.Messages, err = archiveMessages(snapshot.Messages[through:end])
			if err != nil {
				return nil, err
			}
			through = end
		}
		art.Runs = append(art.Runs, value)
	}
	if through != len(snapshot.Messages) {
		return nil, errors.New("conversation contains unowned messages")
	}
	offloads := map[transcript.ToolResultID]transcript.ToolResultBlob{}
	for _, blob := range snapshot.ToolResults {
		offloads[blob.ID] = blob
	}
	for _, row := range snapshot.Items {
		if hiddenRuns[row.RunID().String()] {
			if ref, ok := row.ToolResultRef(); ok {
				delete(offloads, ref.ID)
			}
			continue
		}
		source := row.Body()
		item, err := projection.item(ctx, row, source)
		if err != nil {
			return nil, err
		}
		if item.State == protocol.ItemOpen || item.Body.Type == protocol.BodyRestricted || item.Body.Type == protocol.BodyDeferred || item.FinishedAt.IsZero() {
			return nil, fmt.Errorf("item %q cannot be archived", item.ID)
		}
		value := protocol.ArchiveItem{ID: item.ID, RunID: item.RunID, Kind: item.Kind, State: item.State, CreatedAt: item.CreatedAt, FinishedAt: item.FinishedAt, Body: item.Body}
		switch body := source.(type) {
		case transcript.AgentMessageBody:
			block := 0
			for _, part := range body.Content {
				if len(part.Citations) > 0 {
					value.Citations = append(value.Citations, protocol.ArchiveCitations{Block: block, Values: part.Citations})
				}
				block += 1 + len(part.Citations)
			}
		case transcript.CompactionBody:
			replay, err := archiveMessages(body.Replay)
			if err != nil {
				return nil, err
			}
			value.Compaction = &protocol.ArchiveCompaction{CoveredMessages: body.CoveredMessages, Replay: replay}
		case transcript.ToolCallBody:
			value.Invocation, err = archiveTool(body, &blobs, offloads)
			if err != nil {
				return nil, err
			}
		}
		art.Items = append(art.Items, value)
	}
	if len(offloads) != 0 {
		return nil, errors.New("unreferenced tool result")
	}
	art.Blobs = blobs.values
	return art, nil
}

func archiveRun(value sessions.HistoryRun) (protocol.ArchiveRun, error) {
	lineage := value.Lineage()
	out := protocol.ArchiveRun{ID: value.ID().String(), RootRunID: value.RootID().String(), ParentRunID: lineage.ParentRunID().String(), SpawnedByItemID: lineage.SpawnedByItemID().String(), Model: presentSessionModel(value.ModelSelection()), Options: protocol.RunSettings{GenerationParams: protocol.GenerationParams(value.Generation())}, StartedAt: value.CreatedAt(), EndedAt: value.FinishedAt(), Usage: presentUsage(value.Usage.Summary), RequiredFeatures: requiredRunFeatures(value.Capabilities())}
	if !value.State().IsTerminal() {
		return out, errors.New("nonterminal run")
	}
	out.Outcome = presentOutcome(value.Run)
	if ms := value.ActiveDuration().Milliseconds(); ms > 0 {
		out.ActiveMS = strconv.FormatInt(ms, 10)
	}
	out.Compaction = presentCompaction(value.Compaction())
	if limit := value.MaxModelCalls(); limit > 0 {
		out.Options.MaxModelCalls = &limit
	}
	if tokens := value.Usage.ContextTokens; tokens > 0 {
		out.ContextTokens = strconv.FormatInt(tokens, 10)
	}
	return out, nil
}

func archiveMessages(messages []chat.Message) ([]jsontext.Value, error) {
	out := make([]jsontext.Value, len(messages))
	for i, message := range messages {
		portable, err := portableModelMessage(message)
		if err != nil {
			return nil, err
		}
		out[i], err = json.Marshal(portable, json.Deterministic(true))
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// An archive keeps the original message positions and tool exchanges. Plain
// reasoning can be omitted from a copy. Opaque replay state cannot be split
// from its provider's record or disclosed to the destination.
func portableModelMessage(message chat.Message) (chat.Message, error) {
	for _, part := range message.Parts {
		if len(part.ReasoningState) != 0 {
			return chat.Message{}, errors.New("cannot transfer private model reasoning state")
		}
	}
	reasoning := func(part chat.Part) bool { return part.Kind == chat.PartReasoning }
	if slices.ContainsFunc(message.Parts, reasoning) {
		message.Parts = slices.DeleteFunc(slices.Clone(message.Parts), reasoning)
		if len(message.Parts) == 0 {
			return chat.Message{}, errors.New("model message contains only private reasoning")
		}
	}
	return message, message.Validate()
}

func archiveTool(body transcript.ToolCallBody, blobs *archiveBlobs, offloads map[transcript.ToolResultID]transcript.ToolResultBlob) (*protocol.ArchiveInvocation, error) {
	inv := body.Invocation
	out := &protocol.ArchiveInvocation{Name: inv.Name}
	out.Rejected, _ = inv.Input.Rejected()
	if body.ExecutionDuration != nil {
		out.DurationNS = strconv.FormatInt(int64(*body.ExecutionDuration), 10)
	}
	if inv.Result != nil {
		encoded, err := json.Marshal(inv.Result)
		if err != nil {
			return nil, err
		}
		out.Output = encoded
	}
	if ref := inv.Offload; ref != nil {
		blob, ok := offloads[ref.ID]
		if !ok {
			return nil, fmt.Errorf("missing full tool result %q", ref.ID)
		}
		delete(offloads, ref.ID)
		content := blobs.add(protocol.Content{Purpose: protocol.ContentResult, MediaType: textMediaType}, []byte(blob.Body))
		out.Offload = &protocol.ArchiveOffload{ID: ref.ID.String(), CreatedAt: blob.CreatedAt, SHA256: content.SHA256, ModelOnly: ref.ModelOnly}
	}
	return out, nil
}
