package runs

import (
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	corechat "github.com/Tangerg/scope/core/chat"
)

var (
	errExecutorContract = errors.New("runs: executor contract violation")
	errReducerInvariant = errors.New("runs: reducer invariant violation")
)

type reducerConfig struct {
	Opened       run.Run
	WorkspaceCWD string
	Isolated     bool
	Now          func() time.Time
}

type reducer struct {
	cfg                  reducerConfig
	resume               resumeBinding
	itemIDs              segmentItemIdentities
	accrued              run.Metrics
	contextTokens        int64
	segmentDuration      time.Duration
	text                 *openText
	reasoning            *openText
	modelCalls           map[string]modelCall
	modelBoundaryClosed  bool
	toolCallIDs          map[string]struct{}
	toolPositions        map[toolPosition]string
	restoredToolAttempts map[string]OpenToolInvocation
	tools                map[string]*openTool
	errFailure           *run.Failure
}

func newReducer(cfg reducerConfig) *reducer {
	return &reducer{
		cfg: cfg, itemIDs: newSegmentItemIdentities(cfg.Opened.ActiveSegmentID()),
		accrued: cfg.Opened.Metrics(), contextTokens: cfg.Opened.ContextTokens(),
		modelCalls: make(map[string]modelCall), toolCallIDs: make(map[string]struct{}),
		toolPositions: make(map[toolPosition]string), tools: make(map[string]*openTool),
	}
}

// The pump swaps this in only after the batch succeeds, so a rejected write cannot
// consume model/tool state or mint identities the durable projection never saw.
func (r *reducer) clone() *reducer {
	if r == nil {
		return nil
	}
	cloned := *r
	cloned.modelCalls = maps.Clone(r.modelCalls)
	cloned.toolCallIDs = maps.Clone(r.toolCallIDs)
	cloned.toolPositions = maps.Clone(r.toolPositions)
	cloned.restoredToolAttempts = maps.Clone(r.restoredToolAttempts)
	cloned.tools = make(map[string]*openTool, len(r.tools))
	for callID, ref := range r.tools {
		cloned.tools[callID] = new(*ref)
	}
	cloned.text = r.text.clone()
	cloned.reasoning = r.reasoning.clone()
	cloned.resume.callItems = maps.Clone(r.resume.callItems)
	return &cloned
}

func (r *reducer) nextItemID() (identity.ItemID, error) { return r.itemIDs.Next() }

func (r *reducer) open(opening segmentOpening) (reduction, error) {
	if r.cfg.Opened.State() != run.Running {
		return reduction{}, fmt.Errorf("%w: opening a %s Run", errReducerInvariant, r.cfg.Opened.State())
	}
	var out reduction
	var conversation *corechat.Message
	var input []transcript.ContentBlock
	var origin transcript.UserInputOrigin
	switch opening := opening.(type) {
	case rootOpening:
		if r.cfg.Opened.Lineage().IsRoot() {
			conversation = opening.ConversationInput
			if !opening.ModelOnlyInput {
				input, origin = opening.Input, transcript.UserInputOpening
			}
		}
	case treeResumption:
		if r.cfg.Opened.Lineage().IsRoot() {
			input, origin = opening.Input, transcript.UserInputResume
		}
	default:
		return reduction{}, fmt.Errorf("%w: unknown segment opening %T", errReducerInvariant, opening)
	}
	if len(input) != 0 || conversation != nil {
		out.commit = r.newEventCommit()
	}
	if len(input) != 0 {
		id := userMessageItemID(r.cfg.Opened.ActiveSegmentID())
		item, err := transcript.NewUserMessage(r.itemIdentity(id, r.now()), origin, input)
		if err != nil {
			return reduction{}, err
		}
		out.completeItem(ItemWrite{item: item})
	}
	if conversation != nil {
		out.commit.ConversationMessages = []corechat.Message{conversation.Clone()}
	}
	return out, out.validate(run.Running)
}

func (r *reducer) reduce(ev ExecutionFact) (reduction, error) {
	out, err := r.reduceFact(ev)
	if err != nil {
		return reduction{}, err
	}
	if out.commit != nil {
		out.commit.CommitID = newRunCommitID()
	}
	expected := run.Running
	if engineEventEndsSegment(ev) {
		expected = run.Finished
	}
	return out, out.validate(expected)
}

func (r *reducer) reduceFact(ev ExecutionFact) (reduction, error) {
	switch e := ev.(type) {
	case MessageDelta:
		if r.modelBoundaryClosed || e.Text == "" {
			return reduction{}, nil
		}
		if err := r.appendStreamedText(&r.text, e.Text); err != nil {
			return reduction{}, err
		}
		return reduction{preview: &previewText{item: r.text.itemID(), channel: "text", text: e.Text}}, nil
	case ReasoningDelta:
		if r.modelBoundaryClosed || e.Text == "" {
			return reduction{}, nil
		}
		return reduction{}, r.appendStreamedText(&r.reasoning, e.Text)
	case ToolOutputDelta:
		return r.streamToolOutput(e)
	case ModelCallStarted:
		return r.startModelCall(e)
	case ModelCallCompleted:
		return r.completeModelCall(e)
	case ModelCallFailed:
		return r.failModelCall(e)
	case ToolCallStarted:
		if attempt, restored := r.restoredToolAttempts[e.CallID]; restored {
			return reduction{}, r.adoptToolAttempt(e, attempt)
		}
		return r.startToolCall(e)
	case ToolCallPrepared:
		return r.prepareToolCall(e)
	case ToolResultCommitted:
		return r.finishToolResult(e)
	case UserInputsApplied:
		return r.applyUserInputs(e)
	case CompactionBoundary:
		events, err := r.compaction(e)
		if err != nil {
			err = fmt.Errorf("%w: compaction: %w", errReducerInvariant, err)
		}
		return events, err
	case SegmentEnded:
		return r.endSegment(e)
	default:
		return reduction{}, fmt.Errorf("%w: unhandled event %T", errExecutorContract, ev)
	}
}

func (r *reducer) applyUserInputs(applied UserInputsApplied) (reduction, error) {
	if !r.cfg.Opened.Lineage().IsRoot() || len(applied.Inputs) == 0 {
		return reduction{}, fmt.Errorf("%w: expected applied inputs for the root Run", errExecutorContract)
	}
	out := r.durable()
	messages := make([]corechat.Message, len(applied.Inputs))
	for index, input := range applied.Inputs {
		// Resume created its Item at acceptance; a Steer Item appears when applied.
		if steer, ok := input.(PreparedSteer); ok {
			item, err := transcript.NewUserMessage(r.itemIdentity(steer.itemID, r.now()), transcript.UserInputSteer, steer.input)
			if err != nil {
				return reduction{}, fmt.Errorf("%w: applied steer Item: %w", errExecutorContract, err)
			}
			out.completeItem(ItemWrite{item: item})
		}
		message, err := MaterializeUserMessage(input.Input())
		if err != nil {
			return reduction{}, fmt.Errorf("%w: applied user input %d: %w", errExecutorContract, index, err)
		}
		messages[index] = message
	}
	out.commit.ConversationMessages = messages
	return out, nil
}

func (r *reducer) endSegment(ended SegmentEnded) (reduction, error) {
	if _, lost := ended.Ending.(run.Lost); len(r.modelCalls) > 0 && !lost {
		return reduction{}, fmt.Errorf(
			"%w: segment ended with %d unsettled model calls",
			errExecutorContract,
			len(r.modelCalls),
		)
	}
	modelInvocations, err := r.closeLostModelCalls(ended.Ending)
	if err != nil {
		return reduction{}, fmt.Errorf("%w: %w", errExecutorContract, err)
	}
	r.segmentDuration = ended.Duration
	out := r.durable()
	if err := r.retainIncompleteModelOutput(&out, ModelObservation{}); err != nil {
		return reduction{}, fmt.Errorf("%w: retain unsettled model output: %w", errReducerInvariant, err)
	}
	out.commit.ModelInvocations = modelInvocations
	if err := r.abandonTools(&out, ended.Ending); err != nil {
		return reduction{}, fmt.Errorf("%w: abandon tools: %w", errReducerInvariant, err)
	}
	terminal, err := r.finishedRun(ended.Ending, ended.unresolvedEffects)
	if err != nil {
		return reduction{}, fmt.Errorf("%w: segment end: %w", errExecutorContract, err)
	}
	out.commit.Run = &terminal
	return out, nil
}

func (r *reducer) synthesizeTerminal(rootCancellationReason string) (reduction, error) {
	var ending run.Ending = run.Canceled{Detail: rootCancellationReason}
	if len(r.modelCalls) > 0 {
		ending = run.Lost{Loss: run.Loss{Reason: run.LossUnresolvedModelCall}}
	} else if r.errFailure != nil {
		ending = run.Failed{Failure: *r.errFailure}
	}
	return r.reduce(NewSegmentEnded(ending, r.segmentDuration))
}

func (r *reducer) abort(cause error) {
	if r.errFailure == nil {
		r.errFailure = &run.Failure{Kind: run.FailureInternal, Detail: run.Diagnostic(cause)}
	}
}

func (r *reducer) now() time.Time {
	now := r.cfg.Now().UTC()
	if opened := r.cfg.Opened.UpdatedAt(); now.Before(opened) {
		return opened
	}
	return now
}
