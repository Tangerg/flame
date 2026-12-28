package terminal

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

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

// Use the same source columns with a background or a quotation rail.
const codeInset = 2

func markdownFences(appearance terminalAppearance) func(context.Context, string, string) (grid.Drawable, error) {
	theme, ground := appearance.theme, appearance.code
	frame := kit.Box{Theme: kit.Theme{Surface: ground}, Frame: kit.Frame{
		Border: kit.NoBorder, Padding: layout.Inset{Left: codeInset},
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
		block := &fencedCode{lines: lines}
		if ground.BG.Default() {
			return kit.Indent{Body: block, Left: codeInset, Rule: theme.Glyphs.Vertical, RuleStyle: theme.Divider}, nil
		}
		return kit.Framed{Box: frame, Body: block}, nil
	}
}

// A Markdown snapshot can be measured while another view draws it.
// Published rows stay immutable, even when the two widths differ.
type fencedCode struct {
	lines []text.Line
	mu    sync.Mutex
	width int
	rows  []text.Row
}

func (c *fencedCode) layout(width int) []text.Row {
	if width <= 0 {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.width == width {
		return c.rows
	}
	rows := make([]text.Row, 0, len(c.lines))
	for i, line := range c.lines {
		wrapped := line.Wrap(width)
		// Word wrapping can leave the indentation on a row of its own.
		// A quote starting at the first visible token would then lose it.
		if len(wrapped) > 1 && strings.TrimSpace(wrapped[0].Line.String()) == "" {
			block := text.NewLayout(text.LayoutConfig{
				Lines: []text.Line{line.ExpandTabs()}, Width: width, Wrap: text.WrapGraphemes,
			})
			for _, part := range block.Rows() {
				rows = append(rows, text.Row{SourceLine: i + 1, Content: part.Content, Joined: part.Joined})
			}
			continue
		}
		for _, part := range wrapped {
			rows = append(rows, text.Row{SourceLine: i + 1, Content: part.Line, Joined: part.Joined, Gap: part.Gap})
		}
	}
	c.width, c.rows = width, rows
	return rows
}

func (c *fencedCode) HeightForWidth(width int) int { return len(c.layout(width)) }
func (c *fencedCode) Rows(width int) []text.Row    { return text.CloneRows(c.layout(width)) }

func (c *fencedCode) Draw(view grid.View) {
	width, _ := view.Size()
	drawRows(view, c.layout(width))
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
