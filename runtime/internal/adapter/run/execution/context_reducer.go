package execution

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/adapter/run/compaction"
	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
	coreinvocation "github.com/Tangerg/scope/core/invocation"
)

type interactionModel struct {
	compactor    *compaction.Compactor
	composer     *WorkingContextComposer
	session      *interactionSession
	instructions chat.Message
	catalog      []chat.Message
	rebind       func([]chat.Message) error
}

func newInteractionModel(
	compactor *compaction.Compactor,
	composer *WorkingContextComposer,
	session *interactionSession,
	instructions chat.Message,
	manifest toolset.Manifest,
) *interactionModel {
	return &interactionModel{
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
func (i *interactionModel) PrepareContext(
	ctx context.Context,
	preparation interaction.ContextInvocation,
) (interaction.PreparedContext, error) {
	prepared, err := i.prepare(ctx, preparation)
	if err != nil {
		err = errors.Join(err, i.session.rememberModelFailure(preparation.Effect.ID().Process, err))
	}
	return prepared, coreinvocation.PrerequisiteFailed.Reconcile(err)
}

func (i *interactionModel) prepare(ctx context.Context, preparation interaction.ContextInvocation) (interaction.PreparedContext, error) {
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
	return i.reduce(calling, preparation, invocation, request)
}

// Scope supplies an owned request. Only the retained conversation is replaced.
// Plugin input and the live state tail apply to this call alone.
func (i *interactionModel) reduce(
	ctx context.Context, preparation interaction.ContextInvocation, invocation modelCallSource,
	request *chat.Request,
) (interaction.PreparedContext, error) {
	s := i.session
	selected, err := s.resolveChat(ctx)
	if err != nil {
		return interaction.PreparedContext{}, err
	}
	history := request.Messages[1:]
	tail, err := i.appendTail(ctx, request)
	if err != nil {
		return interaction.PreparedContext{}, err
	}
	change, err := i.review(ctx, selected, invocation, request, history, tail)
	if err != nil {
		return interaction.PreparedContext{}, err
	}

	var prepared interaction.PreparedContext
	annotation := preparedAnnotation{Source: selected.Source()}
	if change != nil {
		annotation.Compaction = &change.Compaction
		prepared.Messages = slices.Concat(request.Messages[:1], change.Messages)
		if err := i.rebind(prepared.Messages); err != nil {
			return interaction.PreparedContext{}, err
		}
		// The retained conversation determines which tools Scope exposes.
		request, err = preparation.RequestFor(prepared)
		if err != nil {
			return interaction.PreparedContext{}, err
		}
		// The summary itself can spend one or more calls from the shared budget.
		tail, err = i.appendTail(ctx, request)
		if err != nil {
			return interaction.PreparedContext{}, err
		}
	}
	transforms := s.composition.Inputs
	if len(transforms) > 0 {
		request, err = s.callComposition.PrepareInput(ctx, transforms, s.start.ModelSelection, request)
		if err != nil {
			return interaction.PreparedContext{}, err
		}
	}
	if change != nil || len(transforms) > 0 {
		if err := selected.AdmitRequest(ctx, request); err != nil {
			return interaction.PreparedContext{}, err
		}
	}
	if len(tail) > 0 || len(transforms) > 0 {
		prepared.Request = &interaction.Input{Messages: request.Messages, Options: request.Options}
	}
	prepared.Annotation, err = scoperun.EncodePayload(annotation)
	return prepared, err
}

func (i *interactionModel) appendTail(ctx context.Context, request *chat.Request) ([]chat.Message, error) {
	start := &i.session.start
	state, err := i.composer.currentRunState(ctx, start.SessionID, start.RunID)
	if err != nil {
		return nil, err
	}
	first := len(request.Messages)
	request.Messages = append(request.Messages, state...)
	request.Messages = append(request.Messages, i.catalog...)
	return request.Messages[first:], nil
}

// Check the complete offer before loading the durable prefix. A transform or
// summary can change what the model accepts and must be admitted on its own.
func (i *interactionModel) review(
	ctx context.Context, selected modeladapter.Chat, invocation modelCallSource, request *chat.Request, history, tail []chat.Message,
) (*compaction.Replacement, error) {
	s := i.session
	limits, err := selected.TokenLimits().Budget(request.Options.MaxOutputTokens)
	if err != nil {
		return nil, err
	}
	process := invocation.effect.Process
	budget := contextBudget{InputBudget: limits}

	// A plugin or a shorter history may remove content the selected model cannot
	// accept. Never send such a candidate to the provider's counter.
	transformed := len(s.composition.Inputs) > 0
	var inputErr error
	if !transformed {
		inputErr = selected.AdmitInput(request)
		if inputErr == nil {
			budget.counter = selected.Counter()
		} else if _, unsupported := errors.AsType[*models.UnsupportedInputError](inputErr); !unsupported {
			return nil, inputErr
		}
	}
	count, err := budget.measure(ctx, request)
	if err != nil {
		return nil, err
	}
	protected := protectedTail(invocation, history, len(s.start.Conversation))
	if protected < len(history) && budget.NeedsCompaction(count) {
		measure := func(recent []chat.Message) (int64, error) {
			candidate := *request
			candidate.Messages = slices.Concat(request.Messages[:1], recent, tail)
			return budget.measure(ctx, &candidate)
		}
		// No summary can shrink the mandatory input. An input plugin still can.
		if !transformed && budget.Bounded() {
			minimum, err := measure(history[len(history)-protected:])
			if err != nil {
				return nil, err
			}
			if err := budget.Admit(minimum); err != nil {
				return nil, err
			}
		}
		proposal := compaction.Request{
			History: history, Protected: protected,
			NativeDiscovery: request.Discovery != nil,
			Before:          func() (bool, error) { return i.composer.beforeCompaction(ctx, s.start.SessionID, s.start.Workspace) },
			NeedsCompaction: func(recent []chat.Message) (bool, error) {
				n, err := measure(recent)
				return budget.NeedsCompaction(n), err
			},
		}
		if process.IsRoot() {
			proposal.RootSession = &s.start.SessionID
		}
		change, err := i.compactor.Propose(ctx, proposal)
		if err != nil || change != nil {
			return change, err
		}
	}
	if transformed || inputErr != nil {
		return nil, inputErr
	}
	return nil, budget.Admit(count)
}

func protectedTail(invocation modelCallSource, history []chat.Message, initialLength int) int {
	if !invocation.effect.Process.IsRoot() {
		if invocation.sequence == 1 {
			return len(history)
		}
		return 0
	}
	if invocation.sequence == 1 {
		// The opening is the last message of the initial conversation.
		return len(history) - initialLength + 1
	}
	// Later rounds follow a tool result. Only inputs present in this
	// preparation belong to its protected suffix.
	n := 0
	for n < len(history) && history[len(history)-1-n].Role == chat.RoleUser {
		n++
	}
	return n
}
