package main

import (
	"context"
	"errors"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

const (
	compactionContribution = "continuity-compaction"
	markdownContribution   = "markdown-export"
	titleContribution      = "session-title"
)

func newUnit(_ string) (backend.Unit, error) {
	markdown, markdownErr := pluginsdk.SessionMarkdownContract()
	title, titleErr := pluginsdk.SessionTitleContract()
	compaction, compactionErr := pluginsdk.CompactionContract()
	render, renderErr := pluginsdk.RenderSessionMarkdownMethod()
	titleMethod, titleMethodErr := pluginsdk.SessionTitleMethod()
	instructions, instructionsErr := pluginsdk.CompactionInstructionsImplementation(compactionInstructions)
	if err := errors.Join(markdownErr, titleErr, compactionErr, renderErr, titleMethodErr, instructionsErr); err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{
			compactionContribution: compaction, markdownContribution: markdown, titleContribution: title,
		},
		Prepare: func(_ context.Context, setup backend.Setup) (backend.Prepared, error) {
			if !setup.Host.Valid() {
				return backend.Prepared{}, errors.New("trajectory: the Runtime host is required")
			}
			rendering, err := render.ImplementQuery(func(ctx context.Context, id pluginsdk.DocumentIdentity, send frame.Send[string]) (pluginsdk.DocumentIdentity, error) {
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
	}, nil
}

func main() { backend.Main(newUnit) }
