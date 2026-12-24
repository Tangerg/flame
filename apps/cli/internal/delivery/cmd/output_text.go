package cmd

import (
	"cmp"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

const maxToolOutputLines = 12

type textRenderer struct {
	planVersion string
	w           io.Writer
	err         error
	scope       outputRunScope
	seen        map[string]struct{}
	shown       map[string]struct{}
	settled     bool
	column      bool
}

func newTextRenderer(w io.Writer) *textRenderer {
	return &textRenderer{
		w:     w,
		seen:  make(map[string]struct{}),
		shown: make(map[string]struct{}),
	}
}

func (t *textRenderer) Begin(run conversation.Run, _ authoring.RunOptions) error {
	if t.err != nil {
		return t.err
	}
	if err := run.Validate(); err != nil {
		t.err = fmt.Errorf("begin text: %w", err)
		return t.err
	}
	if err := t.scope.bind(run); err != nil {
		t.err = fmt.Errorf("begin text: %w", err)
		return t.err
	}
	return nil
}

func (t *textRenderer) Close() error {
	t.endLine()
	return t.err
}

func (t *textRenderer) finish(b conversation.Block) {
	key := conversation.BlockKey(b.RunID, b.ID)
	if _, seen := t.seen[key]; seen {
		return
	}
	t.seen[key] = struct{}{}
	t.renderCompletedBlock(b, b.Text)
}

func (t *textRenderer) Update(update conversation.SessionUpdate) error {
	if update.Snapshot == nil {
		return nil
	}
	snapshot := *update.Snapshot
	if t.err != nil {
		return t.err
	}
	if err := snapshot.Validate(); err != nil {
		t.err = fmt.Errorf("render text snapshot: %w", err)
		return t.err
	}
	target, err := resolveSnapshotRun(snapshot, t.scope.rootID)
	if err != nil {
		t.err = fmt.Errorf("render text snapshot: %w", err)
		return t.err
	}
	targetRunID := target.ID
	if err := t.scope.restore(snapshot, targetRunID); err != nil {
		t.err = fmt.Errorf("render text snapshot: %w", err)
		return t.err
	}
	for _, block := range conversation.Readable(snapshot.Transcript) {
		if t.scope.contains(block.RunID) && block.Status != conversation.BlockStatusRunning {
			t.finish(block)
		}
	}
	if snapshot.Plan != nil && t.planVersion != snapshot.Plan.Version {
		t.planVersion = snapshot.Plan.Version
		t.plan(snapshot.Plan.Steps)
	}
	if target.Status == protocol.RunStatusWaiting {
		for _, interrupt := range snapshot.Interrupts {
			t.showInterrupt(interrupt)
		}
		t.showUsage(target.Usage)
	}
	if target.Status == protocol.RunStatusFinished && !t.settled {
		t.finished(target)
		t.settled = true
	}
	return t.err
}

func (t *textRenderer) showInterrupt(interrupt conversation.Interrupt) {
	key := conversation.BlockKey(interrupt.Target().RunID, interrupt.Target().ItemID)
	if _, duplicate := t.shown[key]; duplicate {
		return
	}
	t.shown[key] = struct{}{}
	t.interrupted(interrupt)
}

func (t *textRenderer) renderCompletedBlock(b conversation.Block, text string) {
	switch b.Kind {
	case conversation.BlockUser:
		t.userBlock(b, text)
	case conversation.BlockAssistant:
		t.proseBlock(b, text)
	case conversation.BlockReasoning:
		t.blank()
		t.block("· ", text)
	case conversation.BlockTool:
		t.tool(b)
	case conversation.BlockQuestion:
		t.answered(*b.Record)
	case conversation.BlockNotice:
		t.blank()
		if b.Title != "" {
			text = b.Title + "\n" + text
		}
		t.block("! ", text)
	case conversation.BlockError:
		t.blank()
		t.block("× ", text)
	}
}

func (t *textRenderer) userBlock(block conversation.Block, text string) {
	t.blank()
	if text != "" {
		t.block("› ", text)
	}
	for _, attachment := range block.Attachments {
		t.line("  @ " + attachment.Name + " (" + attachment.MimeType + ", " + strconv.FormatInt(attachment.Size, 10) + " bytes)")
	}
}

func (t *textRenderer) proseBlock(block conversation.Block, text string) {
	t.blank()
	if t.scope.isChild(block.RunID) {
		t.line("subagent · " + block.RunID)
	}
	t.write(text)
	t.endLine()
	t.showImages(block.Images)
}

func (t *textRenderer) showImages(images []conversation.InlineImage) {
	for _, image := range images {
		t.line("  @ " + image.Name + " (" + image.MIMEType + ", " + strconv.Itoa(len(image.Data)) + " bytes)")
	}
}

func (t *textRenderer) tool(b conversation.Block) {
	call := b.Tool
	if call == nil {
		return
	}
	if call.Status == conversation.ToolRunning {
		return
	}
	t.blank()
	t.toolHeader(call)
	t.toolBody(call)
	t.toolVerdict(call)
}

func (t *textRenderer) toolHeader(call *conversation.ToolCall) {
	head := "● " + textToolName(call)
	if call.Safety != "" {
		head += format.Separator + string(call.Safety)
	}
	primary := textToolPrimary(call)
	if primary != "" {
		head += format.Separator + primary
	}
	if call.Summary != "" && call.Summary != primary {
		head += format.Separator + call.Summary
	}
	t.line(head)
}

func (t *textRenderer) toolBody(call *conversation.ToolCall) {
	if reply := call.Reply(); reply != "" {
		lines := strings.Split(strings.TrimRight(reply, "\n"), "\n")
		shown := min(len(lines), maxToolOutputLines)
		for _, l := range lines[:shown] {
			t.line("  │ " + l)
		}
		if rest := len(lines) - shown; rest > 0 {
			t.line("  │ … " + strconv.Itoa(rest) + " more lines")
		}
	}
}

func (t *textRenderer) toolVerdict(call *conversation.ToolCall) {
	mark := "✓"
	switch call.Status {
	case conversation.ToolError:
		mark = "✗"
	case conversation.ToolCanceled:
		mark = "−"
	case conversation.ToolRunning, conversation.ToolOK:
	}
	status := "  " + mark
	if call.Status == conversation.ToolCanceled {
		status += " canceled"
	}
	if call.ExitCode != nil && *call.ExitCode != 0 {
		status += " exit " + strconv.Itoa(*call.ExitCode)
	}
	if call.Duration > 0 {
		status += " " + format.Duration(call.Duration)
	}
	t.line(status)
}

func textToolName(call *conversation.ToolCall) string {
	if category := call.Builtin().Category(); category != "" {
		return string(category)
	}
	return call.Name
}

func textToolPrimary(call *conversation.ToolCall) string {
	var value string
	switch call.Builtin().Category() {
	case builtin.CategoryShell:
		value = call.Command
	case builtin.CategoryEdit, builtin.CategoryRead:
		value = call.Path
	case builtin.CategorySearch:
		value = call.Query
	case "", builtin.CategoryTask:
	default:
	}
	if value != "" {
		return value
	}
	return call.Summary
}

func (t *textRenderer) plan(items []protocol.PlanStep) {
	if len(items) == 0 {
		return
	}
	t.blank()
	t.line("plan")
	for _, it := range items {
		mark := "☐"
		switch it.Status {
		case protocol.PlanStatusInProgress:
			mark = "▸"
		case protocol.PlanStatusCompleted:
			mark = "☑"
		case protocol.PlanStatusPending:
		default:
		}
		t.line("  " + mark + " " + it.Description)
	}
}

func (t *textRenderer) interrupted(interrupt conversation.Interrupt) {
	t.blank()
	switch item := interrupt.(type) {
	case conversation.Approval:
		t.line("? " + item.Title)
		if item.Tool != nil {
			t.block("  ", textToolPrimary(item.Tool))
		}
		t.block("  ", format.ApprovalReasons(item.Reasons))
	case conversation.Question:
		t.line("? " + item.Title)
		for _, field := range item.Fields {
			t.line("  - " + field.Prompt)
		}
	}
}

func (t *textRenderer) answered(record conversation.QuestionRecord) {
	t.blank()
	for _, answer := range record.Answers {
		t.block("? ", answer.Question)
		if record.Decision == protocol.DecisionAnswer {
			t.block("  ", cmp.Or(answer.Answer, "skipped"))
		}
	}
	if verdict := record.Verdict(); verdict != "" {
		t.block("! ", verdict)
	}
}

func (t *textRenderer) finished(run conversation.Run) {
	t.blank()
	if run.Outcome.Kind != runoutcome.Completed || len(run.Outcome.Unresolved) != 0 {
		msg := string(run.Outcome.Kind)
		if detail := run.Outcome.Explanation(); detail != "" {
			msg += ": " + detail
		}
		t.line(msg)
	}
	t.showUsage(run.Usage)
}

func (t *textRenderer) showUsage(u conversation.Usage) {
	if summary := format.Usage(u); summary != "" {
		t.line(summary)
	}
}

// The indent counts runes, not bytes: the markers are multi-byte and single-width.
func (t *textRenderer) block(prefix, text string) {
	indent := strings.Repeat(" ", utf8.RuneCountInString(prefix))
	first := true
	for l := range strings.SplitSeq(strings.TrimRight(text, "\n"), "\n") {
		if first {
			first = false
			t.line(prefix + l)
			continue
		}
		t.line(indent + l)
	}
}

func (t *textRenderer) line(s string) {
	t.write(s)
	t.endLine()
}

func (t *textRenderer) blank() {
	t.endLine()
	t.write("\n")
	t.column = false
}

func (t *textRenderer) endLine() {
	if !t.column {
		return
	}
	t.write("\n")
	t.column = false
}

func (t *textRenderer) write(s string) {
	if t.err != nil || s == "" {
		return
	}
	if _, err := io.WriteString(t.w, s); err != nil {
		t.err = err
		return
	}
	t.column = !strings.HasSuffix(s, "\n")
}
