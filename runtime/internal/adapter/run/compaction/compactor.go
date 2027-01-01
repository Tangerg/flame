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
	// Authorize lets the workspace refuse before anything is summarized.
	Authorize       func() error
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
	if err := r.Authorize(); err != nil {
		return nil, fmt.Errorf("compaction: %w", err)
	}
	change, err := c.replace(ctx, history[:cutoff], covered, r.NativeDiscovery, "")
	if err != nil {
		return nil, err
	}
	next := conversation.View{Prefix: &change, Recent: slices.Concat(history[cutoff:], ephemeral)}
	return &Replacement{Messages: next.Messages(), Compaction: change}, nil
}

const requestedCompaction = `

The user asked for this summary, and their next message follows it directly. Keep the
questions, options and lists of the last answer exact, so that a short reply still
makes sense.`

// Summarize replaces everything the next Run of a Session would read. Nobody
// knows yet which model that Run will use, so the tools already found stay.
func (c *Compactor) Summarize(ctx context.Context, session identity.SessionID, direction string) (conversation.Compaction, error) {
	view, err := c.store.View(ctx, session)
	if err != nil {
		return conversation.Compaction{}, fmt.Errorf("compaction: read conversation: %w", err)
	}
	history := view.Messages()
	covered, err := view.CoveredThrough(len(history))
	if err != nil {
		return conversation.Compaction{}, err
	}
	guidance := requestedCompaction
	if direction != "" {
		guidance += "\n\nThe user's direction for what to keep, shorten or leave out:\n" + direction
	}
	return c.replace(ctx, history, covered, true, guidance)
}

func (c *Compactor) replace(ctx context.Context, older []chat.Message, covered int, nativeDiscovery bool, guidance string) (conversation.Compaction, error) {
	retained, err := retainReplay(older, nativeDiscovery)
	if err != nil {
		return conversation.Compaction{}, fmt.Errorf("compaction: preserve context replay: %w", err)
	}
	summary, err := c.summarize(ctx, older, guidance)
	if err != nil {
		return conversation.Compaction{}, fmt.Errorf("compaction: summarize model context: %w", err)
	}
	return conversation.Compaction{Summary: summary, CoveredMessages: covered, Replay: retained}, nil
}
