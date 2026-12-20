package delivery

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func artifactToolResults(items []transcript.Item, results []transcript.ToolResultBlob) []protocol.ArtifactToolResult {
	blobs := make(map[transcript.ToolResultID]transcript.ToolResultBlob, len(results))
	for _, blob := range results {
		blobs[blob.ID] = blob
	}
	out := make([]protocol.ArtifactToolResult, 0, len(results))
	for _, item := range items {
		if ref, ok := item.ToolResultRef(); ok {
			blob := blobs[ref.ID]
			out = append(out, protocol.ArtifactToolResult{
				ID: ref.ID.String(), ItemID: item.ID().String(),
				Body: blob.Body, ModelOnly: ref.ModelOnly, CreatedAt: blob.CreatedAt,
			})
		}
	}
	return out
}

func artifactFromPortable(portable sessions.PortableSnapshot) (protocol.SessionArtifact, error) {
	messages := make([]jsontext.Value, 0, len(portable.Messages))
	for _, message := range portable.Messages {
		encoded, err := json.Marshal(message, json.Deterministic(true))
		if err != nil {
			return protocol.SessionArtifact{}, fmt.Errorf("marshal message: %w", err)
		}
		messages = append(messages, encoded)
	}

	runs := make([]protocol.ArtifactRun, 0, len(portable.Runs))
	for _, run := range portable.Runs {
		encoded, err := artifactRunFromPortable(run)
		if err != nil {
			return protocol.SessionArtifact{}, err
		}
		runs = append(runs, encoded)
	}
	items := make([]protocol.ArtifactItem, 0, len(portable.Items))
	for _, item := range portable.Items {
		items = append(items, artifactItemFromTranscript(item))
	}
	var source *extension.ContributionSource
	if portable.PlanSource != (extension.ContributionSource{}) {
		source = new(portable.PlanSource)
	}
	var archivedPlan []protocol.PlanStep
	if portable.Plan != nil {
		archivedPlan = presentPlanStepList(portable.Plan)
	}
	return protocol.SessionArtifact{
		Plan: archivedPlan, PlanSource: source,
		Version:  protocol.SessionArtifactVersion,
		Session:  artifactSessionFromPortable(portable.Session),
		Messages: messages, Runs: runs, Items: items, ToolResults: artifactToolResults(portable.Items, portable.ToolResults),
	}, nil
}

func artifactSessionFromPortable(value sessions.PortableSession) protocol.ArtifactSession {
	return protocol.ArtifactSession{
		ID: value.ID.String(), Title: value.Title, Workspace: protocol.WorkspaceRef{Path: value.CWD},
		Provider: value.Selection.Provider(), Model: value.Selection.Model(),
		ReasoningEffort: value.Selection.ReasoningEffort(),
		CreatedAt:       value.CreatedAt, UpdatedAt: value.UpdatedAt,
	}
}

func artifactRunFromPortable(run sessions.PortableRun) (protocol.ArtifactRun, error) {
	outcome, err := artifactOutcomeFromEnding(run.Ending)
	if err != nil {
		return protocol.ArtifactRun{}, fmt.Errorf("run %q outcome: %w", run.ID, err)
	}
	outcome.UnresolvedEffects = presentUnresolvedEffects(run.UnresolvedEffects)
	return protocol.ArtifactRun{
		ID: run.ID.String(), SessionID: run.SessionID.String(), SpawnedByItemID: run.SpawnedByItemID.String(),
		Provider: run.Selection.Provider(), Model: run.Selection.Model(),
		ReasoningEffort: run.Selection.ReasoningEffort(),
		ParentRunID:     run.ParentRunID.String(),
		RootRunID:       run.RootRunID.String(),
		Metrics:         presentMetrics(run.Metrics),
		ContextTokens:   run.ContextTokens,
		Capabilities:    presentArtifactCapabilities(run.Capabilities),
		MaxModelCalls:   run.MaxModelCalls, Generation: protocol.GenerationParams(run.Generation),
		Outcome:   outcome,
		CreatedAt: run.CreatedAt, FinishedAt: run.FinishedAt,
		UpdatedAt: run.UpdatedAt, MessageMark: artifactMessageMark(run.MessageMark),
	}, nil
}

func presentArtifactCapabilities(capabilities *run.Capabilities) *protocol.RunCapabilities {
	if capabilities == nil {
		return nil
	}
	presented := presentRunCapabilities(*capabilities)
	return &presented
}

func artifactOutcomeFromEnding(ending run.Ending) (protocol.ArtifactOutcome, error) {
	switch ending := ending.(type) {
	case run.Completed:
		return protocol.ArtifactOutcome{Type: runoutcome.Completed}, nil
	case run.Canceled:
		return protocol.ArtifactOutcome{Type: runoutcome.Canceled, Detail: ending.Detail}, nil
	case run.TimedOut:
		return protocol.ArtifactOutcome{
			Type:  runoutcome.TimedOut,
			Error: &protocol.ArtifactProblem{Type: protocol.ArtifactProblemTimeout, Detail: ending.Detail},
		}, nil
	case run.Failed:
		if err := ending.Failure.Validate(); err != nil {
			return protocol.ArtifactOutcome{}, err
		}
		return protocol.ArtifactOutcome{Type: runoutcome.Failed, Error: &protocol.ArtifactProblem{
			Type: runFailureKinds.mustWire(ending.Failure.Kind), Detail: ending.Failure.Detail, DocURL: ending.Failure.DocURL,
			RetryAfterSeconds: ending.Failure.RetryAfterSeconds(),
		}}, nil
	case run.Lost:
		return protocol.ArtifactOutcome{Type: runoutcome.Lost, Loss: presentLoss(ending.Loss)}, nil
	default:
		return protocol.ArtifactOutcome{}, fmt.Errorf("unknown ending %T", ending)
	}
}

func artifactItemFromTranscript(item transcript.Item) protocol.ArtifactItem {
	body := item.Body()
	out := protocol.ArtifactItem{ItemFields: presentRecordedItem(item, body)}
	call, ok := body.(transcript.ToolCallBody)
	if !ok {
		return out
	}
	out.Tool = new(recordedTool(call.Invocation))
	if failure := call.Failure; failure != nil {
		out.Error = &protocol.ArtifactProblem{
			Type: toolFailureKinds.mustWire(failure.Kind), Detail: failure.Detail, DocURL: failure.DocURL,
		}
	}
	return out
}

func artifactMessageMark(mark run.MessageMark) *int {
	count, known := mark.Count()
	if !known {
		return nil
	}
	return &count
}
