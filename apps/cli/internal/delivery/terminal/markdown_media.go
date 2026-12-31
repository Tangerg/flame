package terminal

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/oolong/extensions/mermaid"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/kit"
)

type transcriptMedia struct {
	runtime      *program.Runtime
	diagramTheme string
	releaseErr   error
}

func (m *transcriptMedia) prepareMermaid(ctx context.Context, source string) ([]byte, error) {
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	diagram, err := mermaid.Parse(source, mermaid.Config{Theme: m.diagramTheme})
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

func (m *transcriptMedia) release(images *program.ImageSet) {
	if images == nil {
		return
	}
	if err := images.Close(); err != nil {
		m.releaseErr = errors.Join(m.releaseErr, fmt.Errorf("release transcript content: %w", err))
	}
}

// diagrams replaces the source of diagrams with pictures where the terminal can
// show any.
func (m *transcriptMedia) diagrams(block *markdownBlock, changed func()) (*program.ImageSet, error) {
	sources := block.Diagrams()
	cell, available := m.runtime.Images().LiveCell()
	if len(sources) == 0 || !available {
		return nil, nil
	}
	return m.runtime.PrepareImages(program.ImageBatch{
		Keys: sources, PNG: m.prepareMermaid,
		Ready: func(images []program.PreparedImage, err error) {
			pictures := make([]grid.Drawable, len(images))
			for i, result := range images {
				if result.Err != nil {
					block.Report(fmt.Errorf("mermaid: %w", result.Err))
					continue
				}
				pictures[i] = kit.Image{Of: result.Resource, Placement: result.Placement, Cell: cell, Alt: "Mermaid diagram", Theme: block.theme}
			}
			if err == nil {
				err = block.ShowDiagrams(pictures)
			}
			if err != nil {
				block.Report(err)
			}
			changed()
		},
	})
}
