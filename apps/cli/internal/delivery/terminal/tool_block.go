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
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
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
	// expanded shows what this call of an open group returned.
	expanded bool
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
	rows []toolRow
	// expanded shows the details of a single call, or the calls of a group.
	expanded    bool
	wrapPreview bool
	onChange    func()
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
		row.log = &shellLog{decoder: text.Decoder{Base: t.Theme.Text}}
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

func (t *toolBlock) grouped() bool { return len(t.rows) > 1 }

func (t *toolBlock) foldState() entryDisclosure {
	switch {
	case !t.expandable():
		return disclosureFixed
	case !t.expanded:
		return disclosureCollapsed
	case t.grouped() && slices.ContainsFunc(t.rows, func(row toolRow) bool { return row.expandable() && !row.expanded }):
		return disclosureListed
	default:
		return disclosureExpanded
	}
}

func (t *toolBlock) fold(next entryDisclosure) {
	t.expanded = next != disclosureCollapsed
	for i := range t.rows {
		t.rows[i].expanded = next == disclosureExpanded
	}
}

// foldLike opens the calls that were open in an earlier view of the group.
func (t *toolBlock) foldLike(before *toolBlock) {
	for i := range min(len(t.rows), len(before.rows)) {
		t.rows[i].expanded = before.rows[i].expanded
	}
}

func (t *toolBlock) HeightForWidth(width int) int { return t.view(0).HeightForWidth(width) }
func (t *toolBlock) Draw(view grid.View)          { t.view(0).Draw(view) }
func (t *toolBlock) Rows(width int) []text.Row    { return t.view(0).Rows(width) }

func (t *toolBlock) view(replayed int) kit.Stack {
	heading := t.heading()
	if t.expandable() {
		heading.Open = t.expanded
		heading.Details = kit.Stack{}
		if heading.Open {
			heading.Details = t.details()
		}
	}
	body := kit.Stack{heading}
	if !t.expanded {
		if preview := t.preview(replayed); len(preview) > 0 {
			body = append(body, kit.Indent{Body: preview, Left: toolContentInset})
		}
	}
	return body
}

// heading measures the same rows for drawing and for clicks on the fold.
func (t *toolBlock) heading() kit.Disclosure {
	var header toolHeader
	if !t.grouped() {
		row := &t.rows[0]
		header = t.rowHeader(row)
		if t.expanded && row.call.Builtin() == builtin.Shell && row.call.Command != "" {
			// The command itself opens the details.
			header.label = cmp.Or(reading.OneLine(row.call.Summary), "Shell")
		}
	} else {
		header = t.groupHeader()
		if !t.expanded {
			actions := make([]toolAction, len(t.rows))
			for i := range t.rows {
				actions[i] = lookup(t.rows[i].call)
			}
			if listed := text.Printable(joinActions(actions)); text.Width(listed) <= listedActionColumns {
				header.label = listed
			}
		}
	}
	return kit.Disclosure{Theme: t.Theme, Summary: t.summary(header, t.expanded)}
}

func (t *toolBlock) details() kit.Stack {
	if !t.grouped() {
		return t.rowDetails(&t.rows[0])
	}
	var details kit.Stack
	for i := range t.rows {
		if t.apart(i) {
			details = append(details, kit.Gap(1))
		}
		details = append(details, t.member(&t.rows[i], t.rows[i].expanded)...)
	}
	return details
}

// apart leaves a heading in its place when a click opens it.
func (t *toolBlock) apart(index int) bool { return index > 0 && t.rows[index-1].expanded }

// member is one call of an open group, with a fold of its own.
func (t *toolBlock) member(row *toolRow, expanded bool) kit.Stack {
	heading := kit.Disclosure{Theme: t.Theme, Summary: t.summary(t.rowHeader(row), true), Open: expanded}
	if row.expandable() {
		heading.Details = kit.Stack{}
		if expanded {
			heading.Details = t.rowDetails(row)
		}
	}
	if !expanded && row.call.Status == conversation.ToolError {
		return kit.Stack{heading, kit.Indent{Body: t.rowPreview(row, 0), Left: toolContentInset}}
	}
	return kit.Stack{heading}
}

// memberAt is the call of an open group whose heading has the given row, or -1.
func (t *toolBlock) memberAt(row, width int) int {
	if !t.grouped() || !t.expanded {
		return -1
	}
	row -= t.heading().HeightForWidth(width)
	width -= toolContentInset
	for i := range t.rows {
		if t.apart(i) {
			row--
		}
		member := &t.rows[i]
		if row >= 0 && row < t.member(member, false).HeightForWidth(width) {
			return i
		}
		if row -= t.member(member, member.expanded).HeightForWidth(width); row < 0 {
			return -1
		}
	}
	return -1
}

func (t *toolBlock) rowDetails(row *toolRow) kit.Stack {
	if row.expandable() && row.body == nil {
		row.body = renderToolSections(t.blockPresentation, row.sections, inlineToolDetail)
		if lines := row.log.snapshot(); len(lines) > 0 {
			lines = truncateLines(lines, func(label string) text.Line { return text.Of(label, t.Theme.Subtle) })
			row.body = append(row.body, kit.Label{Text: outputSectionTitle, Style: t.Theme.Muted, Ellipsis: t.Theme.Glyphs.Ellipsis}, kit.NewCode(lines))
		} else if row.log != nil && row.call.Status == conversation.ToolOK {
			row.body = append(row.body, kit.Label{Text: "No output", Style: t.Theme.Subtle})
		}
	}
	return row.body
}

// An explicit reread can start at the same byte as the handoff. Compare
// decoded rows from that origin so progress rewrites and new identical lines
// survive. Details, search and the output reader still see the entire page.
func (t *toolBlock) replayedRows(before *toolBlock) int {
	if t.wrapPreview || !t.hasLog() || !before.hasLog() {
		return 0
	}
	prev, current := &before.rows[0], &t.rows[0]
	page := prev.call.OutputPage
	if prev.call.Status != conversation.ToolOK || page == nil || page.ShellID == "" || page.Dropped ||
		current.call.Builtin() != builtin.ReadShellOutput {
		return 0
	}
	switch current.call.Status {
	case conversation.ToolRunning:
		var args struct {
			ShellID string `json:"shell_id"`
			Offset  int64  `json:"offset"`
		}
		if json.Unmarshal(current.call.ArgumentsJSON, &args) != nil || args.ShellID != page.ShellID || args.Offset != page.Offset {
			return 0
		}
	case conversation.ToolOK:
		next := current.call.OutputPage
		if next == nil || next.Dropped || next.ShellID != page.ShellID || next.Offset != page.Offset {
			return 0
		}
	default:
		return 0
	}
	earlier, lines := prev.log.snapshot(), current.log.snapshot()
	i := 0
	for i < len(earlier) && i < len(lines) && slices.Equal(earlier[i], lines[i]) {
		i++
	}
	return i
}

func (t *toolBlock) preview(replayed int) kit.Stack {
	for i := range t.rows {
		if !t.grouped() || t.rows[i].call.Status == conversation.ToolError {
			return t.rowPreview(&t.rows[i], replayed)
		}
	}
	return nil
}

// Only the status above the preview has the color of a failure.
func (t *toolBlock) rowPreview(row *toolRow, replayed int) kit.Stack {
	call := row.call
	excerpt := func(line text.Line) kit.Stack {
		return kit.Stack{t.previewLine(line, nil)}
	}
	switch {
	case toolDenied(call):
		feedback := reading.OneLine(call.Feedback)
		if feedback == "" {
			return nil
		}
		// What the user wrote has the mark of a prompt.
		mark := text.Of(t.Theme.Glyphs.Marker+" ", t.Theme.Accent)
		return excerpt(append(mark, text.Of(feedback, t.Theme.Muted)...))
	case call.Status == conversation.ToolCanceled:
		// The user knows why.
		return nil
	case call.Problem != nil && row.log == nil:
		reason := reading.OneLine(call.Reply())
		if reason == "" {
			return nil
		}
		return excerpt(text.Of(reason, t.Theme.Muted))
	}
	if call.Status == conversation.ToolOK && call.Builtin().Category() != builtin.CategoryShell {
		return nil
	}
	lines := row.log.snapshot()[replayed:]
	if row.log == nil {
		for line := range text.LogicalLines(strings.TrimRight(call.Output, "\r\n")) {
			lines = append(lines, text.Of(text.Printable(line), t.Theme.Muted))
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
		label := t.Theme.Glyphs.Ellipsis + " " + countedNoun(hidden, "earlier line")
		preview = append(preview, kit.Label{Text: label, Style: t.Theme.Subtle, Ellipsis: t.Theme.Glyphs.Ellipsis})
		lines = lines[hidden:]
	}
	for _, line := range lines {
		preview = append(preview, t.previewLine(t.recede(line), nil))
	}
	return preview
}

// An excerpt stays behind the conversation. Colors the command chose survive.
func (t *toolBlock) recede(line text.Line) text.Line {
	line = slices.Clone(line)
	for i := range line {
		if line[i].Style.FG == t.Theme.Text.FG {
			line[i].Style.FG = t.Theme.Muted.FG
		}
	}
	return line
}

func (t *toolBlock) summary(header toolHeader, open bool) toolSummary {
	style := t.Theme.Text
	if header.settled && !open {
		style = t.Theme.Muted
	}
	status := header.extent
	// Success is the ordinary outcome, so only the others need a word.
	if !header.settled && header.status != "" {
		status = text.Of(header.status, header.style)
	}
	return t.previewLine(text.Of(header.label, style), status)
}

func (t *toolBlock) previewLine(label, status text.Line) toolSummary {
	return toolSummary{label: label, status: status, wrap: t.wrapPreview, ellipsis: t.Theme.Glyphs.Ellipsis}
}

type toolSummary struct {
	label, status text.Line
	wrap          bool
	ellipsis      string
}

func (s toolSummary) HeightForWidth(width int) int {
	if !s.wrap && len(s.status) == 0 {
		return 1
	}
	return len(s.Rows(width))
}

func (s toolSummary) Draw(view grid.View) {
	width, _ := view.Size()
	reading.DrawRows(view, s.Rows(width))
}

// Drawing and selection need identical columns for the status beside
// a shortened command. Search and whole-entry copies use the full label.
func (s toolSummary) Rows(width int) []text.Row {
	const gap = "  "
	if !s.wrap && len(s.status) == 0 {
		return []text.Row{{Content: s.label.Truncate(width, s.ellipsis)}}
	}
	limit := 0
	if !s.wrap {
		// Spend a second row on the command only if it then fits in full.
		limit = 2
	}
	parts, hidden := s.label.WrapLimit(width, limit)
	var rows []text.Row
	if hidden {
		rows = []text.Row{{Content: s.label.Truncate(width, s.ellipsis)}}
	} else {
		for _, part := range parts {
			rows = append(rows, text.Row{Content: part.Line, Joined: part.Joined, Gap: part.Gap})
		}
	}
	if len(s.status) == 0 {
		return rows
	}
	status := s.status.Display()
	last := &rows[len(rows)-1]
	if last.Content.Width()+len(gap)+status.Width() <= width {
		last.Content = slices.Concat(last.Content, text.Of(gap, grid.Style{}), status)
		return rows
	}
	// Keep the outcome together when it fits on its own row.
	for i, part := range status.Wrap(width) {
		before := part.Gap
		if i == 0 {
			before = gap
		}
		rows = append(rows, text.Row{Content: part.Line, Joined: true, Gap: before})
	}
	return rows
}

type toolHeader struct {
	label, status string
	// extent is how much a finished edit changed.
	extent  text.Line
	style   grid.Style
	settled bool
}

func (t *toolBlock) rowHeader(row *toolRow) toolHeader {
	var status string
	statusStyle := t.Theme.Muted
	settled := row.call.Status == conversation.ToolOK
	switch row.call.Status {
	case conversation.ToolRunning:
		status, statusStyle = "running", t.Theme.Info
		if row.answered {
			status, statusStyle = "answered", t.Theme.Muted
		} else if row.awaiting != "" {
			status, statusStyle = "awaiting "+row.awaiting, t.Theme.Warning
		}
	case conversation.ToolOK:
		status, statusStyle = "done", t.Theme.Success
	case conversation.ToolError:
		status, statusStyle = "failed", t.Theme.Danger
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
		status, statusStyle = "result unknown", t.Theme.Warning
	default:
		status = string(row.call.Status)
	}
	if code := row.call.ExitCode; code != nil && *code != 0 {
		status, statusStyle, settled = "exit "+strconv.Itoa(*code), t.Theme.Danger, false
		if *code < 0 {
			// A signal ended the command before it could report a code.
			status, statusStyle = "stopped", t.Theme.Muted
		}
	}
	if page := row.call.OutputPage; page != nil {
		if row.call.Status == conversation.ToolOK && page.ShellID != "" && page.Status != "" && row.call.ExitCode == nil {
			status, statusStyle, settled = reading.OneLine(page.Status), t.Theme.Info, false
			if row.call.Builtin() == builtin.Shell {
				status = "background"
			}
		}
		switch {
		case page.Dropped:
			status, statusStyle, settled = "incomplete · "+status, t.Theme.Warning, false
		case page.HasMore:
			status, settled = "more output · "+status, false
		}
		if page.ShellID != "" && (page.HasMore || row.call.ExitCode == nil) {
			status, settled = status+" · /shells", false
		}
	}
	header := toolHeader{label: row.label, status: strings.TrimSpace(status), style: statusStyle, settled: settled}
	if settled {
		header.extent = t.editExtent(row)
	}
	return header
}

func (t *toolBlock) editExtent(row *toolRow) text.Line {
	if replacesEveryMatch(row.call.Builtin(), row.call.ArgumentsJSON) {
		var edit fs.EditResponse
		if json.Unmarshal(row.call.ResultJSON, &edit) == nil && edit.Replacements > 1 {
			return text.Of(countedNoun(edit.Replacements, "place"), t.Theme.Muted)
		}
	}
	return changeCount(t.Theme, row.changes()...)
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
	style := t.Theme.Muted
	var states []string
	if running > 0 {
		states, style = append(states, fmt.Sprintf("%d running", running)), t.Theme.Info
	}
	if waiting > 0 {
		states, style = append(states, fmt.Sprintf("%d awaiting approval", waiting)), t.Theme.Warning
	}
	if canceled > 0 {
		states = append(states, fmt.Sprintf("%d canceled", canceled))
	}
	if failed > 0 {
		states, style = append(states, fmt.Sprintf("%d failed", failed)), t.Theme.Danger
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
	return toolHeader{label: label, status: strings.Join(states, format.Separator), style: style, settled: settled}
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
		header.label = reading.OneLine(row.call.Summary)
	}
	document := row.log.document(t.Theme, header.label, header.status, t.running())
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
				blocks = append(blocks, section.heading(p.Theme, p.Theme.Text))
			}
			blocks = append(blocks, changedSource(p.Look, section.Change, room))
			room = max(room-len(section.Change.Rows), 0)
			continue
		case toolSectionSteps:
			blocks = append(blocks, planSteps(p.Theme, section.Steps)...)
			continue
		case toolSectionQuestion:
			if len(blocks) > 0 {
				blocks = append(blocks, kit.Gap(1))
			}
			blocks = append(blocks, kit.NewParagraph(section.Text, p.Theme.Strong))
			blocks = append(blocks, offeredOptions(p.Theme, section.Options)...)
			continue
		case toolSectionTable:
			blocks = append(blocks, &fittedLines{lay: func(room int) []text.Line { return section.Table.lines(p.Theme, room) }})
			continue
		case toolSectionFacts:
			blocks = append(blocks, &fittedLines{lay: func(room int) []text.Line { return factLines(p.Theme, section.Facts, room) }})
			continue
		}
		value := section.Text
		var truncated bool
		if detail == inlineToolDetail {
			value, truncated = truncateToolDetail(value)
		}
		if section.FirstLine == 0 && strings.TrimSpace(value) == "" {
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
			blocks = append(blocks, kit.Label{Text: section.Title, Style: p.Theme.Muted, Ellipsis: p.Theme.Glyphs.Ellipsis})
		}
		switch section.Style {
		case toolSectionParagraph:
			paragraph := kit.NewParagraph(value, p.Theme.Text)
			paragraph.SetLinks(kit.LinkConfig{Enabled: section.Links})
			blocks = append(blocks, paragraph)
		case toolSectionMarkdown:
			message := p.Markdown()
			message.Write(context.Background(), value, false)
			blocks = append(blocks, message.Body())
		case toolSectionCode:
			code := kit.NewCode(sectionLines(p, section, detail, value))
			if section.FirstLine > 0 && !truncated {
				numbers := kit.LineNumbers{First: section.FirstLine, Style: p.Theme.Subtle, Separator: p.Theme.Glyphs.Vertical.String()}
				code.Gutter = markedLineNumbers{LineNumbers: numbers, line: section.MarkedLine, style: p.Theme.Strong.Merge(p.Theme.Accent)}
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
		return p.Syntax.Lines(section.Language, value)
	}
	var lines []text.Line
	for line := range text.LogicalLines(value) {
		lines = append(lines, text.Of(line, p.Theme.Text))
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
