package compaction

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/core/chat"
	"github.com/samber/lo"
)

type historyStore interface {
	View(context.Context, identity.SessionID) (conversation.View, error)
}

type Compactor struct {
	store        historyStore
	writer       *modeladapter.UtilityWriter
	instructions func(context.Context) (string, error)
}

func New(store historyStore, writer *modeladapter.UtilityWriter, instructions func(context.Context) (string, error)) (*Compactor, error) {
	if lo.IsNil(store) || writer == nil || instructions == nil {
		return nil, errors.New("compaction: conversation store, utility model and instructions are required")
	}
	return &Compactor{store: store, writer: writer, instructions: instructions}, nil
}

// Scope lends the conversation. Only the root matches a persisted view.
// The fixed instructions and this call's tail never enter a summary.
type Request struct {
	RootSession     *identity.SessionID
	History         []chat.Message
	Protected       int
	NativeDiscovery bool
	// Authorize lets the workspace refuse before anything is summarized.
	Authorize func() error
	// Measure prices the next call with these messages as its conversation.
	// Tokens is its result for the conversation as it stands.
	Measure func([]chat.Message) (int64, error)
	Tokens  int64
	Budget  modelref.InputBudget
}

type Replacement struct {
	Messages   []chat.Message
	Compaction conversation.Compaction
}

func (c *Compactor) Propose(ctx context.Context, r Request) (*Replacement, error) {
	history, protected := r.History, r.Protected
	var ephemeral []chat.Message
	var view conversation.View
	if r.RootSession != nil {
		var err error
		view, err = c.store.View(ctx, *r.RootSession)
		if err != nil {
			return nil, fmt.Errorf("compaction: read conversation: %w", err)
		}
		stored := view.Messages()
		start, err := ephemeralStart(r.History, stored)
		if err != nil {
			return nil, err
		}
		history, ephemeral = stored, r.History[start:]
		protected = max(0, protected-len(ephemeral))
	}
	if protected == len(history) {
		return nil, nil
	}
	cutoff := len(history) - protected
	// Keep the last user turn together when it still leaves room to summarize.
	// Otherwise widen the summary to the last unprotected message.
	for index := cutoff - 1; index > 0; index-- {
		if history[index].Role != chat.RoleUser {
			continue
		}
		turn, err := r.Measure(slices.Concat(history[index:], ephemeral))
		if err != nil {
			return nil, err
		}
		if !r.Budget.NeedsCompaction(turn) {
			cutoff = index
		}
		break
	}
	covered, err := view.CoveredThrough(cutoff)
	if err != nil {
		return nil, err
	}
	older, recent := history[:cutoff], slices.Concat(history[cutoff:], ephemeral)
	retained, err := retainReplay(older, r.NativeDiscovery)
	if err != nil {
		return nil, fmt.Errorf("compaction: preserve context replay: %w", err)
	}
	// The conversation of a model that thinks can consist of messages that have
	// to stay. A summary that replaces less than it may add makes no room, and
	// every further call would pay for another one.
	rest, err := r.Measure(slices.Concat(retained, recent))
	if err != nil {
		return nil, err
	}
	if r.Tokens-rest <= summaryOutputTokens {
		return nil, nil
	}
	if err := r.Authorize(); err != nil {
		return nil, fmt.Errorf("compaction: %w", err)
	}
	summary, err := c.summarize(ctx, modeladapter.RenderCompactionTranscript(older), "")
	if err != nil {
		return nil, fmt.Errorf("compaction: summarize model context: %w", err)
	}
	change := conversation.Compaction{Summary: summary, CoveredMessages: covered, Replay: retained}
	next := conversation.View{Prefix: &change, Recent: recent}
	return &Replacement{Messages: next.Messages(), Compaction: change}, nil
}

const requestedCompaction = `

The user asked for this summary, and their next message follows it directly. Keep the
questions, options and lists of the last answer exact, so that a short reply still
makes sense. Keep the result_id of an omitted tool result that may be read again.`

// Render once so a pending summary keeps only the transcript, never the
// attachments that the utility model will not see.
func (c *Compactor) PrepareCompaction(input runs.ContextCompaction, view conversation.View) (runs.CompactionWork, error) {
	history := view.Messages()
	covered, err := view.CoveredThrough(len(history))
	if err != nil {
		return nil, err
	}
	transcript := modeladapter.RenderCompactionTranscript(history)
	guidance := requestedCompaction
	if input.Direction != "" {
		guidance += "\n\nThe user's direction for what to keep, shorten or leave out:\n" + input.Direction
	}
	return func(ctx context.Context) (conversation.Compaction, error) {
		ctx = executionctx.WithRun(executionctx.WithRunScope(ctx, input.ExecutionScope, run.Capabilities{}), input.RunID)
		summary, err := c.summarize(ctx, transcript, guidance)
		if err != nil {
			return conversation.Compaction{}, fmt.Errorf("compaction: summarize model context: %w", err)
		}
		return conversation.Compaction{Summary: summary, CoveredMessages: covered}, nil
	}, nil
}
