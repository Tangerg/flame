package runs

import (
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	corechat "github.com/Tangerg/scope/core/chat"
)

var (
	errExecutorContract = errors.New("runs: executor contract violation")
	errReducerInvariant = errors.New("runs: reducer invariant violation")
)

type reducerConfig struct {
	Opened    run.Run
	Workspace session.Workspace
	Isolated  bool
	Now       func() time.Time
}

type reducer struct {
	cfg                  reducerConfig
	resume               resumeBinding
	itemIDs              segmentItemIdentities
	modelCall            *modelCall
	toolCallIDs          map[string]struct{}
	toolPositions        map[toolPosition]string
	restoredToolAttempts map[string]OwnedToolAttempt
	tools                map[string]*openTool
	errFailure           *run.Failure
}

func newReducer(cfg reducerConfig) *reducer {
	return &reducer{
		cfg: cfg, itemIDs: newSegmentItemIdentities(cfg.Opened.ActiveSegmentID()),
		toolCallIDs: make(map[string]struct{}), toolPositions: make(map[toolPosition]string), tools: make(map[string]*openTool),
	}
}

// The pump swaps this in only after the batch succeeds, so a rejected write cannot
// consume model/tool state or mint identities the durable projection never saw.
func (r *reducer) clone() *reducer {
	if r == nil {
		return nil
	}
	cloned := *r
	cloned.modelCall = r.modelCall.clone()
	cloned.toolCallIDs = maps.Clone(r.toolCallIDs)
	cloned.toolPositions = maps.Clone(r.toolPositions)
	cloned.restoredToolAttempts = maps.Clone(r.restoredToolAttempts)
	cloned.tools = make(map[string]*openTool, len(r.tools))
	for callID, ref := range r.tools {
		cloned.tools[callID] = new(*ref)
	}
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
	if out.commit != nil && out.commit.writesNothing() {
		out.commit = nil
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
		if r.modelCall == nil || e.Text == "" {
			return reduction{}, nil
		}
		if err := r.appendStreamedText(&r.modelCall.text, e.Text); err != nil {
			return reduction{}, err
		}
		return reduction{preview: &previewText{item: r.modelCall.text.itemID(), channel: PreviewText, text: e.Text}}, nil
	case ReasoningDelta:
		if r.modelCall == nil || e.Text == "" {
			return reduction{}, nil
		}
		return reduction{}, r.appendStreamedText(&r.modelCall.reasoning, e.Text)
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

func (r *reducer) endSegment(ended SegmentEnded) (reduction, error) {
	ending := r.settledEnding(ended.Ending)
	out := r.durable()
	if err := r.endModelCall(&out, ModelObservation{}); err != nil {
		return reduction{}, err
	}
	if err := r.abandonTools(&out, ending, ended.unknownCalls); err != nil {
		return reduction{}, fmt.Errorf("%w: abandon tools: %w", errReducerInvariant, err)
	}
	terminal, err := r.finishedRun(ending, ended.Duration)
	if err != nil {
		return reduction{}, fmt.Errorf("%w: segment end: %w", errExecutorContract, err)
	}
	out.commit.Run = &terminal
	return out, nil
}

func (r *reducer) synthesizeTerminal(cancellationReason string) (reduction, error) {
	var ending run.Ending = run.Canceled{Detail: cancellationReason}
	if r.errFailure != nil {
		ending = run.Failed{Failure: *r.errFailure}
	}
	return r.reduce(NewSegmentEnded(ending, r.now().Sub(r.cfg.Opened.UpdatedAt())))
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
