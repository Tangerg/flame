package delivery

import (
	"errors"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/protocol"
	questioncontract "github.com/Tangerg/flame/sdk/go/question"
)

func portableItemFromArtifact(sessionID identity.SessionID, path string, artifact protocol.ArtifactItem, refs map[identity.ItemID]transcript.ToolResultRef) (transcript.Item, error) {
	status, known := itemStatuses.domain(artifact.Status)
	if !known {
		return transcript.Item{}, invalidArtifact(path+".status", "unknown value %q", artifact.Status)
	}
	kind, known := itemKinds.domain(artifact.Type)
	if !known {
		return transcript.Item{}, invalidArtifact(path+".type", "unknown value %q", artifact.Type)
	}
	runID, err := identity.ParseOptionalRun(artifact.RunID)
	if err != nil {
		return transcript.Item{}, invalidArtifact(path+".runId", "%v", err)
	}
	itemID, err := identity.ParseItem(artifact.ID)
	if err != nil {
		return transcript.Item{}, invalidArtifact(path+".id", "%v", err)
	}
	snapshot := transcript.ItemSnapshot{
		Identity: transcript.ItemIdentity{
			SessionID: sessionID, ItemID: itemID, RunID: runID,
			OccurredAt: artifact.CreatedAt,
		},
		Status: status,
	}
	body, err := portableItemBody(kind, path, artifact)
	if err != nil {
		return transcript.Item{}, err
	}
	if ref, ok := refs[itemID]; ok {
		call, isTool := body.(transcript.ToolCallBody)
		if !isTool {
			return transcript.Item{}, invalidArtifact(path, "only a tool call can own tool result %q", ref.ID)
		}
		call.Invocation.Offload = &ref
		body = call
	}
	snapshot.Body = body
	if err := restoreDecision(&snapshot, artifact.Decision); err != nil {
		return transcript.Item{}, invalidArtifact(path+".decision", "%v", err)
	}
	if kind == transcript.ToolCall {
		snapshot.Identity.OccurredAt = artifact.StartedAt
	}
	item, err := transcript.RestoreItem(snapshot)
	if err != nil {
		return transcript.Item{}, invalidArtifact(path, "%v", err)
	}
	return item, nil
}

func restoreDecision(snapshot *transcript.ItemSnapshot, archived *protocol.ArtifactDecision) error {
	if archived == nil {
		if question, ok := snapshot.Body.(transcript.QuestionBody); ok && question.Question.Answered() {
			return errors.New("answered question has no resolution")
		}
		return nil
	}
	snapshot.Decision = transcript.DecisionStamp{By: transcript.ResolutionOwner(archived.By), At: archived.At, RuleID: archived.RuleID, ProposalDigest: archived.ProposalDigest}
	if archived.By != protocol.ResolvedByOwner {
		if archived.Verdict != "" || archived.Reason != "" || archived.By == "" {
			return errors.New("invalid withdrawal")
		}
		return nil
	}
	switch value := snapshot.Body.(type) {
	case transcript.ToolCallBody:
		resolution, err := approval.Resolve(approval.Decision(archived.Verdict), "", nil, archived.Reason)
		if err != nil {
			return err
		}
		value.Approval = &resolution
		snapshot.Body = value
	case transcript.QuestionBody:
		if review := value.Question.Review; review != nil {
			review.Decision = &plan.Decision{Verdict: plan.ReviewVerdict(archived.Verdict), Reason: archived.Reason}
			return nil
		}
		if archived.Reason != "" || archived.Verdict != protocol.DecisionAnswer && archived.Verdict != protocol.DecisionDecline {
			return errors.New("invalid question decision")
		}
		snapshot.Decision.Declined = archived.Verdict == protocol.DecisionDecline
	default:
		return errors.New("only a request can be resolved")
	}
	return nil
}

func portableItemBody(kind transcript.ItemKind, path string, artifact protocol.ArtifactItem) (transcript.Body, error) {
	switch kind {
	case transcript.UserMessage:
		input, err := decodeIndexed(path+".input", artifact.Input, func(path string, block protocol.ArtifactInput) (transcript.ContentBlock, error) {
			return portableContentFromArtifact(path, protocol.ContentBlock{ArtifactInput: block})
		})
		return transcript.UserMessageBody{Origin: transcript.UserInputOrigin(artifact.InputOrigin), Content: input}, err
	case transcript.AgentMessage:
		phase, known := messagePhases.domain(artifact.Phase)
		if !known {
			return nil, invalidArtifact(path+".phase", "unknown value %q", artifact.Phase)
		}
		content, err := decodeIndexed(path+".content", artifact.Content, portableContentFromArtifact)
		return transcript.AgentMessageBody{Phase: phase, Content: content}, err
	case transcript.Reasoning:
		return transcript.ReasoningBody{Text: artifact.Text, Redacted: artifact.Redacted}, nil
	case transcript.Compaction:
		return transcript.CompactionBody{Summary: artifact.Summary, DroppedMessages: artifact.DroppedMessages}, nil
	case transcript.QuestionItem:
		if artifact.Question == nil {
			return nil, invalidArtifact(path+".question", "is required")
		}
		q := artifact.Question
		if review := q.Review; review != nil {
			if len(q.Fields) > 0 || q.Answers != nil {
				return nil, invalidArtifact(path+".question", "review carries question fields or answers")
			}
			steps, err := portablePlanFromArtifact(review.Steps)
			if err != nil {
				return nil, err
			}
			proposal := plan.Snapshot{Source: review.Source, Revision: review.Revision, UpdatedAt: review.UpdatedAt, Steps: steps}
			return transcript.QuestionBody{Question: transcript.Question{Review: &plan.Review{Proposal: proposal, Prompt: review.Prompt}}}, nil
		}
		return transcript.QuestionBody{Question: portableQuestionFromArtifact(*q)}, nil
	case transcript.ToolCall:
		return portableToolCallFromArtifact(path, artifact)
	default:
		return nil, invalidArtifact(path+".type", "unsupported Item kind %q", kind)
	}
}

func portableToolCallFromArtifact(path string, artifact protocol.ArtifactItem) (transcript.ToolCallBody, error) {
	if artifact.Tool == nil {
		return transcript.ToolCallBody{}, invalidArtifact(path+".tool", "is required")
	}
	invocation, err := portableToolFromArtifact(path+".tool", *artifact.Tool)
	if err != nil {
		return transcript.ToolCallBody{}, err
	}
	failure, err := portableToolFailureFromArtifact(path+".error", artifact.Error)
	if err != nil {
		return transcript.ToolCallBody{}, err
	}
	safetyClass, known := safetyClasses.domain(artifact.SafetyClass)
	if !known {
		return transcript.ToolCallBody{}, invalidArtifact(path+".safetyClass", "unknown value %q", artifact.SafetyClass)
	}
	call := transcript.ToolCallBody{Invocation: invocation, SafetyClass: safetyClass, Failure: failure, FinishedAt: artifact.FinishedAt}
	if artifact.DurationMillis != nil {
		call.ExecutionDuration = new(time.Duration(*artifact.DurationMillis) * time.Millisecond)
	}
	return call, nil
}

func portableContentFromArtifact(path string, artifact protocol.ContentBlock) (transcript.ContentBlock, error) {
	decoded, decodeErr := decodeContent(artifact)
	if decodeErr != nil {
		return transcript.ContentBlock{}, invalidArtifact(path+"."+decodeErr.field, "%s", decodeErr.detail)
	}
	return decoded, nil
}

func portableQuestionFromArtifact(artifact protocol.Question) transcript.Question {
	fields := make([]transcript.QuestionField, len(artifact.Fields))
	for index, field := range artifact.Fields {
		var options []transcript.QuestionOption
		if len(field.Options) > 0 {
			options = make([]transcript.QuestionOption, len(field.Options))
			for optionIndex, option := range field.Options {
				options[optionIndex] = transcript.QuestionOption{Label: option.Label, Description: option.Description, Preview: option.Preview}
			}
		}
		fields[index] = transcript.QuestionField{
			Prompt: field.Prompt, Header: field.Header, Kind: questioncontract.Kind(field.Type),
			Options: options, Multiple: field.Multiple, AllowCustom: field.AllowCustom,
		}
	}
	return transcript.Question{Fields: fields, Answers: transcript.CloneAnswers(artifact.Answers)}
}

func portableToolFromArtifact(path string, artifact protocol.RecordedToolInvocation) (transcript.ToolInvocation, error) {
	arguments, err := tool.ArgumentsFromMap(artifact.Arguments)
	if err != nil {
		return transcript.ToolInvocation{}, invalidArtifact(path+".arguments", "%v", err)
	}
	var result *tool.Result
	if artifact.Result != nil {
		value, err := tool.ParseResult(artifact.Result)
		if err != nil {
			return transcript.ToolInvocation{}, invalidArtifact(path+".result", "%v", err)
		}
		result = &value
	}
	input := transcript.AdmittedInput(arguments)
	if artifact.ArgumentsText != "" {
		if !arguments.Equal(tool.Arguments{}) {
			return transcript.ToolInvocation{}, invalidArtifact(path+".arguments", "must be empty beside rejected argumentsText")
		}
		input = transcript.RejectedInput(artifact.ArgumentsText)
	}
	var source tool.Ref
	var fingerprint framevalue.Digest
	if artifact.Source != nil {
		source, fingerprint, err = identifyTool(*artifact.Source)
		if err != nil {
			return transcript.ToolInvocation{}, invalidArtifact(path+".source", "%v", err)
		}
		if !source.MatchesPublishedName(artifact.Name) {
			return transcript.ToolInvocation{}, invalidArtifact(path+".source", "tool name does not match its captured source")
		}
	}
	return transcript.ToolInvocation{Name: artifact.Name, Title: artifact.Title, Source: source, SourceFingerprint: fingerprint, Input: input, Result: result}, nil
}

func portableToolFailureFromArtifact(path string, artifact *protocol.ArtifactProblem) (*tool.Failure, error) {
	if artifact == nil {
		return nil, nil
	}
	kind, known := toolFailureKinds.domain(artifact.Type)
	if !known {
		return nil, invalidArtifact(path+".type", "unknown value %q", artifact.Type)
	}
	return &tool.Failure{
		Kind: kind, Detail: artifact.Detail, DocURL: artifact.DocURL,
	}, nil
}
