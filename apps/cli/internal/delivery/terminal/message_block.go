package terminal

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
	"github.com/dustin/go-humanize"
)

type userMessageBlock struct {
	theme                   kit.Theme
	speaker, prompt, source string
	// name stands for the prompt in lists and in the header.
	name         string
	marker       text.Line
	words, files kit.Stack
	// brief is the text without blank lines.
	brief   *reading.Paragraph
	details entryDisclosure
	// margin is the empty part of the surface above and below the prompt.
	margin int
	at     time.Time
}

var (
	_ grid.Drawable  = (*userMessageBlock)(nil)
	_ text.Projector = (*userMessageBlock)(nil)
)

const (
	selfSpeaker      = "You"
	assistantSpeaker = "Flame"
	// instructionSpeaker heads what a subagent was asked to do.
	instructionSpeaker = "Instructions"
)

func promptSource(block conversation.Block) string {
	if len(block.Attachments) == 0 {
		return block.Text
	}
	files := make([]string, 0, len(block.Attachments))
	for _, item := range block.Attachments {
		files = append(files, "@"+item.Name+format.Separator+item.MIMEType)
	}
	source := strings.Join(files, "\n")
	if block.Text != "" {
		source = block.Text + "\n\n" + source
	}
	return source
}

// promptName leaves out the files unless there is nothing else.
func promptName(block conversation.Block) string {
	return cmp.Or(block.UserPrompt, promptSource(block))
}

func newUserMessageBlock(theme kit.Theme, speaker string, block conversation.Block) *userMessageBlock {
	m := &userMessageBlock{speaker: speaker, prompt: block.UserPrompt, source: promptSource(block), name: promptName(block), at: block.CreatedAt}
	if speaker != selfSpeaker {
		m.words = kit.Stack{
			kit.Label{Text: speaker, Style: theme.Muted},
			kit.Indent{Body: kit.NewParagraph(m.source, theme.Text), Left: 2, Rule: theme.Glyphs.Vertical, RuleStyle: theme.Muted},
		}
		return m
	}
	m.dress(theme)
	if block.Text != "" || len(block.Attachments) == 0 {
		whole := m.promptText(block.Text)
		m.words = kit.Stack{whole}
		m.brief = whole
		if brief := strings.Join(filledLines(block.Text), "\n"); brief != block.Text {
			m.brief = m.promptText(brief)
		}
	}
	if len(block.Attachments) != 0 {
		m.files = kit.Stack{m.paragraph(promptFiles(block), m.theme.Muted)}
	}
	return m
}

// A recorded attachment can have just its basename. Keep the order and
// distinguish repeated names without retaining the local directory.
func promptFiles(block conversation.Block) string {
	names := make([]string, len(block.Attachments))
	distinct := make(map[string]struct{})
	for i, file := range block.Attachments {
		names[i] = "@" + attachmentLabel(file.Name)
		distinct[names[i]] = struct{}{}
	}
	if len(distinct) == len(names) {
		return strings.Join(names, "  ")
	}
	for i, name := range names {
		names[i] = fmt.Sprintf("%d. %s · %s", i+1, name, humanize.IBytes(uint64(block.Attachments[i].Size)))
	}
	return strings.Join(names, "\n")
}

// promptFoldRows is what a folded prompt keeps of its start and of its end.
const promptFoldRows = 2

// newPromptExcerpt names the prompt that a preview belongs to by how it starts
// and, below other lines, how the last one does.
func newPromptExcerpt(theme kit.Theme, name string) *userMessageBlock {
	m := &userMessageBlock{speaker: selfSpeaker}
	m.dress(theme)
	lines := filledLines(name)
	last := len(lines) - 1
	if last < 1 {
		whole := m.paragraph(strings.Join(lines, ""), m.theme.Text)
		whole.MaxRows, m.words = 2, kit.Stack{whole}
		return m
	}
	start, end := m.paragraph(strings.Join(lines[:min(last, 2)], "\n"), m.theme.Text), m.paragraph(lines[last], m.theme.Text)
	start.MaxRows, end.MaxRows, m.words = 1, 1, kit.Stack{start, end}
	return m
}

func filledLines(source string) []string {
	return slices.DeleteFunc(slices.Collect(text.LogicalLines(source)), func(line string) bool {
		return strings.TrimSpace(line) == ""
	})
}

// dress gives the prompt the composer's marker. Its text starts on the same
// column as replies and tools.
func (m *userMessageBlock) dress(theme kit.Theme) {
	m.theme = onSurface(theme, theme.Sunken)
	m.marker = text.Of(theme.Glyphs.Marker+" ", m.theme.Accent)
}

func onSurface(theme kit.Theme, surface grid.Style) kit.Theme {
	theme.Accent.BG, theme.Text.BG, theme.Muted.BG = surface.BG, surface.BG, surface.BG
	return theme
}

func (m *userMessageBlock) promptText(source string) *reading.Paragraph {
	paragraph := reading.NewParagraph(source, m.theme.Text)
	paragraph.Indent, paragraph.Ellipsis = m.marker.Width(), m.theme.Glyphs.Ellipsis
	return paragraph
}

func (m *userMessageBlock) paragraph(source string, style grid.Style) *kit.Paragraph {
	paragraph := kit.NewParagraph(source, style)
	paragraph.Indent, paragraph.Ellipsis = m.marker.Width(), m.theme.Glyphs.Ellipsis
	return paragraph
}

// folds reports a prompt that the composer could not have shown at once.
func (m *userMessageBlock) folds(width int) bool {
	return m.details != disclosureFixed && m.brief != nil && m.brief.HeightForWidth(width) > composerMaxRows
}

func (m *userMessageBlock) body(width int) kit.Stack {
	switch {
	case !m.folds(width):
		return m.words
	case m.details == disclosureCollapsed:
		hidden := m.words.HeightForWidth(width) - 2*promptFoldRows
		// Whoever pastes a log asks about it underneath.
		return kit.Stack{
			promptEdge{whole: m.brief},
			m.handle(m.theme.Glyphs.Collapsed, countedNoun(hidden, "more line")),
			promptEdge{whole: m.brief, last: true},
		}
	case m.details == disclosureExpanded:
		return append(slices.Clone(m.words), m.handle(m.theme.Glyphs.Expanded, "show less"))
	default:
		return m.words
	}
}

func (m *userMessageBlock) handle(glyph, label string) grid.Drawable {
	return kit.Indent{Body: kit.Label{Text: glyph + " " + label, Style: m.theme.Muted}, Left: m.marker.Width()}
}

// foldRow is the row with the handle, or -1.
func (m *userMessageBlock) foldRow(width int) int {
	switch {
	case !m.folds(width):
		return -1
	case m.details == disclosureCollapsed:
		return m.margin + promptFoldRows
	case m.details == disclosureExpanded:
		return m.margin + m.words.HeightForWidth(width)
	default:
		return -1
	}
}

func (m *userMessageBlock) view(width int) kit.Stack {
	return slices.Concat(kit.Stack{kit.Gap(m.margin)}, m.body(width), m.files, kit.Stack{kit.Gap(m.margin)})
}

func (m *userMessageBlock) HeightForWidth(width int) int { return m.view(width).HeightForWidth(width) }
func (m *userMessageBlock) Rows(width int) []text.Row    { return m.view(width).Rows(width) }

func (m *userMessageBlock) Draw(view grid.View) {
	if m.speaker == selfSpeaker {
		view.Fill(view.Bounds(), m.theme.Sunken)
		m.marker.Draw(view, 0, m.margin)
	}
	width, _ := view.Size()
	m.view(width).Draw(view)
}

// Take both ends of the same layout so a soft wrap cannot move the handle.
type promptEdge struct {
	whole *reading.Paragraph
	last  bool
}

func (e promptEdge) HeightForWidth(int) int { return promptFoldRows }

func (e promptEdge) Rows(width int) []text.Row {
	rows := e.whole.Rows(width)
	if !e.last {
		return rows[:promptFoldRows]
	}
	rows = rows[len(rows)-promptFoldRows:]
	rows[0].Joined, rows[0].Gap = false, ""
	return rows
}

func (e promptEdge) Draw(view grid.View) {
	width, _ := view.Size()
	height := e.whole.HeightForWidth(width)
	top := 0
	if e.last {
		top = promptFoldRows - height
	}
	e.whole.Draw(view.Sub(grid.Area(0, top, width, height)))
}

// markdownBlock is what an agent wrote.
type markdownBlock struct {
	reading.Markdown
	theme   kit.Theme
	details entryDisclosure
}

func newMarkdownBlock(look reading.Look) *markdownBlock {
	return &markdownBlock{Markdown: look.Markdown(), theme: look.Theme, details: disclosureExpanded}
}

var headingMark = regexp.MustCompile(`^#{1,6}[ \t]+`)

func (m *markdownBlock) folded() text.Line {
	line := text.Of(m.theme.Glyphs.Collapsed+" "+m.label(), m.theme.Muted)
	if lines := strings.Count(strings.TrimSpace(m.Source()), "\n") + 1; m.Source() != "" {
		line = append(line, text.Of("  "+countedNoun(lines, "line"), m.theme.Subtle)...)
	}
	return line
}

// label stands for the message while its body is out of view.
func (m *markdownBlock) label() string {
	first, _, _ := strings.Cut(strings.TrimSpace(m.Source()), "\n")
	return reading.OneLine(headingMark.ReplaceAllString(first, ""))
}

// foldReport leaves one line of a long reply that was written for another
// agent. The conversation continues with what that agent made of it.
func (m *markdownBlock) foldReport() {
	if strings.Count(strings.TrimSpace(m.Source()), "\n") >= messagePreviewRows {
		m.details = disclosureCollapsed
	}
}

const (
	messagePreviewRows = 5
	messageInset       = 2
)

func (m *markdownBlock) insetBody(width int) kit.Indent {
	return kit.Indent{Body: m.Body(), Left: min(messageInset, width/minimalShellWidth)}
}

func (m *markdownBlock) previewRows(width int) int {
	if m.details == disclosureStreaming {
		if rows := m.insetBody(width).HeightForWidth(width); rows > messagePreviewRows {
			return rows
		}
	}
	return 0
}

func (m *markdownBlock) view(width int) kit.Stack {
	if m.details == disclosureCollapsed {
		return kit.Stack{kit.Split{Start: m.folded(), Ellipsis: m.theme.Glyphs.Ellipsis}}
	}
	if rows := m.previewRows(width); rows > 0 {
		label := fmt.Sprintf("%s %s · latest %d/%d rows", m.theme.Glyphs.Collapsed, m.label(), messagePreviewRows, rows)
		return kit.Stack{kit.Split{Start: text.Of(label, m.theme.Muted), Ellipsis: m.theme.Glyphs.Ellipsis}, messageTail{body: m.insetBody(width), rows: rows}}
	}
	return kit.Stack{m.insetBody(width)}
}

// The reply is what the reader came for. It needs no name of its own while it
// is open, and a click on its first line is a click on prose.
func (m *markdownBlock) headed(width int) bool {
	return m.details == disclosureCollapsed || m.previewRows(width) > 0
}

// Clip the rendered Markdown, not its source. A soft wrap at the top of the
// preview must not join selected text to the heading.
type messageTail struct {
	body kit.Indent
	rows int
}

func (t messageTail) HeightForWidth(int) int { return messagePreviewRows }

func (t messageTail) Draw(view grid.View) {
	width, _ := view.Size()
	t.body.Draw(view.Sub(grid.Area(0, messagePreviewRows-t.rows, width, t.rows)))
}

func (t messageTail) Rows(width int) []text.Row {
	rows := t.body.Rows(width)
	tail := rows[max(0, len(rows)-messagePreviewRows):]
	if len(tail) > 0 {
		tail[0].Joined, tail[0].Gap = false, ""
	}
	return tail
}

func (m *markdownBlock) HeightForWidth(width int) int { return m.view(width).HeightForWidth(width) }
func (m *markdownBlock) Draw(view grid.View) {
	width, _ := view.Size()
	m.view(width).Draw(view)
}
func (m *markdownBlock) Rows(width int) []text.Row { return m.view(width).Rows(width) }

func presentError(theme kit.Theme, message string) grid.Drawable {
	return &noteBlock{label: "Error", Stack: kit.Stack{reading.NewMarked(text.Of("! ", theme.Danger), message, theme.Text)}}
}

// noteBlock is a labelled statement about the conversation rather than part of it.
type noteBlock struct {
	kit.Stack
	label string
}

func newNoteBlock(theme kit.Theme, label, message string, style grid.Style) *noteBlock {
	note := &noteBlock{label: label, Stack: kit.Stack{kit.Label{Text: label, Style: theme.Muted}}}
	if message != "" {
		note.Stack = append(note.Stack, kit.Indent{Body: kit.NewParagraph(message, style), Left: toolContentInset})
	}
	return note
}
