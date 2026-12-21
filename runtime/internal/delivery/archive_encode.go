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
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
)

type archivedInvocation struct {
	Name        string           `json:"name"`
	Title       string           `json:"title,omitempty"`
	Safety      tool.SafetyClass `json:"safety"`
	Arguments   jsontext.Value   `json:"arguments,omitzero"`
	Rejected    string           `json:"rejected,omitempty"`
	Edited      *tool.Arguments  `json:"edited,omitzero"`
	OffloadID   string           `json:"offloadId,omitempty"`
	OffloadedAt time.Time        `json:"offloadedAt,omitzero"`
	Duration    string           `json:"durationNs,omitempty"`
}

func makeArchive(ctx context.Context, snapshot sessions.ExportSnapshot, includeChildren bool) (*protocol.Archive, error) {
	session := snapshot.Info.Session
	art := &protocol.Archive{Format: protocol.ArchiveFormat, Revision: protocol.ArchiveRevision, ExportedAt: time.Now().UTC(), Session: protocol.ArchiveSession{
		ID: session.ID().String(), Title: session.Title(), CreatedAt: session.CreatedAt(), UpdatedAt: session.UpdatedAt(), Isolated: session.Isolated(), Favorite: snapshot.Info.Preferences.Favorite, WorkspaceLabel: filepath.Base(session.Workspace().Path()), Model: presentDefaults(session.Defaults()).Model,
	}}
	if state, ok := snapshot.Info.Plan.State(); ok && state.Authored() {
		value, err := presentPlan(art.Session.ID, state)
		if err != nil {
			return nil, err
		}
		art.Plan = value
	}
	blobs := archiveBlobs{}
	projection := itemProjection{reference: blobs.reference, children: includeChildren}
	opening := map[string]string{}
	for _, input := range snapshot.Inputs {
		delivery := presentDelivery(input)
		if delivery.Origin == protocol.DeliveryOpening {
			opening[delivery.RootRunID] = delivery.UserItemID
		}
		blocks, err := projection.blocks(ctx, protocol.SessionKey{}, delivery.UserItemID, input.Blocks)
		if err != nil {
			return nil, err
		}
		art.Inputs = append(art.Inputs, protocol.InputRecord{Delivery: delivery, Blocks: blocks})
	}
	hiddenRuns := map[string]bool{}
	for _, r := range snapshot.Runs {
		if !includeChildren && !r.Lineage().IsRoot() {
			hiddenRuns[r.ID().String()] = true
			continue
		}
		value, err := archiveRun(r, opening[r.ID().String()])
		if err != nil {
			return nil, err
		}
		art.Runs = append(art.Runs, value)
	}
	roots, err := messageOwners(art.Runs, len(snapshot.Messages))
	if err != nil {
		return nil, err
	}
	for i, original := range snapshot.Messages {
		message, err := portableModelMessage(original)
		if err != nil {
			return nil, err
		}
		encoded, err := json.Marshal(message, json.Deterministic(true))
		if err != nil {
			return nil, err
		}
		art.Messages = append(art.Messages, protocol.ModelMessage{Index: strconv.Itoa(i), RootRunID: roots[i], Role: string(message.Role), Payload: encoded})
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
		item, err := projection.publicItem(ctx, row)
		if err != nil {
			return nil, err
		}
		if item.State == protocol.ItemOpen || item.Body.Type == protocol.BodyRestricted || item.Body.Type == protocol.BodyDeferred || item.FinishedAt.IsZero() {
			return nil, fmt.Errorf("item %q cannot be archived", item.ID)
		}
		value := protocol.ArchiveItem{ID: item.ID, RunID: item.RunID, Ordinal: item.Ordinal, Revision: item.Revision, Kind: item.Kind, State: item.State, CreatedAt: item.CreatedAt, FinishedAt: item.FinishedAt, Body: item.Body}
		switch body := row.Body().(type) {
		case transcript.AgentMessageBody:
			block := 0
			for _, part := range body.Content {
				if len(part.Citations) > 0 {
					value.Citations = append(value.Citations, protocol.ArchiveCitations{Block: block, Values: part.Citations})
				}
				block += 1 + len(part.Citations)
			}
		case transcript.QuestionBody:
			if review := body.Question.Review; review != nil {
				state, err := plan.Restore(review.Proposal)
				if err != nil {
					return nil, err
				}
				value.Proposal, err = presentPlan(item.SessionID, state)
				if err != nil {
					return nil, err
				}
			} else {
				value.Fields = archivedFields(body.Question)
			}
		case transcript.CompactionBody:
			value.DroppedMessages = body.DroppedMessages
		case transcript.ToolCallBody:
			result, err := archiveTool(item, body, &blobs, offloads)
			if err != nil {
				return nil, err
			}
			art.ToolResults = append(art.ToolResults, result)
		}
		art.Items = append(art.Items, value)
	}
	if len(offloads) != 0 {
		return nil, errors.New("unreferenced tool result")
	}
	art.Blobs = blobs.values
	return art, nil
}

func archiveRun(value run.Run, opening string) (protocol.ArchiveRun, error) {
	lineage := value.Lineage()
	out := protocol.ArchiveRun{ID: value.ID().String(), RootRunID: lineage.TreeRootID(value.ID()).String(), ParentRunID: lineage.ParentRunID().String(), SpawnedByItemID: lineage.SpawnedByItemID().String(), OpeningItemID: opening, Model: presentSessionModel(value.ModelSelection()), Options: protocol.RunSettings{GenerationParams: protocol.GenerationParams(value.Generation())}, StartedAt: value.CreatedAt(), EndedAt: value.FinishedAt(), Usage: presentRunUsage(value.Metrics()), RequiredFeatures: requiredRunFeatures(value.Capabilities()), Effects: presentEffects(value)}
	if !value.State().IsTerminal() {
		return out, errors.New("nonterminal Run")
	}
	out.Outcome = presentOutcome(value)
	out.Steps = value.Metrics().Steps()
	if ms := value.Metrics().ActiveDuration().Milliseconds(); ms > 0 {
		out.ActiveMS = strconv.FormatInt(ms, 10)
	}
	if limit := value.MaxModelCalls(); limit > 0 {
		out.Options.MaxModelCalls = &limit
	}
	if tokens := value.ContextTokens(); tokens > 0 {
		out.ContextTokens = strconv.FormatInt(tokens, 10)
	}
	if lineage.IsRoot() {
		n, ok := value.MessageMark().Count()
		if !ok {
			return out, errors.New("missing conversation watermark")
		}
		out.MessageMark = strconv.Itoa(n)
	}
	return out, nil
}

func messageOwners(runs []protocol.ArchiveRun, count int) ([]string, error) {
	owners := make([]string, 0, count)
	for _, value := range runs {
		if value.ParentRunID != "" {
			continue
		}
		mark, err := archiveNumber(value.MessageMark)
		if err != nil || mark < int64(len(owners)) || mark > int64(count) {
			return nil, fmt.Errorf("invalid conversation watermark for run %q", value.ID)
		}
		for len(owners) < int(mark) {
			owners = append(owners, value.ID)
		}
	}
	if len(owners) != count {
		return nil, errors.New("conversation contains unowned messages")
	}
	return owners, nil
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

func archiveTool(item protocol.Item, body transcript.ToolCallBody, blobs *archiveBlobs, offloads map[transcript.ToolResultID]transcript.ToolResultBlob) (protocol.ArchiveResult, error) {
	inv := body.Invocation
	data := archivedInvocation{Name: inv.Name, Title: inv.Title, Safety: body.SafetyClass, Arguments: item.Body.Arguments}
	if body.ExecutionDuration != nil {
		data.Duration = strconv.FormatInt(int64(*body.ExecutionDuration), 10)
	}
	if body.Approval != nil {
		data.Edited = body.Approval.EditedArguments()
	}
	data.Rejected, _ = inv.Input.Rejected()
	out := protocol.ArchiveResult{ItemID: item.ID, Tool: *item.Body.Tool, Result: jsontext.Value("null")}
	if inv.Result != nil {
		out.Result = jsontext.Value(inv.Result.Canonical())
	}
	if ref := inv.Offload; ref != nil {
		blob, ok := offloads[ref.ID]
		if !ok {
			return out, fmt.Errorf("missing full result for item %q", item.ID)
		}
		delete(offloads, ref.ID)
		data.OffloadID = ref.ID.String()
		data.OffloadedAt = blob.CreatedAt
		content := blobs.add([]byte(blob.Body), "text/plain; charset=utf-8")
		if ref.ModelOnly {
			out.ModelOnlySHA = content.SHA256
		} else {
			out.BodySHA = content.SHA256
		}
	}
	var err error
	out.Invocation, err = json.Marshal(data, json.Deterministic(true))
	return out, err
}
