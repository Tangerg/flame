package terminal

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/oolong/extensions/mermaid"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/text"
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

type diagramSource struct {
	*text.Block
	source string
}

// codeInset keeps source off the edges of its ground.
const codeInset = 2

func markdownFences(appearance terminalAppearance) func(context.Context, string, string) (grid.Drawable, error) {
	theme, ground := appearance.theme, appearance.code
	frame := kit.Box{Theme: kit.Theme{Surface: ground}, Frame: kit.Frame{
		Border: kit.NoBorder, Padding: layout.Inset{Left: codeInset, Right: codeInset},
	}}
	return func(_ context.Context, info, source string) (grid.Drawable, error) {
		lines := appearance.syntax.Lines(info, source)
		if info == "mermaid" {
			return &diagramSource{Block: text.NewBlock(text.BlockConfig{Lines: lines, Wrap: true}), source: source}, nil
		}
		for _, line := range lines {
			for i := range line {
				line[i].Style = ground.Merge(line[i].Style)
			}
		}
		block := text.NewBlock(text.BlockConfig{Lines: lines, Wrap: true})
		if ground.BG.Default() {
			return kit.Indent{Body: block, Left: codeInset, Rule: theme.Glyphs.Vertical, RuleStyle: theme.Divider}, nil
		}
		return kit.Framed{Box: frame, Body: block}, nil
	}
}

func (m *transcriptMedia) diagrams(block *markdownBlock, changed func()) (*program.ImageSet, error) {
	parts := block.doc.Embedded()
	var sources []string
	var slots []int
	for index, part := range parts {
		if diagram, ok := part.(*diagramSource); ok {
			sources = append(sources, diagram.source)
			slots = append(slots, index)
		}
	}
	if len(sources) == 0 {
		return nil, nil
	}
	cell, available := m.runtime.Images().LiveCell()
	if !available {
		return nil, errors.New("mermaid: inline diagrams require a graphics terminal with cell dimensions")
	}
	return m.runtime.PrepareImages(program.ImageBatch{
		Keys: sources, PNG: m.prepareMermaid,
		Ready: func(images []program.PreparedImage, err error) {
			if err != nil {
				block.report(err)
				changed()
				return
			}
			for i, result := range images {
				if result.Err != nil {
					block.report(fmt.Errorf("mermaid: %w", result.Err))
					continue
				}
				parts[slots[i]] = kit.Image{Of: result.Resource, Placement: result.Placement, Cell: cell, Alt: "Mermaid diagram", Theme: block.theme}
			}
			next, err := block.doc.WithEmbedded(parts)
			if err != nil {
				block.report(err)
			} else {
				block.setDocument(next)
			}
			changed()
		},
	})
}
