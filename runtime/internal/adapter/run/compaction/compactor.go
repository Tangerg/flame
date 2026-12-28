package compaction

import (
	"context"
	"errors"
	"fmt"
	"slices"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/core/chat"
	"github.com/samber/lo"
)

type historyStore interface {
	Read(context.Context, identity.SessionID) ([]chat.Message, error)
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

// The conversation is borrowed from Scope. Only a root can replace durable
// history. The fixed instructions and this call's tail never enter a summary.
type Request struct {
	RootSession     *identity.SessionID
	History         []chat.Message
	Protected       int
	NativeDiscovery bool
	Before          func() (bool, error)
	NeedsCompaction func([]chat.Message) (bool, error)
}

type Replacement struct {
	Messages []chat.Message
	Summary  string
	Rewrite  *Rewrite
}

// Rewrite is the durable part of a proposal recorded with the model call.
// It becomes a conversation.Compaction when the call is dispatched.
type Rewrite struct {
	ExpectedCount int            `json:"expectedCount"`
	Cutoff        int            `json:"cutoff"`
	PrefixAfter   int            `json:"prefixAfter"`
	Messages      []chat.Message `json:"messages"`
}

func (c *Compactor) Propose(ctx context.Context, r Request) (*Replacement, error) {
	history, protected := r.History, r.Protected
	var ephemeral []chat.Message
	if r.RootSession != nil {
		stored, err := c.store.Read(ctx, *r.RootSession)
		if err != nil {
			return nil, fmt.Errorf("compaction: read conversation: %w", err)
		}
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
	prefix := chat.NewSystemMessage(summaryPrefix + summary)
	replacement := slices.Concat([]chat.Message{prefix}, retained, recent)
	result := &Replacement{Messages: append(slices.Clip(replacement), ephemeral...), Summary: summary}
	if r.RootSession != nil {
		result.Rewrite = &Rewrite{ExpectedCount: len(history), Cutoff: cutoff, PrefixAfter: 1 + len(retained), Messages: replacement}
	}
	return result, nil
}
