package terminal

import (
	"context"
	"errors"
	"fmt"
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
	streaming  bool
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
	mark := m.glyphs.Taken
	if m.streaming {
		mark = m.glyphs.Marker
	}
	return append(text.Of(mark+" ", m.theme.Accent), text.Of(m.speaker, m.theme.Heading)...)
}

func (m *markdownBlock) report(err error) {
	m.diagnostic = errors.Join(m.diagnostic, err)
}

const reasoningPreviewRows = 5

func (m *markdownBlock) insetBody() kit.Indent {
	body := kit.Indent{Body: m.body(), Left: 2}
	if m.details != disclosureFixed {
		body.Rule, body.RuleStyle = m.glyphs.Vertical, m.theme.Divider
	}
	return body
}

func (m *markdownBlock) previewRows(width int) int {
	if m.details == disclosureStreaming {
		if rows := m.insetBody().HeightForWidth(width); rows > reasoningPreviewRows {
			return rows
		}
	}
	return 0
}

func (m *markdownBlock) view(width int) kit.Stack {
	heading := kit.Split{Start: m.heading(), Ellipsis: m.glyphs.Ellipsis}
	if m.details == disclosureCollapsed {
		return kit.Stack{heading}
	}
	if rows := m.previewRows(width); rows > 0 {
		label := fmt.Sprintf("%s %s · latest %d/%d rows", m.glyphs.Collapsed, m.speaker, reasoningPreviewRows, rows)
		heading.Start = text.Of(label, m.theme.Muted)
		return kit.Stack{heading, reasoningTail{body: m.insetBody(), rows: rows}, kit.Gap(1)}
	}
	return kit.Stack{heading, m.insetBody(), kit.Gap(1)}
}

// Clip the rendered Markdown, not its source. A soft wrap at the top of the
// preview must not join selected text to the heading.
type reasoningTail struct {
	body kit.Indent
	rows int
}

func (r reasoningTail) HeightForWidth(int) int { return reasoningPreviewRows }

func (r reasoningTail) Draw(view grid.View) {
	width, _ := view.Size()
	r.body.Draw(view.Sub(grid.Area(0, reasoningPreviewRows-r.rows, width, r.rows)))
}

func (r reasoningTail) Rows(width int) []text.Row {
	rows := r.body.Rows(width)
	tail := rows[max(0, len(rows)-reasoningPreviewRows):]
	if len(tail) > 0 {
		tail[0].Joined, tail[0].Gap = false, ""
	}
	return tail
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

func (m *markdownBlock) HeightForWidth(width int) int { return m.view(width).HeightForWidth(width) }
func (m *markdownBlock) Draw(view grid.View) {
	width, _ := view.Size()
	m.view(width).Draw(view)
}
func (m *markdownBlock) Rows(width int) []text.Row { return m.view(width).Rows(width) }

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
