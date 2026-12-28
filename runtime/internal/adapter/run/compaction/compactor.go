package compaction

import (
	"context"
	"errors"
	"fmt"
	"slices"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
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
	Before          func() (bool, error)
	NeedsCompaction func([]chat.Message) (bool, error)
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
		crowded, err := r.NeedsCompaction(slices.Concat(history[index:], ephemeral))
		if err != nil {
			return nil, err
		}
		if !crowded {
			cutoff = index
		}
		break
	}
	covered, err := view.CoveredThrough(cutoff)
	if err != nil {
		return nil, err
	}
	allowed, err := r.Before()
	if err != nil {
		return nil, fmt.Errorf("compaction: pre-compaction hooks: %w", err)
	}
	if !allowed {
		return nil, errors.New("compaction: required model context compaction was vetoed")
	}

	older, recent := history[:cutoff], history[cutoff:]
	retained, err := retainReplay(older, r.NativeDiscovery)
	if err != nil {
		return nil, fmt.Errorf("compaction: preserve context replay: %w", err)
	}
	summary, err := c.summarize(ctx, older)
	if err != nil {
		return nil, fmt.Errorf("compaction: summarize model context: %w", err)
	}
	change := conversation.Compaction{Summary: summary, CoveredMessages: covered, Replay: retained}
	next := conversation.View{Prefix: &change, Recent: slices.Concat(recent, ephemeral)}
	return &Replacement{Messages: next.Messages(), Compaction: change}, nil
}
