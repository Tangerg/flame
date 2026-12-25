package terminal

import (
	"cmp"
	"context"
	json "encoding/json/v2"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
	"github.com/Tangerg/scope/tools/fs"
)

const (
	maxToolDetailLines = 200
	toolContentInset   = 2
)

type toolRow struct {
	call       conversation.ToolCall
	invocation []toolSection
	log        *shellLog
	// awaiting names what the user must give before the tool can go on.
	awaiting string
	// answered reports that the user has given it. What comes of that is for
	// the Runtime to say.
	answered bool
	label    string
	sections []toolSection
	body     kit.Stack
}

// changes is what the call asked for in each file.
func (r *toolRow) changes() []workspace.FileDiff {
	var changes []workspace.FileDiff
	for _, section := range r.invocation {
		if section.Style == toolSectionChange {
			changes = append(changes, section.Change)
		}
	}
	return changes
}

func (r *toolRow) expandable() bool {
	return r.call.Status == conversation.ToolRunning || len(r.sections) > 0 || (r.log != nil && r.call.Output != "")
}

type toolBlock struct {
	blockPresentation
	rows     []toolRow
	expanded bool
	onChange func()
}

var (
	_ grid.Drawable  = (*toolBlock)(nil)
	_ text.Projector = (*toolBlock)(nil)
	_ readerTarget   = (*toolBlock)(nil)
)

func newToolBlock(p blockPresentation, call conversation.ToolCall) *toolBlock {
	t := &toolBlock{blockPresentation: p}
	t.add(call)
	return t
}

func (t *toolBlock) add(call conversation.ToolCall) int {
	index := len(t.rows)
	t.rows = append(t.rows, toolRow{})
	t.update(index, call)
	return index
}

func (t *toolBlock) update(index int, call conversation.ToolCall) {
	row := &t.rows[index]
	row.call = call.Clone()
	row.invocation = invocationPreview(call.Builtin(), call.ArgumentsJSON)
	// Runtime keeps the proposal as evidence. Only its target reflects an approved edit.
	if call.Builtin() == builtin.Shell && len(row.invocation) > 0 && call.Command != "" && call.Command != row.invocation[0].Text {
		row.call.Summary = ""
		row.invocation = []toolSection{{Title: "Reviewed command", Language: codeLanguageBash, Text: call.Command}}
	}
	row.log = nil
	if hasCommandOutput(call) {
		row.log = &shellLog{decoder: text.Decoder{Base: t.theme.Text}}
		row.log.append(call.Output, call.Status != conversation.ToolRunning)
	}
	row.label = text.Printable(toolLabel(row.call))
	t.refresh(row)
}

func (t *toolBlock) appendOutput(index int, chunk string) {
	if chunk == "" {
		return
	}
	row := &t.rows[index]
	if row.log != nil {
		row.log.append(chunk, false)
	} else {
		row.call.Output += chunk
	}
	t.refresh(row)
}

func (t *toolBlock) refresh(row *toolRow) {
	row.sections = toolSections(row.call, row.invocation, inlineToolDetail)
	row.body = nil
	if t.onChange != nil {
		t.onChange()
	}
}

func (t *toolBlock) running() bool {
	for i := range t.rows {
		if t.rows[i].call.Status == conversation.ToolRunning {
			return true
		}
	}
	return false
}

func (t *toolBlock) expandable() bool {
	for i := range t.rows {
		if t.rows[i].expandable() {
			return true
		}
	}
	return false
}

func (t *toolBlock) showingDetails() bool { return t.expanded && t.expandable() }

func (t *toolBlock) HeightForWidth(width int) int { return t.view().HeightForWidth(width) }
func (t *toolBlock) Draw(view grid.View)          { t.view().Draw(view) }
func (t *toolBlock) Rows(width int) []text.Row    { return t.view().Rows(width) }

func (t *toolBlock) view() kit.Stack {
	if len(t.rows) == 1 {
		return t.rowView(&t.rows[0], t.expanded)
	}
	var details kit.Stack
	if t.showingDetails() {
		for i := range t.rows {
			if i > 0 && t.rows[i-1].expandable() {
				details = append(details, kit.Gap(1))
			}
			details = append(details, t.rowView(&t.rows[i], true)...)
		}
	}
	header := t.groupHeader()
	if !t.expanded {
		actions := make([]toolAction, len(t.rows))
		for i := range t.rows {
			actions[i] = lookup(t.rows[i].call)
		}
		if listed := text.Printable(joinActions(actions)); text.Width(listed) <= listedActionColumns {
			header.label = listed
		}
		for i := range t.rows {
			if t.rows[i].call.Status == conversation.ToolError {
				header.preview = t.preview(&t.rows[i])
				break
			}
		}
	}
	return t.section(header, details, t.expanded)
}

// compact reports whether the block is a single row in the transcript.
func (t *toolBlock) compact() bool {
	if t.showingDetails() {
		return false
	}
	for i := range t.rows {
		if (len(t.rows) == 1 || t.rows[i].call.Status == conversation.ToolError) && len(t.preview(&t.rows[i])) > 0 {
			return false
		}
	}
	return true
}

func (t *toolBlock) rowView(row *toolRow, open bool) kit.Stack {
	if open && row.expandable() && row.body == nil {
		row.body = renderToolSections(t.blockPresentation, row.sections, inlineToolDetail)
		if lines := row.log.snapshot(); len(lines) > 0 {
			lines = truncateLines(lines, func(label string) text.Line { return text.Of(label, t.theme.Subtle) })
			row.body = append(row.body, kit.Label{Text: outputSectionTitle, Style: t.theme.Muted, Ellipsis: t.theme.Glyphs.Ellipsis}, kit.NewCode(lines))
		} else if row.log != nil && row.call.Status == conversation.ToolOK {
			row.body = append(row.body, kit.Label{Text: "No output", Style: t.theme.Subtle})
		}
	}
	header := t.rowHeader(row)
	if len(t.rows) > 1 {
		return kit.Stack{t.summary(header, true), kit.Indent{Body: row.body, Left: toolContentInset}}
	}
	if !open {
		header.preview = t.preview(row)
	} else if row.call.Builtin() == builtin.Shell && row.call.Command != "" {
		// The command itself opens the details.
		header.label = cmp.Or(statusLineText(row.call.Summary), "Shell")
	}
	return t.section(header, row.body, open)
}

// preview stays behind its row, whose status alone has the color of a failure.
func (t *toolBlock) preview(row *toolRow) kit.Stack {
	call := row.call
	excerpt := func(line text.Line) kit.Stack {
		return kit.Stack{kit.Split{Start: line, Ellipsis: t.theme.Glyphs.Ellipsis}}
	}
	switch {
	case toolDenied(call):
		feedback := statusLineText(call.Feedback)
		if feedback == "" {
			return nil
		}
		// What the user wrote has the mark of a prompt.
		mark := text.Of(t.theme.Glyphs.Marker+" ", t.theme.Accent)
		return excerpt(append(mark, text.Of(feedback, t.theme.Muted)...))
	case call.Problem != nil && call.Status == conversation.ToolError:
		return excerpt(text.Of(statusLineText(call.Reply()), t.theme.Muted))
	case call.Status == conversation.ToolUnknown:
		// The reason opens with what the status says.
		return nil
	}
	if call.Status == conversation.ToolOK && call.Builtin().Category() != builtin.CategoryShell {
		return nil
	}
	lines := row.log.snapshot()
	if row.log == nil {
		for line := range text.LogicalLines(strings.TrimRight(call.Output, "\r\n")) {
			lines = append(lines, text.Of(text.Printable(line), t.theme.Muted))
		}
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1].String()) == "" {
		lines = lines[:len(lines)-1]
	}
	previewRows := 3
	if call.Status == conversation.ToolRunning {
		previewRows = 5
	}
	var preview kit.Stack
	// Hiding a single line would spend the same row on saying so.
	if hidden := len(lines) - previewRows; hidden > 1 {
		label := t.theme.Glyphs.Ellipsis + " " + countedNoun(hidden, "earlier line")
		preview = append(preview, kit.Label{Text: label, Style: t.theme.Subtle, Ellipsis: t.theme.Glyphs.Ellipsis})
		lines = lines[hidden:]
	}
	for _, line := range lines {
		preview = append(preview, kit.Split{Start: t.recede(line), Ellipsis: t.theme.Glyphs.Ellipsis})
	}
	return preview
}

// An excerpt stays behind the conversation. Colors the command chose survive.
func (t *toolBlock) recede(line text.Line) text.Line {
	line = slices.Clone(line)
	for i := range line {
		if line[i].Style.FG == t.theme.Text.FG {
			line[i].Style.FG = t.theme.Muted.FG
		}
	}
	return line
}

func (t *toolBlock) summary(header toolHeader, open bool) toolSummary {
	style := t.theme.Text
	if header.settled && !open {
		style = t.theme.Muted
	}
	summary := toolSummary{label: text.Of(header.label, style), ellipsis: t.theme.Glyphs.Ellipsis}
	// Success is the ordinary outcome, so only the others need a word.
	switch {
	case header.settled:
		summary.status = header.extent
	case header.status != "":
		summary.status = text.Of(header.status, header.style)
	}
	return summary
}

// toolSummary keeps an outcome beside its call and in view when a long command
// has to be cut.
type toolSummary struct {
	label, status text.Line
	ellipsis      string
}

const toolStatusGap = 2

func (s toolSummary) HeightForWidth(int) int { return 1 }

func (s toolSummary) Draw(view grid.View) {
	width, _ := view.Size()
	if status := s.status.Width(); status > 0 && width > status+toolStatusGap {
		width -= status + toolStatusGap
	}
	used := s.label.Truncate(width, s.ellipsis).Draw(view, 0, 0)
	s.status.Draw(view, used+toolStatusGap, 0)
}

func (s toolSummary) Rows(int) []text.Row {
	content := s.label.Display()
	if len(s.status) > 0 {
		content = slices.Concat(content, text.Of(strings.Repeat(" ", toolStatusGap), grid.Style{}), s.status.Display())
	}
	return []text.Row{{Content: content}}
}

func (t *toolBlock) section(header toolHeader, details kit.Stack, open bool) kit.Stack {
	disclosure := kit.Disclosure{Theme: t.theme, Summary: t.summary(header, open), Open: open}
	if header.expandable {
		if details == nil {
			details = kit.Stack{}
		}
		disclosure.Details = details
	}
	body := kit.Stack{disclosure}
	if len(header.preview) > 0 {
		body = append(body, kit.Indent{Body: header.preview, Left: toolContentInset})
	}
	return body
}

type toolHeader struct {
	label, status string
	// extent is how much a finished edit changed.
	extent     text.Line
	preview    kit.Stack
	style      grid.Style
	expandable bool
	settled    bool
}

func (t *toolBlock) rowHeader(row *toolRow) toolHeader {
	var status string
	statusStyle := t.theme.Muted
	settled := row.call.Status == conversation.ToolOK
	switch row.call.Status {
	case conversation.ToolRunning:
		status, statusStyle = "running", t.theme.Info
		if row.answered {
			status, statusStyle = "answered", t.theme.Muted
		} else if row.awaiting != "" {
			status, statusStyle = "awaiting "+row.awaiting, t.theme.Warning
		}
	case conversation.ToolOK:
		status, statusStyle = "done", t.theme.Success
	case conversation.ToolError:
		status, statusStyle = "failed", t.theme.Danger
		if toolRejected(row.call) {
			status = "rejected"
		}
	case conversation.ToolCanceled:
		// The user knows, so neither needs a color.
		status = "canceled"
		if toolDenied(row.call) {
			status = "denied"
		}
	case conversation.ToolUnknown:
		status, statusStyle = "result unknown", t.theme.Warning
	default:
		status = string(row.call.Status)
	}
	if code := row.call.ExitCode; code != nil && *code != 0 {
		status, statusStyle, settled = "exit "+strconv.Itoa(*code), t.theme.Danger, false
		if *code < 0 {
			// A signal ended the command before it could report a code.
			status, statusStyle = "stopped", t.theme.Muted
		}
	}
	if page := row.call.OutputPage; page != nil {
		if row.call.Status == conversation.ToolOK && page.ShellID != "" && page.Status != "" && row.call.ExitCode == nil {
			status, statusStyle, settled = statusLineText(page.Status), t.theme.Info, false
			if row.call.Builtin() == builtin.Shell {
				status = "background"
			}
		}
		switch {
		case page.Dropped:
			status, statusStyle, settled = "incomplete · "+status, t.theme.Warning, false
		case page.HasMore:
			status, settled = "more output · "+status, false
		}
		if page.ShellID != "" && (page.HasMore || row.call.ExitCode == nil) {
			status, settled = status+" · /shells", false
		}
	}
	header := toolHeader{label: row.label, status: strings.TrimSpace(status), style: statusStyle, expandable: row.expandable(), settled: settled}
	if settled {
		header.extent = t.editExtent(row)
	}
	return header
}

func (t *toolBlock) editExtent(row *toolRow) text.Line {
	if replacesEveryMatch(row.call.Builtin(), row.call.ArgumentsJSON) {
		var edit fs.EditResponse
		if json.Unmarshal(row.call.ResultJSON, &edit) == nil && edit.Replacements > 1 {
			return text.Of(countedNoun(edit.Replacements, "place"), t.theme.Muted)
		}
	}
	return changeCount(t.theme, row.changes()...)
}

func (t *toolBlock) groupHeader() toolHeader {
	reads, searches := 0, 0
	running, failed, canceled, waiting := 0, 0, 0, 0
	for i := range t.rows {
		if t.rows[i].call.Builtin().Category() == builtin.CategoryRead {
			reads++
		} else {
			searches++
		}
		switch t.rows[i].call.Status {
		case conversation.ToolRunning:
			if t.rows[i].awaiting != "" && !t.rows[i].answered {
				waiting++
			} else {
				running++
			}
		case conversation.ToolError:
			failed++
		case conversation.ToolCanceled:
			canceled++
		case conversation.ToolOK:
		}
	}
	style := t.theme.Muted
	var states []string
	if running > 0 {
		states, style = append(states, fmt.Sprintf("%d running", running)), t.theme.Info
	}
	if waiting > 0 {
		states, style = append(states, fmt.Sprintf("%d awaiting approval", waiting)), t.theme.Warning
	}
	if canceled > 0 {
		states = append(states, fmt.Sprintf("%d canceled", canceled))
	}
	if failed > 0 {
		states, style = append(states, fmt.Sprintf("%d failed", failed)), t.theme.Danger
	}
	settled := len(states) == 0
	if settled {
		states = []string{"done"}
	}
	var label string
	switch {
	case searches == 0:
		label = countedNoun(reads, "read")
	case reads == 0:
		label = fmt.Sprintf("%d searches", searches)
	case searches == 1:
		label = countedNoun(reads, "read") + ", 1 search"
	default:
		label = countedNoun(reads, "read") + fmt.Sprintf(", %d searches", searches)
	}
	return toolHeader{label: label, status: strings.Join(states, format.Separator), style: style, expandable: t.expandable(), settled: settled}
}

func (t *toolBlock) hasLog() bool {
	return len(t.rows) == 1 && t.rows[0].log != nil
}

func (t *toolBlock) retainedCommand() *conversation.ToolCall {
	if !t.hasLog() {
		return nil
	}
	call := &t.rows[0].call
	if call.Builtin() != builtin.Shell || call.OutputPage == nil || call.OutputPage.ShellID == "" {
		return nil
	}
	return call
}

func (t *toolBlock) logDocument() readerDocument {
	row := &t.rows[0]
	header := t.rowHeader(row)
	if row.call.Command != "" && row.call.Summary != "" {
		header.label = statusLineText(row.call.Summary)
	}
	document := row.log.document(t.theme, header.label, header.status, t.running())
	document.alternate = "details"
	return document
}

func (t *toolBlock) readerDocument() readerDocument {
	if len(t.rows) == 1 {
		row := &t.rows[0]
		header := t.rowHeader(row)
		document := readerDocument{Title: header.label, Detail: header.status, Sections: toolSections(row.call, row.invocation, fullToolDetail)}
		document.alternate = "result"
		if t.hasLog() {
			document.alternate = "output"
		}
		return document
	}
	group := t.groupHeader()
	document := readerDocument{Title: group.label, Detail: group.status, alternate: "result"}
	for index := range t.rows {
		row := &t.rows[index]
		header := t.rowHeader(row)
		prefix := fmt.Sprintf("%d. %s", index+1, header.label)
		document.Sections = append(document.Sections, toolSection{
			Title: prefix, Style: toolSectionParagraph, Text: header.status,
		})
		for _, section := range toolSections(row.call, row.invocation, fullToolDetail) {
			section.Title = prefix + format.Separator + section.Title
			document.Sections = append(document.Sections, section)
		}
	}
	return document
}

// The reader opens on what the calls returned. Their arguments, times and raw
// results stay one key away.
func (t *toolBlock) resultDocument() readerDocument {
	header := t.groupHeader()
	if len(t.rows) == 1 {
		header = t.rowHeader(&t.rows[0])
	}
	document := readerDocument{Title: header.label, Detail: header.status, alternate: "details"}
	if header.settled {
		document.Detail = header.extent.String()
	}
	for index := range t.rows {
		row := &t.rows[index]
		sections := toolSections(row.call, row.invocation, resultToolDetail)
		if len(sections) == 0 {
			sections = []toolSection{{Style: toolSectionParagraph, Text: t.rowHeader(row).status}}
		}
		for i := range sections {
			var titles []string
			if len(t.rows) > 1 && i == 0 {
				titles = append(titles, row.label)
			}
			title := sections[i].Title
			if sections[i].Style == toolSectionChange && len(row.changes()) == 1 {
				title = ""
			}
			if title != "" && title != contentSectionTitle {
				titles = append(titles, title)
			}
			sections[i].Title = strings.Join(titles, format.Separator)
		}
		document.Sections = append(document.Sections, sections...)
	}
	return document
}

// The transcript shows a bounded inline detail and the reader opens on the
// whole result. Its details and the approval dialog add the exact request.
type toolDetail int

const (
	fullToolDetail toolDetail = iota
	resultToolDetail
	inlineToolDetail
)

func renderToolSections(p blockPresentation, sections []toolSection, detail toolDetail) []grid.Drawable {
	blocks := make([]grid.Drawable, 0, len(sections))
	files, room := 0, math.MaxInt
	for _, section := range sections {
		if section.Style == toolSectionChange {
			files++
		}
	}
	if detail == inlineToolDetail {
		room = maxToolDetailLines
	}
	for _, section := range sections {
		switch section.Style {
		case toolSectionChange:
			// The row above already names a single file.
			if detail == inlineToolDetail && files > 1 {
				if len(blocks) > 0 {
					blocks = append(blocks, kit.Gap(1))
				}
				blocks = append(blocks, section.heading(p.theme, p.theme.Text))
			}
			blocks = append(blocks, changedSource(p.terminalAppearance, section.Change, room))
			room = max(room-len(section.Change.Rows), 0)
			continue
		case toolSectionSteps:
			blocks = append(blocks, planSteps(p.theme, section.Steps)...)
			continue
		case toolSectionTable:
			blocks = append(blocks, &fittedLines{lay: func(room int) []text.Line { return section.Table.lines(p.theme, room) }})
			continue
		case toolSectionFacts:
			blocks = append(blocks, &fittedLines{lay: func(room int) []text.Line { return factLines(p.theme, section.Facts, room) }})
			continue
		}
		value := section.Text
		var truncated bool
		if detail == inlineToolDetail {
			value, truncated = truncateToolDetail(value)
		}
		if strings.TrimSpace(value) == "" {
			continue
		}
		untitled := section.Language == codeLanguageBash
		switch section.Title {
		case contentSectionTitle, instructionSpeaker:
			untitled = true
		case resultSection, problemSection, reasonSection:
			// The row above already introduces the only thing it holds.
			untitled = len(sections) == 1
		}
		if detail == inlineToolDetail && !untitled {
			blocks = append(blocks, kit.Label{Text: section.Title, Style: p.theme.Muted, Ellipsis: p.theme.Glyphs.Ellipsis})
		}
		switch section.Style {
		case toolSectionParagraph:
			paragraph := kit.NewParagraph(value, p.theme.Text)
			paragraph.SetLinks(kit.LinkConfig{Enabled: section.Links})
			blocks = append(blocks, paragraph)
		case toolSectionMarkdown:
			message := newMarkdownBlock(p.theme, p.look, assistantSpeaker, conversation.BlockAssistant)
			message.setSource(context.Background(), value)
			blocks = append(blocks, message.body())
		case toolSectionCode:
			code := kit.NewCode(sectionLines(p, section, detail, value))
			if section.FirstLine > 0 && !truncated {
				numbers := kit.LineNumbers{First: section.FirstLine, Style: p.theme.Subtle, Separator: p.theme.Glyphs.Vertical.String()}
				code.Gutter = markedLineNumbers{LineNumbers: numbers, line: section.MarkedLine, style: p.theme.Strong.Merge(p.theme.Accent)}
			}
			blocks = append(blocks, code)
		}
	}
	return blocks
}

// markedLineNumbers point out the line that a page was opened for.
type markedLineNumbers struct {
	kit.LineNumbers
	line  int
	style grid.Style
}

func (m markedLineNumbers) Draw(view grid.View, rows []text.Row) {
	m.LineNumbers.Draw(view, rows)
	marked := slices.IndexFunc(rows, func(row text.Row) bool { return row.SourceLine > 0 && m.First+row.SourceLine-1 == m.line })
	if marked < 0 {
		return
	}
	width, _ := view.Size()
	numbers := m.LineNumbers
	numbers.Style = m.style
	numbers.Draw(view.Sub(grid.Area(0, marked, width, 1)), rows[marked:marked+1])
}

func sectionLines(p blockPresentation, section toolSection, detail toolDetail, value string) []text.Line {
	if section.Language != "" && section.Language != codeLanguagePlain && (detail == fullToolDetail || section.FirstLine == 0) {
		return p.syntax.Lines(section.Language, value)
	}
	var lines []text.Line
	for line := range text.LogicalLines(value) {
		lines = append(lines, text.Of(line, p.theme.Text))
	}
	return lines
}

func truncateToolDetail(value string) (string, bool) {
	value = strings.TrimRight(value, "\n")
	if strings.Count(value, "\n") < maxToolDetailLines {
		return value, false
	}
	lines := truncateLines(strings.Split(value, "\n"), func(label string) string { return label })
	return strings.Join(lines, "\n"), true
}

func truncateLines[T any](lines []T, omission func(string) T) []T {
	if len(lines) <= maxToolDetailLines {
		return lines
	}
	head, tail := 140, 40
	omitted := len(lines) - head - tail
	kept := slices.Clone(lines[:head])
	kept = append(kept, omission("… "+strconv.Itoa(omitted)+" lines omitted …"))
	kept = append(kept, lines[len(lines)-tail:]...)
	return kept
}
