package execution

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/adapter/run/compaction"
	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	modelapp "github.com/Tangerg/flame/runtime/internal/application/integration/models"

	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	corechat "github.com/Tangerg/scope/core/chat"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
)

type interactionModelContextReducer struct {
	compactor    *compaction.Compactor
	composer     *WorkingContextComposer
	session      *interactionSession
	instructions corechat.Message
	catalog      []corechat.Message
	rebind       func([]corechat.Message) error
}

func newInteractionModelContextReducer(
	compactor *compaction.Compactor,
	composer *WorkingContextComposer,
	session *interactionSession,
	instructions corechat.Message,
	manifest toolset.Manifest,
) *interactionModelContextReducer {
	return &interactionModelContextReducer{
		compactor:    compactor,
		composer:     composer,
		session:      session,
		instructions: instructions,
		catalog:      deferredCatalogMessage(manifest),
		rebind:       manifest.RebindDisclosures,
	}
}

// The model call is never made without its context, so a step that got no answer
// leaves nothing to find out: every failure here is a definite one.
func (i *interactionModelContextReducer) PrepareContext(
	ctx context.Context,
	preparation interaction.ContextInvocation,
) (interaction.PreparedContext, error) {
	prepared, err := i.prepare(ctx, preparation)
	if err != nil {
		err = errors.Join(err, i.session.rememberModelFailure(preparation.Effect.ID().Process, err))
	}
	return prepared, coreinvocation.PrerequisiteFailed.Reconcile(err)
}

func (i *interactionModelContextReducer) prepare(ctx context.Context, preparation interaction.ContextInvocation) (interaction.PreparedContext, error) {
	request := preparation.Request()
	invocation := modelSource(preparation.Effect, preparation.Sequence())
	if request == nil || !invocation.valid() {
		return interaction.PreparedContext{}, errors.New("execution: model preparation requires an attributed request")
	}
	if err := i.session.awaitDispatchSegment(ctx); err != nil {
		return interaction.PreparedContext{}, err
	}
	if err := i.session.commitRejectedToolFeedback(ctx, invocation, request); err != nil {
		return interaction.PreparedContext{}, err
	}
	if len(request.Messages) < 2 || !reflect.DeepEqual(request.Messages[0], i.instructions) {
		return interaction.PreparedContext{}, fmt.Errorf("execution: model context lost its frozen instructions or its conversation (messages=%d)", len(request.Messages))
	}
	id, err := modelInvocationID(invocation)
	if err != nil {
		return interaction.PreparedContext{}, err
	}
	calling, err := i.session.modelCallContext(ctx, invocation, id.String())
	if err != nil {
		return interaction.PreparedContext{}, err
	}
	state, err := i.composer.currentSessionState(calling, i.session.start.SessionID)
	if err != nil {
		return interaction.PreparedContext{}, err
	}
	return i.reduce(calling, preparation, invocation, request, slices.Concat(state, i.catalog))
}

// Scope supplies an owned request. Only the retained conversation is replaced.
// Plugin input and the live state tail apply to this call alone.
func (i *interactionModelContextReducer) reduce(
	ctx context.Context, preparation interaction.ContextInvocation, invocation modelCallSource,
	request *corechat.Request, tail []corechat.Message,
) (interaction.PreparedContext, error) {
	s := i.session
	history := request.Messages[1:]
	request.Messages = append(request.Messages, tail...)
	estimate, change, err := i.review(ctx, invocation, request, history, tail)
	if err != nil {
		return interaction.PreparedContext{}, err
	}

	var prepared interaction.PreparedContext
	annotation := preparedAnnotation{EstimatedTokens: estimate}
	if change != nil {
		annotation.Compaction = &preparedCompaction{
			Summary: change.Summary, MessagesBefore: len(history),
			MessagesAfter: len(change.Messages), Rewrite: change.Rewrite,
		}
		prepared.Messages = slices.Concat(request.Messages[:1], change.Messages)
		if err := i.rebind(prepared.Messages); err != nil {
			return interaction.PreparedContext{}, err
		}
		// The retained conversation determines which tools Scope exposes.
		request, err = preparation.RequestFor(prepared)
		if err != nil {
			return interaction.PreparedContext{}, err
		}
		request.Messages = append(request.Messages, tail...)
	}
	transforms := s.composition.Inputs
	if len(transforms) > 0 {
		request, err = s.callComposition.PrepareInput(ctx, transforms, s.start.ModelSelection, request)
		if err != nil {
			return interaction.PreparedContext{}, err
		}
	}
	if change != nil || len(transforms) > 0 {
		annotation.EstimatedTokens, err = s.selectedChat.AdmitRequest(ctx, request)
		if err != nil {
			return interaction.PreparedContext{}, err
		}
	}
	if len(tail) > 0 || len(transforms) > 0 {
		prepared.Request = &interaction.Input{Messages: request.Messages, Options: request.Options}
	}
	prepared.Annotation, err = scoperun.EncodePayload(annotation)
	return prepared, err
}

// Check the complete offer before loading the durable prefix. A transform or
// rewrite can change what the model accepts and must be admitted on its own.
func (i *interactionModelContextReducer) review(
	ctx context.Context, invocation modelCallSource, request *corechat.Request, history, tail []corechat.Message,
) (int, *compaction.Replacement, error) {
	s := i.session
	limits, err := s.selectedChat.TokenLimits().Budget(request.Options.MaxOutputTokens)
	if err != nil {
		return 0, nil, err
	}
	process := invocation.effect.Process
	s.state.mu.Lock()
	budget := contextBudget{InputBudget: limits, adjustment: s.state.inputAdjustments[process]}
	pending := len(s.state.pendingInputs) > 0
	s.state.mu.Unlock()

	// A plugin or a shorter history may remove content the selected model cannot
	// accept. Never send such a candidate to the provider's counter.
	transformed := len(s.composition.Inputs) > 0
	var inputErr error
	if !transformed {
		inputErr = s.selectedChat.AdmitInput(request)
		if inputErr == nil {
			budget.counter = s.selectedChat.Counter()
		} else if _, unsupported := errors.AsType[*modelapp.UnsupportedInputError](inputErr); !unsupported {
			return 0, nil, inputErr
		}
	}
	estimate, count, err := budget.measure(ctx, request)
	if err != nil {
		return 0, nil, err
	}
	protected := protectedTail(invocation, history, pending)
	if protected < len(history) && budget.NeedsCompaction(count) {
		measure := func(recent []corechat.Message) (int64, error) {
			candidate := *request
			candidate.Messages = slices.Concat(request.Messages[:1], recent, tail)
			_, n, err := budget.measure(ctx, &candidate)
			return n, err
		}
		// No summary can shrink the mandatory input. An input plugin still can.
		if !transformed && budget.Bounded() {
			minimum, err := measure(history[len(history)-protected:])
			if err != nil {
				return 0, nil, err
			}
			if err := budget.Admit(minimum); err != nil {
				return 0, nil, err
			}
		}
		proposal := compaction.Request{
			History: history, Protected: protected,
			NativeDiscovery: request.Discovery != nil,
			Before:          func() (bool, error) { return i.composer.beforeCompaction(ctx, s.start.SessionID, s.start.WorkspaceCWD) },
			NeedsCompaction: func(recent []corechat.Message) (bool, error) {
				n, err := measure(recent)
				return budget.NeedsCompaction(n), err
			},
		}
		if process.IsRoot() {
			proposal.RootSession = &s.start.SessionID
		}
		change, err := i.compactor.Propose(ctx, proposal)
		if err != nil || change != nil {
			return 0, change, err
		}
	}
	if transformed || inputErr != nil {
		return 0, nil, inputErr
	}
	return estimate, nil, budget.Admit(count)
}

func protectedTail(invocation modelCallSource, history []corechat.Message, pending bool) int {
	first := invocation.sequence == 1
	if !invocation.effect.Process.IsRoot() {
		if first {
			return len(history)
		}
		return 0
	}
	protected := 0
	if first {
		protected = 1
	}
	if pending {
		n := 0
		for n < len(history) && history[len(history)-1-n].Role == corechat.RoleUser {
			n++
		}
		protected = max(protected, n)
	}
	return protected
}
