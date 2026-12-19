package delivery

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"strings"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framehost "github.com/Tangerg/frame/sdk/go/host"
)

func (s *Handler) ResumeRun(ctx context.Context, in protocol.ResumeRunRequest) (*protocol.ResumeRunResponse, iter.Seq2[protocol.RunEvent, error], error) {
	input, err := decodeRunInput(in.Input)
	if err != nil {
		return nil, nil, err
	}
	// Validate the decision BEFORE touching the interrupt — a malformed
	// response shouldn't consume the (still-resumable) record.
	responses, err := decodeResumeResponses(in.Responses)
	if err != nil {
		return nil, nil, err
	}
	caller, err := s.negotiateCapabilities(ctx)
	if err != nil {
		return nil, nil, err
	}
	runID, err := runParameter(in.RunID)
	if err != nil {
		return nil, nil, err
	}
	result, err := s.runs.Resume(ctx, runs.ResumeCommand{
		RunID:              runID,
		Responses:          responses,
		Acceptance:         runCommandIdentity(ctx),
		Input:              input,
		CallerCapabilities: caller,
	})
	if uncovered, ok := errors.AsType[*run.InsufficientCapabilitiesError](err); ok {
		return nil, nil, capabilityGap(uncovered.Missing)
	}
	if answerError, ok := errors.AsType[*runs.QuestionAnswerError](err); ok {
		return nil, nil, questionAnswerParamsError(in.Responses, answerError)
	}
	if err != nil {
		return nil, nil, wireRunResumeErr(err)
	}
	response := &protocol.ResumeRunResponse{
		RunID: result.RunID.String(), SegmentID: result.SegmentID.String(),
	}
	if !result.UserItemID.IsZero() {
		userItemID := result.UserItemID.String()
		response.UserItemID = &userItemID
	}
	return response, mapRunEvents(result.Events), nil
}

func wireRunResumeErr(err error) error {
	switch {
	case errors.Is(err, runs.ErrCommandKeyConflict):
		return protocol.NewFailure(protocol.ErrIdempotencyConflict, errIdempotencyRebound.Error(), err)
	case errors.Is(err, runs.ErrInterruptNotOpen):
		return protocol.ErrInterruptNotOpen
	case errors.Is(err, runs.ErrInvalidInterruptResponse):
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err)
	case errors.Is(err, run.ErrSessionBusy):
		return protocol.ErrSessionBusy
	case errors.Is(err, runs.ErrRunNotFound):
		return protocol.ErrRunNotFound
	case errors.Is(err, runs.ErrOriginalSourcePending):
		return wireOriginalSourcePending(err)
	case errors.Is(err, runs.ErrInstallationChanged), errors.Is(err, framehost.ErrStaleBinding):
		return pluginChanged(err)
	default:
		return err
	}
}

func decodeResumeResponses(responses []protocol.InterruptResponse) ([]runs.ResumeResponse, error) {
	out := make([]runs.ResumeResponse, 0, len(responses))
	for _, wire := range responses {
		response, err := decodeResumeResponse(wire)
		if err != nil {
			return nil, err
		}
		out = append(out, response)
	}
	return out, nil
}

func decodeResumeResponse(wire protocol.InterruptResponse) (runs.ResumeResponse, error) {
	itemID, err := wireIdentity("interrupt response itemId", wire.ItemID, identity.ParseItem)
	if err != nil {
		return runs.ResumeResponse{}, err
	}
	var resolution run.InterruptResolution
	switch wire.Response.Type {
	case protocol.InterruptResponseApproval:
		resolution, err = decodeApprovalResponse(wire.Response)
	case protocol.InterruptResponseAnswer:
		resolution, err = run.NewQuestionAnswer(wire.Response.Answers)
	default:
		err = fmt.Errorf("unknown interrupt response type %q", wire.Response.Type)
	}
	if err != nil {
		return runs.ResumeResponse{}, protocol.InvalidParameters(fmt.Errorf("interrupt response for item %q: %w", itemID, err))
	}
	return runs.ResumeResponse{ItemID: itemID, Resolution: resolution}, nil
}

func decodeApprovalResponse(wire protocol.InterruptResponseValue) (run.InterruptResolution, error) {
	decision, ok := approvalVerdicts.domain(wire.Decision)
	if !ok {
		return run.InterruptResolution{}, fmt.Errorf("unknown approval decision %q", wire.Decision)
	}
	var scope approval.Scope
	if wire.Remember != nil {
		scope, ok = rememberScopeFromWire(wire.Remember.Scope)
		if !ok {
			return run.InterruptResolution{}, fmt.Errorf("unknown approval remember scope %q", wire.Remember.Scope)
		}
	}
	var edit *tool.Arguments
	if wire.EditedArgs != nil {
		arguments, err := tool.ArgumentsFromMap(wire.EditedArgs)
		if err != nil {
			return run.InterruptResolution{}, fmt.Errorf("edited arguments: %w", err)
		}
		edit = &arguments
	}
	resolution, err := approval.Resolve(decision, scope, edit, strings.TrimSpace(wire.Reason))
	if err != nil {
		return run.InterruptResolution{}, err
	}
	return run.NewApprovalAnswer(resolution)
}

func questionAnswerParamsError(
	responses []protocol.InterruptResponse,
	answerError *runs.QuestionAnswerError,
) error {
	responseIndex := -1
	for index, response := range responses {
		if response.ItemID == answerError.ItemID.String() {
			responseIndex = index
			break
		}
	}
	field := "responses"
	if responseIndex >= 0 {
		field = fmt.Sprintf("responses[%d].response.answers", responseIndex)
		if answerError.Index >= 0 {
			field += fmt.Sprintf("[%d]", answerError.Index)
		}
	}
	constraint := &protocol.ConstraintError{
		Shape:  "ResumeRunRequest",
		Fields: []protocol.FieldError{{Field: field, Detail: answerError.Detail}},
	}
	return protocol.NewFailure(protocol.ErrInvalidParams, constraint.Error(), constraint)
}
