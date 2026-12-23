package segment

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/samber/lo"
)

const titleMaintenance = "title"

type generatedTitles interface {
	PrepareGeneratedTitle(ctx context.Context, sessionID identity.SessionID, runID identity.RunID) (*sessions.GeneratedTitle, error)
}

type SessionNamerConfig struct {
	Titles   generatedTitles
	Generate func(context.Context, identity.SessionID, string) (string, error)
	Tasks    taskLauncher
}

type SessionNamer struct {
	titles   generatedTitles
	generate func(context.Context, identity.SessionID, string) (string, error)
	tasks    taskLauncher
}

var _ runs.SessionNamer = (*SessionNamer)(nil)

func NewSessionNamer(cfg SessionNamerConfig) (*SessionNamer, error) {
	for _, required := range []struct {
		name  string
		value any
	}{
		{"session titles", cfg.Titles},
		{"title provider", cfg.Generate},
		{"task launcher", cfg.Tasks},
	} {
		if lo.IsNil(required.value) {
			return nil, fmt.Errorf("segment: %s are required", required.name)
		}
	}
	return &SessionNamer{titles: cfg.Titles, generate: cfg.Generate, tasks: cfg.Tasks}, nil
}

func (n *SessionNamer) NameSession(ctx context.Context, opened runs.Opened) {
	if opened.UserText == "" {
		return
	}
	ctx = executionctx.WithSessionScope(ctx, opened.SessionID, opened.WorkspaceCWD)
	claim, err := n.titles.PrepareGeneratedTitle(ctx, opened.SessionID, opened.RunID)
	if err != nil {
		n.report(ctx, opened, func(context.Context) error {
			return fmt.Errorf("segment: prepare generated title for Session %q: %w", opened.SessionID, err)
		})
		return
	}
	if claim == nil {
		return
	}
	if !n.tasks.Start(ctx, func(ctx context.Context) {
		defer claim.Release()
		n.report(ctx, opened, func(ctx context.Context) error { return n.name(ctx, claim, opened) })
	}) {
		claim.Release()
	}
}

func (n *SessionNamer) name(ctx context.Context, claim *sessions.GeneratedTitle, opened runs.Opened) error {
	title, generationErr := n.generate(ctx, opened.SessionID, opened.UserText)
	title = strings.TrimSpace(title)
	if generationErr != nil {
		generationErr = fmt.Errorf("segment: generate title for session %q: %w", opened.SessionID, generationErr)
	}
	if title == "" {
		return generationErr
	}
	if err := claim.Apply(ctx, title); err != nil {
		return errors.Join(generationErr, fmt.Errorf("segment: apply generated title to Session %q: %w", opened.SessionID, err))
	}
	return generationErr
}

func (n *SessionNamer) report(ctx context.Context, opened runs.Opened, naming func(context.Context) error) {
	if err := observeMaintenance(ctx, opened.SessionID, opened.RunID, titleMaintenance, naming); err != nil {
		slog.WarnContext(ctx, "segment: name session", telemetry.RunID(opened.RunID), telemetry.Error(err))
	}
}
