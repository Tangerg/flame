package main

import (
	"context"
	"errors"
	"strings"

	"github.com/Tangerg/flame/plugins/session-search/internal/history"
	"github.com/Tangerg/flame/plugins/session-search/internal/wire"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	maxMatches    = 20
	excerptLength = 160
)

// reader answers from the index and takes every text from Runtime.
type reader struct {
	index   *history.Index
	runtime *runtimeclient.Client
	// behind reports that the index lacks something Runtime has.
	behind func() bool
}

func (r reader) find(ctx context.Context, input wire.FindInput) (wire.FindResult, error) {
	result := wire.FindResult{Matches: []wire.Match{}, Incomplete: r.behind()}
	words := history.Words(input.Query)
	if len(words) == 0 && strings.TrimSpace(input.Query) != "" {
		return result, nil
	}
	_, err := r.each(ctx, history.Query{Words: words, Limit: maxMatches}, excerptLength, func(match history.Match, excerpt string, found []history.Span) {
		spans := make([]wire.Span, len(found))
		for i, span := range found {
			spans[i] = wire.Span(span)
		}
		result.Matches = append(result.Matches, wire.Match{
			SessionID: match.Session.ID, Title: match.Session.Title, ItemID: match.Message.ItemID,
			SentAt: match.Message.SentAt, Excerpt: excerpt, Found: spans,
		})
	})
	return result, err
}

// each passes an excerpt of every match that Runtime still has. A Session that
// was deleted or rolled back since is left out.
func (r reader) each(ctx context.Context, query history.Query, length int, show func(match history.Match, excerpt string, found []history.Span)) (string, error) {
	page, err := r.index.Find(ctx, query)
	if err != nil {
		return "", err
	}
	for _, match := range page.Rows {
		text, err := r.text(ctx, match.Session, match.Message)
		if errors.Is(err, errGone) {
			continue
		}
		if err != nil {
			return "", err
		}
		if match.Message.Author == protocol.ItemAssistant {
			text = history.Plain(text)
		}
		excerpt, found := history.Excerpt(text, query.Words, length)
		show(match, excerpt, found)
	}
	return page.NextCursor, nil
}

var errGone = errors.New("the message is no longer there")

func (r reader) text(ctx context.Context, session history.Session, message history.Message) (string, error) {
	item, err := r.runtime.GetItem(ctx, protocol.GetItemRequest{SessionKey: session.Key(), ItemID: message.ItemID})
	if errors.Is(err, protocol.ErrNotFound) || errors.Is(err, protocol.ErrHistoryChanged) {
		return "", errGone
	}
	if err != nil {
		return "", err
	}
	return messageText(*item), nil
}
