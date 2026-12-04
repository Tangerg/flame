package execution

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/model"
	pluginsdk "github.com/Tangerg/flame/packages/go-sdk/plugin"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run"

	framecall "github.com/Tangerg/frame/sdk/go/call"

	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	corechat "github.com/Tangerg/scope/core/chat"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
)

const rootOpeningMessageCount = 1

type interactionModelContextReducer struct {
	compactor    ModelContextCompactor
	state        interactionModelContextState
	session      *interactionSession
	start        runs.RootExecutionStart
	instructions []corechat.Message
	catalog      []corechat.Message
	counter      modelContextInputTokenCounter
}

func newInteractionModelContextReducer(
	compactor ModelContextCompactor,
	state interactionModelContextState,
	session *interactionSession,
	start runs.RootExecutionStart,
	instructions []corechat.Message,
	catalog []corechat.Message,
	counter modelContextInputTokenCounter,
) *interactionModelContextReducer {
	return &interactionModelContextReducer{
		compactor:    compactor,
		state:        state,
		session:      session,
		start:        start,
		instructions: cloneChatMessages(instructions),
		catalog:      cloneChatMessages(catalog),
		counter:      counter,
	}
}

func (i *interactionModelContextReducer) PreparationTrigger() func(uint64, *corechat.Request) bool {
	return func(uint64, *corechat.Request) bool { return true }
}

func (i *interactionModelContextReducer) PrepareContext(
	ctx context.Context,
	preparation interaction.ContextInvocation,
	request *corechat.Request,
) (messages []corechat.Message, err error) {
	invocation := modelCallSource{process: preparation.Effect.ID().Process, effect: preparation.Effect.ID(),
		program: preparation.Effect.ProgramRef(), sequence: preparation.Sequence}
	if i == nil || i.session == nil || request == nil || !invocation.valid() {
		return nil, errors.New("execution: model-context reduction requires an attributed Interaction request")
	}
	if err := i.session.awaitDispatchSegment(ctx); err != nil {
		return nil, err
	}
	if err := i.session.commitRejectedToolFeedback(ctx, invocation, request); err != nil {
		return nil, err
	}
	request = request.Clone()
	request.Messages = withoutPreparationReference(request.Messages)
	invocation.steers, err = i.session.appliedSteers(request.Messages)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			if failure, ok := errors.AsType[*run.FailureError](err); ok && failure.Kind == run.FailureModelCallLimit {
				err = &interaction.ContextFailure{Cause: errors.Join(err, i.session.rememberModelFailure(invocation.process, failure))}
			}
			i.session.effectFailures.record(invocation.effect, err)
			i.session.lifetime.wakeUnknown()
			return
		}
		if len(messages) == 0 {
			err = &interaction.ContextFailure{Cause: errors.New("execution: context preparation returned no messages")}
			return
		}
		err = messages[len(messages)-1].Metadata.Set(preparationMetadataKey, preparedModelReference{
			Process: invocation.process, Effect: invocation.effect, Sequence: invocation.sequence,
		})
	}()
	if err := i.validateContextSources(ctx, request); err != nil {
		return nil, err
	}
	calling, contextView, candidate, hasResumeInputs, err := i.prepareContextView(ctx, invocation, request)
	if err != nil {
		return nil, err
	}
	return i.compactContext(calling, invocation, contextView, candidate, hasResumeInputs)
}

func (i *interactionModelContextReducer) validateContextSources(ctx context.Context, request *corechat.Request) error {
	activations, err := i.session.callComposition.Activations(ctx, i.session.compositionBindings())
	if err != nil {
		return err
	}
	if !slices.EqualFunc(activations, i.session.compositionActivations, plugin.Activation.Equal) {
		return plugin.ErrStale
	}
	prefixMatches, err := sameInteractionMessages(
		request.Messages[:min(len(request.Messages), len(i.instructions))],
		i.instructions,
	)
	if err != nil {
		return err
	}
	if len(request.Messages) <= len(i.instructions) || !prefixMatches {
		return fmt.Errorf(
			"execution: model context no longer starts with its frozen instructions (messages=%d instructions=%d prefix_matches=%t)",
			len(request.Messages),
			len(i.instructions),
			prefixMatches,
		)
	}
	return nil
}

func (i *interactionModelContextReducer) prepareContextView(ctx context.Context, invocation modelCallSource, request *corechat.Request) (context.Context, modelRequestContext, []corechat.Message, bool, error) {
	resumeMessages, err := i.session.pendingResumeMessages(invocation.process)
	if err != nil {
		return nil, modelRequestContext{}, nil, false, err
	}
	tail, err := i.tail(ctx)
	if err != nil {
		return nil, modelRequestContext{}, nil, false, err
	}
	identity, err := modelInvocationID(invocation)
	if err != nil {
		return nil, modelRequestContext{}, nil, false, err
	}
	calling := i.session.modelCallContext(ctx, i.session.executorMember(invocation.process), "")
	calling, err = pluginmcp.WithInvocation(calling, framecall.Invocation{ID: identity.String(), Origin: extension.Automatic, Parent: effectInvocationParent(invocation.effect), Target: framecall.Target{Scope: extension.ScopeCall, Reference: identity.String()}})
	if err != nil {
		return nil, modelRequestContext{}, nil, false, err
	}
	var material []corechat.Message
	if len(i.session.modelContexts) > 0 {
		candidate := request.Clone()
		candidate.Messages = append(candidate.Messages, cloneChatMessages(resumeMessages)...)
		userMessage, err := originalUserMessage(candidate.Messages)
		if err != nil {
			return nil, modelRequestContext{}, nil, false, err
		}
		material, err = i.session.callComposition.PrepareContext(calling, i.session.modelContexts, i.start.ModelSelection, model.Interaction, candidate, userMessage, tail)
		if err != nil {
			return nil, modelRequestContext{}, nil, false, err
		}
	}
	candidate := append(slices.Clip(request.Messages[len(i.instructions):]), resumeMessages...)
	contextView := modelRequestContext{request: request, instructions: i.instructions, fixed: cloneChatMessages(i.instructions), tail: append(cloneChatMessages(tail), cloneChatMessages(material)...)}
	return calling, contextView, candidate, len(resumeMessages) != 0, nil
}

func (i *interactionModelContextReducer) compactContext(calling context.Context, invocation modelCallSource, contextView modelRequestContext, candidate []corechat.Message, hasResumeInputs bool) ([]corechat.Message, error) {
	preCompact := func(ctx context.Context) (bool, error) {
		return i.session.compactionHook.BeforeCompaction(ctx, i.start.SessionID, i.start.WorkspaceCWD)
	}
	calibration := i.session.material.calibration(invocation.process)

	input := ModelContextCompactionInput{
		SessionID:    i.start.SessionID,
		Selection:    i.start.ModelSelection,
		Limits:       i.session.selectedChat.TokenLimits(),
		RequestFits:  i.session.selectedChat.RequestFits,
		Instructions: contextView.fixed,
		Candidate:    candidate,
		Trailer:      contextView.tail,
		Tools:        contextView.request.Tools,
		Options:      contextView.request.Options,
		Calibration:  calibration,
		Counter:      i.counter,
		PreCompact:   preCompact,
	}
	if len(i.session.modelInputs) > 0 {
		input.Counter = nil
	} else {
		countable := contextView.compose(candidate)
		if err := i.session.selectedChat.AdmitInput(countable); err != nil {
			if !errors.Is(err, modeladapter.ErrUnsupportedInputModality) {
				return nil, err
			}
			input.Counter = nil
		}
	}
	compaction, err := invocationCompaction(invocation, input, hasResumeInputs)
	if err != nil {
		return nil, err
	}
	result, err := i.compactor.CompactModelContext(calling, compaction)
	if err != nil {
		if kind := coreinvocation.ClassifyFailure(err); kind == coreinvocation.FailureFailed || kind == coreinvocation.FailureNotExecuted {
			err = &interaction.ContextFailure{Cause: err}
		}
		return nil, err
	}
	effective := contextView.canonical(result.Messages())
	validation, err := i.admitContext(calling, contextView, result.Messages())
	if err != nil {
		return nil, err
	}
	estimate := result.EstimatedTokens()
	if len(i.session.modelInputs) > 0 {
		estimate, err = model.EstimateRequestTokens(validation)
		if err != nil {
			return nil, err
		}
	}
	if err := i.session.material.prepare(invocation, validation, estimate); err != nil {
		return nil, err
	}
	if err := i.commitCompaction(calling, invocation.process, compaction, result); err != nil {
		return nil, err
	}
	return effective, nil
}

func (i *interactionModelContextReducer) commitCompaction(ctx context.Context, process scoperun.ProcessID, compaction ModelContextCompaction, result ModelContextCompactionResult) error {
	if result.Changed() {
		summary := result.Summary()
		if summary == "" {
			summary = "Trimmed model context."
		}
		before, after := result.MessageCounts()
		fact := runs.CompactionBoundary{Summary: summary, MessagesBefore: before, MessagesAfter: after}
		if compaction.Durable() {
			rewrite, found := result.Rewrite()
			if !found {
				return errors.New("execution: durable compaction has no history proposal")
			}
			fact.Rewrite = new(rewrite)
		}
		if err := i.session.commitFact(ctx, i.session.executorMember(process), fact); err != nil {
			return err
		}
	}
	return nil
}

type modelRequestContext struct {
	request                   *corechat.Request
	instructions, fixed, tail []corechat.Message
}

func (c modelRequestContext) canonical(history []corechat.Message) []corechat.Message {
	return append(cloneChatMessages(c.instructions), history...)
}

func (c modelRequestContext) compose(history []corechat.Message) *corechat.Request {
	request := c.request.Clone()
	request.Messages = append(cloneChatMessages(c.fixed), cloneChatMessages(history)...)
	request.Messages = append(request.Messages, cloneChatMessages(c.tail)...)
	return request
}

func (i *interactionModelContextReducer) admitContext(ctx context.Context, view modelRequestContext, history []corechat.Message) (*corechat.Request, error) {
	request := view.compose(history)
	if err := request.Validate(); err != nil {
		return nil, &interaction.ContextFailure{Cause: fmt.Errorf("execution: reduced model context: %w", err)}
	}
	return i.prepareInput(ctx, request)
}

func invocationCompaction(invocation modelCallSource, input ModelContextCompactionInput, pending bool) (ModelContextCompaction, error) {
	if invocation.process.Depth() == 0 {
		if invocation.sequence == 1 {
			input.ProtectedTail = rootOpeningMessageCount
		}
		if pending {
			input.ProtectedTail = max(input.ProtectedTail, trailingUserMessageCount(input.Candidate))
		}
		return newDurableModelContextCompaction(input)
	}
	if invocation.sequence == 1 {
		input.ProtectedTail = len(input.Candidate)
	} else if signals := len(invocation.steers); signals > 0 {
		input.ProtectedTail = trailingUserMessageCount(input.Candidate)
		if input.ProtectedTail < signals {
			return ModelContextCompaction{}, fmt.Errorf("execution: delegated model context attributes %d steer Signals but has only %d trailing User messages", signals, input.ProtectedTail)
		}
	}
	return newTransientModelContextCompaction(input)
}

// The tail is not adopted context, so a Plan or Goal change never rewrites an
// earlier message of the cached prefix.
func (i *interactionModelContextReducer) tail(ctx context.Context) ([]corechat.Message, error) {
	state, err := i.state.CurrentSessionState(ctx, i.start.SessionID)
	if err != nil {
		return nil, err
	}
	return slices.Concat(state, cloneChatMessages(i.catalog)), nil
}

func trailingUserMessageCount(messages []corechat.Message) int {
	count := 0
	for index := len(messages) - 1; index >= 0; index-- {
		if messages[index].Role != corechat.RoleUser {
			break
		}
		count++
	}
	return count
}

func sameInteractionMessages(left, right []corechat.Message) (bool, error) {
	if len(left) != len(right) {
		return false, nil
	}
	effective, err := scoperun.EncodePayload(left)
	if err != nil {
		return false, fmt.Errorf("execution: effective instructions: %w", err)
	}
	frozen, err := scoperun.EncodePayload(right)
	if err != nil {
		return false, fmt.Errorf("execution: frozen instructions: %w", err)
	}
	return bytes.Equal(effective.JSON(), frozen.JSON()), nil
}

var _ interaction.ContextPreparer = (*interactionModelContextReducer)(nil)

func (i *interactionModelContextReducer) prepareInput(calling context.Context, request *corechat.Request) (*corechat.Request, error) {
	if len(i.session.modelInputs) == 0 {
		if err := i.session.selectedChat.AdmitInput(request); err != nil {
			return nil, &interaction.ContextFailure{Cause: err}
		}
		return request, nil
	}
	transformed, err := i.session.callComposition.PrepareInput(calling, i.session.modelInputs, i.start.ModelSelection, request)
	if err != nil {
		if _, definite := errors.AsType[*framecall.Refusal](err); definite {
			return nil, &interaction.ContextFailure{Cause: err}
		}
		return nil, err
	}
	if err := pluginsdk.ValidateModelInput(request, transformed); err != nil {
		return nil, &interaction.ContextFailure{Cause: err}
	}
	if err := i.session.selectedChat.AdmitInput(transformed); err != nil {
		return nil, &interaction.ContextFailure{Cause: err}
	}
	if err := i.session.selectedChat.AdmitRequest(calling, transformed); err != nil {
		return nil, err
	}
	return transformed, nil
}
