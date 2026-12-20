package main

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	frame "github.com/Tangerg/frame/sdk/go"
)

const (
	compactionContribution = "continuity-compaction"
	markdownContribution   = "markdown-export"
	titleContribution      = "session-title"
)

func run(ctx context.Context, _ string) error {
	markdown, markdownErr := plugin.SessionMarkdownContract()
	title, titleErr := plugin.SessionTitleContract()
	compaction, compactionErr := plugin.CompactionContract()
	render, renderErr := plugin.RenderSessionMarkdownMethod()
	titleMethod, titleMethodErr := plugin.SessionTitleMethod()
	instructions, instructionsErr := plugin.CompactionInstructionsImplementation(compactionInstructions)
	if err := errors.Join(markdownErr, titleErr, compactionErr, renderErr, titleMethodErr, instructionsErr); err != nil {
		return err
	}
	return backend.Serve(ctx, backend.Unit{
		Name: "trajectory",
		Contributions: map[string]*plugincontract.Capability{
			compactionContribution: compaction, markdownContribution: markdown, titleContribution: title,
		},
		Prepare: func(_ context.Context, setup backend.Setup) (backend.Prepared, error) {
			if !setup.Host.Valid() {
				return backend.Prepared{}, errors.New("trajectory: the Runtime host is required")
			}
			rendering, err := render.ImplementQuery(func(ctx context.Context, id plugin.DocumentIdentity, send frame.Send[string]) (plugin.DocumentIdentity, error) {
				return renderMarkdown(ctx, setup.Host, id, send)
			})
			if err != nil {
				return backend.Prepared{}, err
			}
			titling, err := titleMethod.ImplementQuery(func(ctx context.Context, opening string) (string, error) {
				return generateTitle(ctx, setup.Host, opening)
			})
			if err != nil {
				return backend.Prepared{}, err
			}
			return backend.Prepared{Contributions: map[string][]frame.Implementation{
				compactionContribution: {instructions}, markdownContribution: {rendering}, titleContribution: {titling},
			}}, nil
		},
	})
}

func main() { backend.Main("trajectory", run) }
