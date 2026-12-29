package builtin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/workspace/skillcatalog"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	toolcontract "github.com/Tangerg/scope/core/tool"
	skillspec "github.com/Tangerg/scope/skills"
	skillstool "github.com/Tangerg/scope/tools/skills"
	"github.com/samber/lo"
)

type SkillUsageRecorder interface {
	RecordUse(ctx context.Context, name string, now time.Time) error
}

type SkillReaders struct {
	Tools     []toolcontract.Tool
	Selection skillcatalog.Selection
	Summaries []skillspec.Summary
}

func BuildReaders(ctx context.Context, cwd session.Workspace, userDir string, recorder SkillUsageRecorder, sources skillcatalog.Sources, kept *skillcatalog.Selection) (SkillReaders, error) {
	if lo.IsNil(recorder) {
		return SkillReaders{}, errors.New("skill: usage recorder is required")
	}
	recordUse := func(ctx context.Context, name string) {
		if err := recorder.RecordUse(ctx, name, time.Now()); err != nil {
			slog.ErrorContext(ctx, "skill: record usage failed", slog.Any("skill.name", name), telemetry.Error(err))
		}
	}
	source, selection, err := skillcatalog.Select(ctx, cwd, userDir, sources, recordUse, kept)
	if err != nil {
		return SkillReaders{}, fmt.Errorf("skill: build source: %w", err)
	}
	if source == nil {
		return SkillReaders{}, nil
	}
	summaries, err := source.List(ctx)
	if err != nil {
		return SkillReaders{}, err
	}
	tools, err := skillstool.NewTools(source, skillstool.Config{})
	if err != nil {
		return SkillReaders{}, fmt.Errorf("skill: build tools: %w", err)
	}
	return SkillReaders{Tools: tools, Selection: selection, Summaries: summaries}, nil
}
