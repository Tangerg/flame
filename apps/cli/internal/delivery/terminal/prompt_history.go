package terminal

import (
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/fuzzy"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const historyPanelRows = 5

type promptHistoryCursor = base.HistoryCursor[authoring.Message, promptDraft]

type promptDraft struct {
	editor           completedEditor
	revision         uint64
	foldedPaste      string
	suggestionHidden bool
}

func (p *promptView) currentDraft() promptDraft {
	if p.composer.recall != nil {
		return p.composer.recall.Draft()
	}
	draft := promptDraft{
		editor:           p.composer.completedEditor,
		revision:         p.composer.Controller().Revision(),
		suggestionHidden: p.hiddenSuggestion.Current(p.composer.Controller()),
	}
	if p.pasteCollapsed() {
		draft.foldedPaste = p.paste.label
	}
	return draft
}

func (p *promptView) moveHistory(steps int) bool {
	c := p.composer
	cursor := c.recall
	if cursor == nil {
		if steps < 0 {
			return false
		}
		history := base.BrowseHistory(c.workbench.History(), p.currentDraft())
		cursor = &history
	}
	offset, total := cursor.Position()
	target := min(offset+steps, total)
	if target == offset {
		return c.recall != nil
	}
	if target <= 0 {
		p.leaveHistory()
		return true
	}
	var message authoring.Message
	for offset < target {
		message, _ = cursor.Back()
		offset++
	}
	for offset > target {
		message, _ = cursor.Forward()
		offset--
	}
	c.recall = cursor
	p.recallMessage(message)
	return true
}

func (p *promptView) recallMessage(message authoring.Message) {
	editor := p.newEditor()
	installMessage(editor.Controller(), message)
	p.showEditor(promptDraft{editor: editor})
}

// recallsLastTurn reports whether the history starts with the prompt that this
// conversation ended on, and not with one from another session.
func (p *promptView) recallsLastTurn() bool {
	last, ok := p.composer.workbench.LastPrompt()
	if !ok {
		return false
	}
	t := p.transcript
	for i := t.content.Len() - 1; i >= 0; i-- {
		if turn, ok := t.userTurn(t.content.ItemAt(i).ID()); ok {
			return turn.prompt == last.Text
		}
	}
	return false
}

func (p *promptView) leaveHistory() {
	draft := p.composer.recall.Draft()
	p.composer.recall = nil
	p.showEditor(draft)
}

type historyEntry struct {
	cursor  promptHistoryCursor
	message authoring.Message
}

func promptDetails(message authoring.Message) string {
	var details []string
	if lines := strings.Count(message.Text, "\n") + 1; lines > 1 {
		details = append(details, countedNoun(lines, "line"))
	}
	if n := len(message.Attachments); n > 0 {
		details = append(details, countedNoun(n, attachmentNoun))
	}
	return strings.Join(details, format.Separator)
}

func promptSearchSource(message authoring.Message) string {
	if len(message.Attachments) == 0 {
		return message.Text
	}
	var source strings.Builder
	source.WriteString(message.Text)
	for _, file := range message.Attachments {
		if source.Len() > 0 {
			source.WriteByte('\n')
		}
		source.WriteByte('@')
		source.WriteString(reading.OneLine(file.Name))
	}
	return source.String()
}

func promptSearchLabel(message authoring.Message) string {
	return strings.ReplaceAll(promptSearchSource(message), "\n", " ")
}

// previewPrompt is empty when the prompt fits a row of labelWidth.
func (p *promptView) previewPrompt(message authoring.Message, query string, width, labelWidth int) kit.Stack {
	source := promptSearchSource(message)
	if !strings.Contains(source, "\n") && text.Width(source) <= labelWidth {
		return nil
	}
	// Replacing each LF with one space keeps match offsets in the original lines.
	match, _ := fuzzy.Score(query, control.WithoutCapitals(strings.ReplaceAll(source, "\n", " ")))
	start := 0
	if len(match.At) != 0 {
		// A fuzzy match may start in the body and finish several files later.
		// Keep the part that completed the query in the first preview row.
		last := match.At[len(match.At)-1]
		start = strings.LastIndexByte(source[:last], '\n') + 1
	}
	number := strings.Count(source[:start], "\n") + 1
	multiline := strings.Contains(message.Text, "\n")
	ellipsis := p.theme.Glyphs.Ellipsis
	var rows []text.Line
	for line := range strings.SplitSeq(source[start:], "\n") {
		var offsets []int
		for len(match.At) > 0 && match.At[0] <= start+len(line) {
			if match.At[0] >= start {
				offsets = append(offsets, match.At[0]-start)
			}
			match.At = match.At[1:]
		}
		body := text.Highlight(line, offsets, p.theme.Text, p.theme.Accent)
		var prefix text.Line
		if start < len(message.Text) && multiline {
			prefix = text.Of(fmt.Sprintf("%d  ", number), p.theme.Subtle)
		}
		room := max(width-control.PreviewInset(p.theme.Glyphs)-prefix.Width(), 1)
		if len(offsets) > 0 {
			if column := body.ColumnOf(offsets[len(offsets)-1]); column >= room {
				from := body.OffsetAt(column - room/3)
				body = append(text.Of(ellipsis, p.theme.Muted), body.Slice(from, len(line))...)
			}
		}
		for i, row := range body.Preview(room, control.PreviewRows-len(rows), ellipsis) {
			if i == 1 {
				prefix = text.Of(strings.Repeat(" ", prefix.Width()), p.theme.Subtle)
			}
			rows = append(rows, append(prefix, row...))
		}
		if len(rows) >= control.PreviewRows {
			break
		}
		number++
		start += len(line) + 1
	}
	return control.PreviewLines(rows, p.theme.Glyphs)
}

func (p *promptView) historyPanel() scene.Element {
	type panel struct {
		owner *promptHistoryCursor
		rows  []historyEntry
	}
	var shown scene.Snapshot[panel]
	return scene.NewElement(scene.ElementConfig{
		Paint: func(frame scene.Frame) {
			if p.composer.recall == nil {
				return
			}
			frame.Fill(frame.Bounds(), grid.Style{})
			box := kit.Box{Theme: control.QuietFrame(p.theme), Frame: kit.Frame{Border: topRule, Title: " Prompt history ", Padding: layout.Symmetric(0, 1)}}
			inner := box.Draw(frame.View)
			w, h := inner.Size()
			if w <= 0 || h <= 0 {
				return
			}
			cursor := *p.composer.recall
			offset, total := cursor.Position()
			start, end := centeredWindow(total, h, total-offset)
			// Walk a copy so previewing adjacent prompts never installs them in the editor.
			cursor.Forward()
			var message authoring.Message
			for step := offset; step <= total-start; step++ {
				message, _ = cursor.Back()
			}
			rows := make([]historyEntry, end-start)
			for i := range rows {
				rows[i] = historyEntry{cursor, message}
				marker, style := "  ", p.theme.Muted
				if start+i == total-offset {
					marker, style = p.theme.Glyphs.Marker+" ", p.theme.Accent
				}
				text.Of(marker+reading.OneLine(promptSummary(message)), style).Truncate(w, p.theme.Glyphs.Ellipsis).Draw(inner, 0, i)
				message, _ = cursor.Forward()
			}
			shown.Stage(frame, panel{p.composer.recall, rows})
		},
		Handle: func(event scene.Event) scene.EventResult {
			mouse, ok := event.Input().(input.Mouse)
			if !ok || !mouse.Presses(input.ButtonLeft) || p.composer.recall == nil {
				return event.Result(false)
			}
			type target struct {
				owner  *promptHistoryCursor
				offset int
			}
			var entry historyEntry
			chosen, _ := event.Read(&shown, func(preview panel) target {
				i := mouse.Pos.Y - 1
				if i < 0 || i >= len(preview.rows) {
					return target{}
				}
				entry = preview.rows[i]
				offset, _ := entry.cursor.Position()
				return target{preview.owner, offset}
			})
			if chosen.owner == p.composer.recall {
				*p.composer.recall = entry.cursor
				p.recallMessage(entry.message)
			}
			return event.Result(true)
		},
	})
}
