package terminal

import (
	"context"
	"errors"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/extensions/highlight"
	"github.com/Tangerg/oolong/extensions/latex"
	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

type userMessageBlock struct {
	kit.Stack
	speaker, source string
}

var (
	_ grid.Drawable  = (*userMessageBlock)(nil)
	_ text.Projector = (*userMessageBlock)(nil)
)

const (
	selfSpeaker      = "you"
	assistantSpeaker = "flame"
	reasoningSpeaker = "thinking"
)

func newUserMessageBlock(theme kit.Theme, glyphs kit.Glyphs, speaker, body string) *userMessageBlock {
	style := theme.Muted
	if speaker == selfSpeaker {
		style = theme.Accent
	}
	return &userMessageBlock{
		Stack: kit.Stack{
			kit.Label{Text: speaker, Style: style},
			kit.Indent{Body: kit.NewParagraph(body, theme.Text), Left: 2, Rule: glyphs.Vertical, RuleStyle: style},
			kit.Gap(1),
		},
		speaker: speaker, source: body,
	}
}

type markdownBlock struct {
	glyphs     kit.Glyphs
	theme      kit.Theme
	speaker    string
	details    entryDisclosure
	doc        *markdown.Snapshot
	source     string
	render     markdown.IncrementalRenderer
	diagnostic error
}

func newMarkdownBlock(theme kit.Theme, glyphs kit.Glyphs, look markdown.Look, speaker string, kind conversation.BlockKind) *markdownBlock {
	details := disclosureFixed
	if kind == conversation.BlockReasoning {
		details = disclosureExpanded
		look.Text, look.Strong = theme.Muted, theme.Subtle
	}
	return &markdownBlock{theme: theme, glyphs: glyphs, speaker: speaker, render: look.Incremental(), details: details}
}

func (m *markdownBlock) setSource(ctx context.Context, source string) {
	if m.doc != nil && source == m.source {
		return
	}
	m.source = source
	m.doc, m.diagnostic = m.render(ctx, source, m.doc)
}

func (m *markdownBlock) heading() text.Line {
	if m.details == disclosureCollapsed {
		return text.Of(m.glyphs.Collapsed+" "+m.speaker+" · collapsed", m.theme.Subtle)
	}
	if m.details == disclosureExpanded {
		return text.Of(m.glyphs.Expanded+" "+m.speaker, m.theme.Muted)
	}
	return text.Of(m.speaker, m.theme.Heading)
}

func (m *markdownBlock) report(err error) {
	m.diagnostic = errors.Join(m.diagnostic, err)
}

func (m *markdownBlock) view() kit.Stack {
	heading := kit.Split{Start: m.heading()}
	if m.details == disclosureCollapsed {
		return kit.Stack{heading}
	}
	var blocks kit.Stack
	if m.doc != nil {
		blocks = append(blocks, m.doc)
	}
	if m.diagnostic != nil {
		var lines []text.Line
		for line := range strings.SplitSeq(m.diagnostic.Error(), "\n") {
			lines = append(lines, text.Of(line, m.theme.Danger))
		}
		blocks = append(blocks, text.NewBlock(text.BlockConfig{Lines: lines, Wrap: true}))
	}
	return kit.Stack{heading, kit.Indent{Body: blocks, Left: 2}, kit.Gap(1)}
}

func (m *markdownBlock) HeightForWidth(width int) int { return m.view().HeightForWidth(width) }
func (m *markdownBlock) Draw(view grid.View)          { m.view().Draw(view) }
func (m *markdownBlock) Rows(width int) []text.Row    { return m.view().Rows(width) }

func markdownLook(theme kit.Theme, locale string, syntax highlight.Renderer) markdown.Look {
	look := markdown.Look{
		Text: theme.Text, Headings: []grid.Style{theme.Heading, theme.Strong},
		Strong: theme.Strong, Emphasis: grid.Style{Attr: grid.Italic},
		Struck: theme.Muted, Code: theme.Info, Block: theme.Sunken,
		Link: theme.Accent, Quote: theme.Muted, Rail: theme.Subtle,
		Marker: theme.Accent, Rule: theme.Divider,
		Glyphs: markdown.GlyphsFor(locale),
	}
	look.RenderCode = markdownFences(syntax)
	look.RenderMath = func(_ context.Context, source string, _ grid.Drawable) (grid.Drawable, error) {
		formula := latex.Render(source, latex.Look{Text: theme.Text, Rule: theme.Subtle, Error: theme.Danger, Glyphs: latex.GlyphsFor(locale)})
		return formula, formula.Err()
	}
	return look
}

func presentError(theme kit.Theme, message string) grid.Drawable {
	danger := theme
	danger.Text = theme.Danger
	return &kit.Entry{Theme: danger, Label: "runtime", Body: kit.NewParagraph(message, danger.Text)}
}
