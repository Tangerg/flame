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

func (u *userMessageBlock) HeightForWidth(width int) int {
	innerWidth, _ := u.geometry(width)
	return u.message.HeightForWidth(innerWidth)
}

func (u *userMessageBlock) Draw(view grid.View) {
	width, _ := view.Size()
	if _, inset := u.geometry(width); inset == 0 {
		u.message.Draw(view)
		return
	}
	u.message.Draw(u.box.Draw(view))
}

func (u *userMessageBlock) Rows(width int) []text.Row {
	innerWidth, inset := u.geometry(width)
	rows := u.message.Rows(innerWidth)
	for index := range rows {
		rows[index].Offset += inset
	}
	return rows
}

func (u *userMessageBlock) geometry(width int) (innerWidth, inset int) {
	overhead := u.box.Overhead().X
	if width <= overhead {
		return max(width, 1), 0
	}
	return width - overhead, userMessageInset
}

type markdownBlock struct {
	theme      kit.Theme
	speaker    string
	reasoning  bool
	collapsed  bool
	doc        *markdown.Snapshot
	source     string
	look       markdown.Look
	diagnostic *text.Block
	cancel     func()
	images     []*terminalImageBlock
}

func newMarkdownBlock(theme kit.Theme, look markdown.Look, speaker string, kind conversation.BlockKind) *markdownBlock {
	reasoning := kind == conversation.BlockReasoning
	if reasoning {
		look.Text, look.Strong = theme.Muted, theme.Subtle
	}
	return &markdownBlock{theme: theme, speaker: speaker, look: look, reasoning: reasoning}
}

func (m *markdownBlock) setSource(ctx context.Context, source string) {
	m.source = source
	m.setSnapshot(markdown.Render(ctx, source, m.look))
}

func (m *markdownBlock) Expandable() bool          { return m.reasoning }
func (m *markdownBlock) Expanded() bool            { return m.reasoning && !m.collapsed }
func (m *markdownBlock) SetExpanded(expanded bool) { m.collapsed = m.reasoning && !expanded }

func (m *markdownBlock) heading() text.Line {
	if m.collapsed {
		return text.Of(m.speaker+" · collapsed", m.theme.Subtle)
	}
	if m.reasoning {
		return text.Of(m.speaker, m.theme.Muted)
	}
	return text.Of(m.speaker, m.theme.Strong)
}

func (m *markdownBlock) setSnapshot(snapshot *markdown.Snapshot, err error) {
	m.doc = snapshot
	m.diagnostic = nil
	if err != nil {
		var lines []text.Line
		for line := range strings.SplitSeq(err.Error(), "\n") {
			lines = append(lines, text.Of(line, m.theme.Danger))
		}
		m.diagnostic = text.NewBlock(text.BlockConfig{Lines: lines, Wrap: true})
	}
}

func (m *markdownBlock) Close() error {
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	m.doc = nil
	var err error
	for _, image := range m.images {
		err = errors.Join(err, image.Close())
	}
	m.images = nil
	return err
}

func (m *markdownBlock) HeightForWidth(width int) int {
	if m.collapsed {
		return 1
	}
	innerWidth := max(width-2, 1)
	rows := layout.Sum(1, m.doc.HeightForWidth(innerWidth), 1)
	if m.diagnostic != nil {
		rows = layout.Sum(rows, m.diagnostic.HeightForWidth(innerWidth))
	}
	return rows
}

func (m *markdownBlock) Draw(view grid.View) {
	width, height := view.Size()
	if width <= 0 || height <= 0 {
		return
	}
	m.heading().Draw(view, 0, 0)
	if m.collapsed {
		return
	}
	m.doc.Draw(view.Sub(grid.Area(2, 1, max(width-2, 0), max(height-2, 0))))
	if m.diagnostic != nil {
		y := 1 + m.doc.HeightForWidth(max(width-2, 1))
		m.diagnostic.Draw(view.Sub(grid.Area(2, y, max(width-2, 0), max(height-y-1, 0))))
	}
}

func (m *markdownBlock) Rows(width int) []text.Row {
	rows := []text.Row{{Content: m.heading()}}
	if m.collapsed {
		return rows
	}
	body := m.doc.Rows(max(width-2, 1))
	if m.diagnostic != nil {
		body = append(body, m.diagnostic.Rows(max(width-2, 1))...)
	}
	for _, row := range body {
		row.Offset += 2
		rows = append(rows, row)
	}
	return append(rows, text.Row{})
}

func markdownLook(theme kit.Theme, locale string, syntax highlight.Renderer) markdown.Look {
	look := markdown.Look{
		Text: theme.Text, Headings: []grid.Style{theme.Heading, theme.Strong},
		Strong: theme.Strong, Emphasis: grid.Style{Attr: grid.Italic},
		Struck: theme.Muted, Code: theme.Info, Block: theme.Sunken,
		Link: theme.Accent, Quote: theme.Muted, Rail: theme.Subtle,
		Marker: theme.Accent, Rule: theme.Divider,
		Glyphs: markdown.GlyphsFor(locale),
	}
	look.RenderCode = markdownFences(syntax, nil)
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
