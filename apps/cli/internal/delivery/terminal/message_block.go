package terminal

import (
	"context"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/extensions/highlight"
	"github.com/Tangerg/oolong/extensions/latex"
	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const userMessageInset = 1

type userMessageBlock struct {
	box     kit.Box
	message *kit.Entry
	source  string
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

func newUserMessageBlock(theme kit.Theme, speaker, body string) *userMessageBlock {
	message := &kit.Entry{Theme: theme, Label: speaker, Body: kit.NewParagraph(body, theme.Text)}
	if speaker == selfSpeaker {
		message.LabelStyle = theme.Accent
	}
	return &userMessageBlock{
		box: kit.Box{
			Theme:   theme,
			Padding: layout.Symmetric(0, userMessageInset),
		},
		message: message, source: body,
	}
}

func (u *userMessageBlock) view(width int) kit.Framed {
	box := u.box
	if width <= box.Overhead().X {
		box.Padding = layout.Inset{}
	}
	return kit.Framed{Box: box, Body: u.message}
}

func (u *userMessageBlock) HeightForWidth(width int) int { return u.view(width).HeightForWidth(width) }
func (u *userMessageBlock) Draw(view grid.View) {
	width, _ := view.Size()
	u.view(width).Draw(view)
}
func (u *userMessageBlock) Rows(width int) []text.Row { return u.view(width).Rows(width) }

type markdownBlock struct {
	theme      kit.Theme
	speaker    string
	details    entryDisclosure
	doc        *markdown.Snapshot
	source     string
	render     content.Renderer
	diagnostic kit.Stack
}

func newMarkdownBlock(theme kit.Theme, look markdown.Look, speaker string, kind conversation.BlockKind) *markdownBlock {
	details := disclosureFixed
	if kind == conversation.BlockReasoning {
		details = disclosureExpanded
		look.Text, look.Strong = theme.Muted, theme.Subtle
	}
	return &markdownBlock{theme: theme, speaker: speaker, render: look.Renderer(), details: details}
}

func (m *markdownBlock) setSource(ctx context.Context, source string) {
	if m.doc != nil && source == m.source {
		return
	}
	m.source = source
	var earlier grid.Drawable
	if m.doc != nil {
		earlier = m.doc
	}
	body, err := m.render(ctx, source, earlier)
	m.doc = nil
	if body != nil {
		snapshot, ok := body.(*markdown.Snapshot)
		if !ok {
			panic("terminal: markdown renderer returned a foreign body")
		}
		m.doc = snapshot
	}
	m.diagnostic = nil
	if err != nil {
		m.report(err)
	}
}

func (m *markdownBlock) heading() text.Line {
	if m.details == disclosureCollapsed {
		return text.Of(m.speaker+" · collapsed", m.theme.Subtle)
	}
	if m.details == disclosureExpanded {
		return text.Of(m.speaker, m.theme.Muted)
	}
	return text.Of(m.speaker, m.theme.Strong)
}

func (m *markdownBlock) report(err error) {
	var lines []text.Line
	for line := range strings.SplitSeq(err.Error(), "\n") {
		lines = append(lines, text.Of(line, m.theme.Danger))
	}
	m.diagnostic = append(m.diagnostic, text.NewBlock(text.BlockConfig{Lines: lines, Wrap: true}))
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
		blocks = append(blocks, m.diagnostic)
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
