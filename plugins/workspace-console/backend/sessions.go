package main

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// followSessions closes the terminals of each session that is deleted.
func (c *console) followSessions(setup backend.Setup) error {
	if setup.Runtime == nil {
		return nil
	}
	calling, err := setup.Background(c.ctx)
	if err != nil {
		return err
	}
	return setup.Lifetime.Go(calling, func(ctx context.Context) {
		setup.Runtime.WatchRuntimeTopics(ctx, []protocol.Topic{{Name: protocol.TopicSessions}}, func(event protocol.CatalogEvent) {
			for session := range c.affected(event) {
				// The subscription has to go on while the session is looked up.
				_ = setup.Lifetime.Go(calling, func(ctx context.Context) {
					_, err := setup.Runtime.GetSession(ctx, protocol.GetSessionRequest{SessionID: session})
					switch {
					case errors.Is(err, protocol.ErrNotFound):
						c.endSession(session)
					case err != nil && ctx.Err() == nil:
						slog.WarnContext(ctx, "workspace console: look up a session", "error", err)
					}
				})
			}
		}, func(err error) {
			slog.WarnContext(ctx, "workspace console: watch the sessions", "error", err)
		})
	})
}

// affected returns the sessions with terminals that an event is about.
func (c *console) affected(event protocol.CatalogEvent) map[string]bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	sessions := make(map[string]bool)
	for _, t := range c.terminals {
		session := t.identify().session
		if event.Invalidate == nil || event.Invalidate.Topic.SessionID == "" || event.Invalidate.Topic.SessionID == session {
			sessions[session] = true
		}
	}
	return sessions
}

func (c *console) endSession(session string) {
	c.mu.Lock()
	open := openedLocked[terminal](c, session)
	c.mu.Unlock()
	for _, t := range open {
		if err := c.end(t.identify().id); err != nil {
			slog.Warn("workspace console: close a terminal of a deleted session", "error", err)
		}
	}
}
