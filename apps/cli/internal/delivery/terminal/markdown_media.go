package terminal

import (
	"bytes"
	"context"
	"errors"
	"strings"

	"github.com/Tangerg/oolong/extensions/highlight"
	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/extensions/mermaid"
	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/text"
)

type diagramPreparation func(context.Context, string) ([]byte, error)

func prepareMermaid(theme string) diagramPreparation {
	return func(ctx context.Context, source string) ([]byte, error) {
		if err := context.Cause(ctx); err != nil {
			return nil, err
		}
		diagram, err := mermaid.Parse(source, mermaid.Config{Theme: theme})
		if err != nil {
			return nil, err
		}
		if err := context.Cause(ctx); err != nil {
			return nil, err
		}
		var output bytes.Buffer
		if err := diagram.WritePNG(&output); err != nil {
			return nil, err
		}
		return output.Bytes(), nil
	}
}

type markdownMedia struct {
	runtime *program.Runtime
	images  *terminalImagePresenter
	syntax  highlight.Renderer
	prepare diagramPreparation
}

func (a *app) configureMarkdown(transcript *transcriptView) {
	transcript.media = &markdownMedia{
		runtime: a.loop,
		images:  transcript.images, syntax: a.syntax, prepare: a.prepareDiagram,
	}
	transcript.onRenderError = func(err error) { a.message(err.Error()) }
}

func markdownFences(syntax highlight.Renderer, diagram func(string) (grid.Drawable, error)) func(context.Context, string, string) (grid.Drawable, error) {
	return func(_ context.Context, info, source string) (grid.Drawable, error) {
		language := strings.Fields(info)
		if len(language) > 0 && language[0] == "mermaid" && diagram != nil {
			return diagram(source)
		}
		return text.NewBlock(text.BlockConfig{Lines: syntax.Lines(info, source), Wrap: true}), nil
	}
}

type preparedDiagram struct {
	image *terminalImageBlock
	err   error
}

// Each fence owns its placement. The message keeps the shared upload alive.
type diagramPlacement struct {
	image *terminalImageBlock
	id    uint32
}

func (p diagramPlacement) HeightForWidth(width int) int { return p.image.HeightForWidth(width) }

func (p diagramPlacement) Draw(view grid.View) {
	image := p.image.view()
	image.Placement = p.id
	image.Draw(view)
}

func (m *markdownMedia) start(block *markdownBlock, changed func()) bool {
	sources := m.renderPlaceholders(block)
	if len(sources) == 0 {
		return false
	}
	cancel, err := m.startTask(program.Work[map[string]preparedDiagram]{
		Run: func(ctx context.Context) (map[string]preparedDiagram, error) {
			return m.prepareDiagrams(ctx, block, sources)
		},
		Apply: func(prepared map[string]preparedDiagram, err error) {
			block.cancel = nil
			if err != nil {
				block.setSnapshot(nil, err)
			} else {
				m.presentDiagrams(block, prepared)
			}
			changed()
		},
		Discard: func(prepared map[string]preparedDiagram, _ error) error {
			var err error
			for _, result := range prepared {
				if result.image != nil {
					err = errors.Join(err, result.image.Close())
				}
			}
			return err
		},
	})
	if err != nil {
		blocks, renderErr := markdown.Render(context.Background(), block.source, block.look)
		block.setSnapshot(blocks, errors.Join(renderErr, err))
		return false
	}
	block.cancel = cancel
	return true
}

// An entry's cancellation revokes delivery before it can be removed or replaced.
func (m *markdownMedia) startTask[T any](work program.Work[T]) (func(), error) {
	scope, err := m.runtime.NewScope(program.ScopeConfig{})
	if err != nil {
		return nil, err
	}
	apply := work.Apply
	work.Apply = func(value T, err error) { defer scope.Close(); apply(value, err) }
	if _, err := scope.Start(work); err != nil {
		scope.Close()
		return nil, err
	}
	return scope.Close, nil
}

func (m *markdownMedia) renderPlaceholders(block *markdownBlock) []string {
	var sources []string
	seen := make(map[string]bool)
	if m.images == nil {
		return nil
	}
	cell, known := m.images.transport.CellSize()
	available := m.images.transport.Graphics().Supports(graphics.Live) && known && cell.X > 0 && cell.Y > 0
	look := block.look
	look.RenderCode = markdownFences(m.syntax, func(source string) (grid.Drawable, error) {
		if !available {
			return nil, errors.New("mermaid: inline diagrams require a Kitty graphics terminal with cell dimensions; source is shown")
		}
		if !seen[source] {
			seen[source] = true
			sources = append(sources, source)
		}
		lines := []text.Line{text.Of("Preparing Mermaid…", block.theme.Muted)}
		for line := range strings.SplitSeq(source, "\n") {
			lines = append(lines, text.Of(line, block.theme.Text))
		}
		return text.NewBlock(text.BlockConfig{Lines: lines, Wrap: true}), nil
	})
	block.setSnapshot(markdown.Render(context.Background(), block.source, look))
	return sources
}

func (m *markdownMedia) prepareDiagrams(ctx context.Context, block *markdownBlock, sources []string) (map[string]preparedDiagram, error) {
	prepared := make(map[string]preparedDiagram, len(sources))
	for _, source := range sources {
		if err := context.Cause(ctx); err != nil {
			return prepared, err
		}
		data, err := m.prepare(ctx, source)
		var image *terminalImageBlock
		if err == nil {
			image, err = m.images.transmit(ctx, block.theme, data, "Mermaid diagram")
		}
		prepared[source] = preparedDiagram{image: image, err: err}
	}
	return prepared, nil
}

func (m *markdownMedia) presentDiagrams(block *markdownBlock, prepared map[string]preparedDiagram) {
	for _, result := range prepared {
		if result.image != nil {
			block.images = append(block.images, result.image)
		}
	}
	look := block.look
	var placement uint32
	look.RenderCode = markdownFences(m.syntax, func(source string) (grid.Drawable, error) {
		result := prepared[source]
		if result.err != nil {
			return nil, result.err
		}
		placement++
		return diagramPlacement{image: result.image, id: placement}, nil
	})
	block.setSnapshot(markdown.Render(context.Background(), block.source, look))
}
