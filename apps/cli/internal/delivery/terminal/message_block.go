package terminal

import (
	"context"
	"errors"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/extensions/highlight"
	"github.com/Tangerg/oolong/extensions/latex"
	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

type userMessageBlock struct {
	speaker, prompt, source string
	full, preview           kit.Stack
	details                 entryDisclosure
	accent                  grid.Style
	surface                 grid.Style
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

func newUserMessageBlock(theme kit.Theme, glyphs kit.Glyphs, speaker string, block conversation.Block) *userMessageBlock {
	m := &userMessageBlock{speaker: speaker, prompt: block.UserPrompt, source: block.Text, accent: theme.Accent, surface: theme.Sunken}
	if len(block.Attachments) > 0 {
		files := make([]string, 0, len(block.Attachments))
		for _, item := range block.Attachments {
			files = append(files, "@"+item.Name+format.Separator+item.MimeType)
		}
		if m.source != "" {
			m.source += "\n\n"
		}
		m.source += strings.Join(files, "\n")
	}
	paragraph := kit.NewParagraph(m.source, theme.Text)
	if speaker != selfSpeaker {
		m.full = kit.Stack{
			kit.Label{Text: speaker, Style: theme.Muted},
			kit.Indent{Body: paragraph, Left: 2, Rule: glyphs.Vertical, RuleStyle: theme.Muted},
			kit.Gap(1),
		}
		return m
	}
	paragraph.Indent = text.Width(speaker) + 2
	m.full = kit.Stack{paragraph, kit.Gap(1)}
	const previewRows = 3
	if lines := strings.Count(block.Text, "\n") + 1; lines > composerMaxRows {
		m.details = disclosureCollapsed
		head := strings.SplitN(block.Text, "\n", previewRows+1)[:previewRows]
		short := kit.NewParagraph(strings.Join(head, "\n"), theme.Text)
		short.MaxRows, short.Indent, short.Ellipsis = previewRows, paragraph.Indent, glyphs.Ellipsis
		label := glyphs.Collapsed + " " + countedNoun(lines, "line")
		if len(block.Attachments) != 0 {
			label += " · " + countedNoun(len(block.Attachments), attachmentNoun)
		}
		m.preview = kit.Stack{short, kit.Indent{Body: kit.Label{Text: label, Style: theme.Muted}, Left: paragraph.Indent}, kit.Gap(1)}
	}
	return m
}

func (m *userMessageBlock) view() kit.Stack {
	if m.details == disclosureCollapsed {
		return m.preview
	}
	return m.full
}

func (m *userMessageBlock) HeightForWidth(width int) int { return m.view().HeightForWidth(width) }
func (m *userMessageBlock) Rows(width int) []text.Row    { return m.view().Rows(width) }

func (m *userMessageBlock) Draw(view grid.View) {
	if m.speaker == selfSpeaker {
		w, h := view.Size()
		view.Fill(grid.Area(0, 0, w, h-1), m.surface)
		view.Text(0, 0, m.speaker, m.accent)
	}
	m.view().Draw(view)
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
		details = disclosureCollapsed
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
		label := m.glyphs.Collapsed + " " + m.speaker + " · collapsed"
		if m.source != "" {
			label += " · " + countedNoun(strings.Count(m.source, "\n")+1, "line")
		}
		return text.Of(label, m.theme.Muted)
	}
	if m.details != disclosureFixed {
		return text.Of(m.glyphs.Expanded+" "+m.speaker, m.theme.Muted)
	}
	return append(text.Of(m.glyphs.Taken+" ", m.theme.Accent), text.Of(m.speaker, m.theme.Heading)...)
}

func (m *markdownBlock) report(err error) {
	m.diagnostic = errors.Join(m.diagnostic, err)
}

func (m *markdownBlock) view() kit.Stack {
	heading := kit.Split{Start: m.heading()}
	if m.details == disclosureCollapsed {
		return kit.Stack{heading}
	}
	return kit.Stack{heading, kit.Indent{Body: m.body(), Left: 2}, kit.Gap(1)}
}

func (m *markdownBlock) body() kit.Stack {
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
	return blocks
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
