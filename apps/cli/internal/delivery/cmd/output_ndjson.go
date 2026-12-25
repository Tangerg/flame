package cmd

import (
	"encoding/json/jsontext"
	"fmt"
	"io"
	"slices"
	"strconv"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/question"
)

type ndjsonRenderer struct {
	out   io.Writer
	err   error
	scope outputRunScope
}

func newNDJSONRenderer(w io.Writer) *ndjsonRenderer {
	return &ndjsonRenderer{out: w}
}

func (n *ndjsonRenderer) Begin(run conversation.Run, _ authoring.RunOptions) error {
	if n.err != nil {
		return n.err
	}
	if err := run.Validate(); err != nil {
		n.err = fmt.Errorf("begin NDJSON: %w", err)
		return n.err
	}
	if err := n.scope.bind(run); err != nil {
		n.err = fmt.Errorf("begin NDJSON: %w", err)
		return n.err
	}
	return nil
}

type recordType string

const (
	recordResult      recordType = "result"
	recordRunSnapshot recordType = "run.snapshot"
)

type eventRecord struct {
	Type        recordType             `json:"type"`
	Status      string                 `json:"status,omitzero"`
	Stopping    bool                   `json:"stopping,omitzero"`
	Recovering  bool                   `json:"recovering,omitzero"`
	PlanVersion string                 `json:"planVersion,omitzero"`
	RunID       string                 `json:"runId,omitzero"`
	SessionID   string                 `json:"sessionId,omitzero"`
	Transcript  []blockFrame           `json:"transcript,omitzero"`
	Runs        []runJSONFrame         `json:"runs,omitzero"`
	Plan        []planFrame            `json:"plan,omitzero"`
	Interrupts  []interruptJSON        `json:"requests,omitzero"`
	Outcome     *conversation.Outcome  `json:"outcome,omitzero"`
	Preview     *protocol.PreviewDelta `json:"preview,omitzero"`
	End         *protocol.PreviewEnd   `json:"previewEnd,omitzero"`
	workJSON
}

type runOptionsJSON struct {
	Provider        string                `json:"provider,omitzero"`
	Model           string                `json:"model,omitzero"`
	ReasoningEffort string                `json:"reasoningEffort,omitzero"`
	Params          *generationParamsJSON `json:"params,omitzero"`
}

type generationParamsJSON struct {
	Temperature     *float64 `json:"temperature,omitzero"`
	MaxOutputTokens *int64   `json:"maxOutputTokens,omitzero"`
	TopP            *float64 `json:"topP,omitzero"`
	Stop            []string `json:"stop,omitempty"`
}

type blockFrame struct {
	ID          string                       `json:"id"`
	RunID       string                       `json:"runId,omitzero"`
	Status      string                       `json:"status"`
	Kind        string                       `json:"kind"`
	CreatedAt   time.Time                    `json:"createdAt,omitzero"`
	Text        string                       `json:"text,omitzero"`
	Attachments []attachmentFrame            `json:"attachments,omitzero"`
	Images      []imageFrame                 `json:"images,omitzero"`
	Record      *conversation.QuestionRecord `json:"record,omitzero"`
	Tool        *toolFrame                   `json:"tool,omitzero"`
}

type attachmentFrame struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	MimeType string `json:"mimeType,omitzero"`
	Size     int64  `json:"size"`
}

type imageFrame struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	MIMEType string `json:"mimeType"`
	Data     []byte `json:"data"`
	Size     int64  `json:"size"`
}

type toolFrame struct {
	Kind          string                `json:"kind"`
	Name          string                `json:"name"`
	Summary       string                `json:"summary,omitzero"`
	Status        string                `json:"status"`
	StartedAt     time.Time             `json:"startedAt,omitzero"`
	FinishedAt    time.Time             `json:"finishedAt,omitzero"`
	Command       string                `json:"command,omitzero"`
	Path          string                `json:"path,omitzero"`
	Query         string                `json:"query,omitzero"`
	Output        string                `json:"output,omitzero"`
	ArgumentsText string                `json:"argumentsText,omitzero"`
	Arguments     jsontext.Value        `json:"arguments,omitzero"`
	Result        jsontext.Value        `json:"result,omitzero"`
	Problem       *protocol.FailureData `json:"problem,omitzero"`
	Feedback      string                `json:"feedback,omitzero"`
	ExitCode      *int                  `json:"exitCode,omitzero"`
	DurationMS    float64               `json:"durationMs,omitzero"`
}

type planFrame struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

type interruptJSON struct {
	Kind   protocol.RequestKind `json:"kind"`
	RunID  string               `json:"runId"`
	ItemID string               `json:"itemId"`
	Title  string               `json:"title"`

	RequestID string             `json:"requestId"`
	Reasons   []string           `json:"reasons,omitzero"`
	Tool      *toolFrame         `json:"tool,omitzero"`
	Risk      protocol.RiskLevel `json:"risk,omitzero"`
	Fields    []question.Field   `json:"fields,omitzero"`
	Plan      []planFrame        `json:"plan,omitzero"`
}

type workJSON struct {
	ActiveMS      string                 `json:"activeMs,omitzero"`
	ContextTokens string                 `json:"contextTokens,omitzero"`
	Usage         *protocol.UsageSummary `json:"usage,omitzero"`
}

func (n *ndjsonRenderer) restoreScope(snapshot conversation.SessionSnapshot) (conversation.Run, error) {
	if err := snapshot.Validate(); err != nil {
		return conversation.Run{}, err
	}
	target, err := resolveSnapshotRun(snapshot, n.scope.rootID)
	if err != nil {
		return conversation.Run{}, err
	}
	return target, n.scope.restore(snapshot, target.ID)
}

func (n *ndjsonRenderer) Update(update conversation.SessionUpdate) error {

	if update.Preview != nil && n.scope.contains(update.Preview.RunID) {
		n.err = writeJSONLine(n.out, eventRecord{Type: "session.preview", Preview: update.Preview})
		return n.err
	}
	if update.PreviewEnd != nil {
		n.err = writeJSONLine(n.out, eventRecord{Type: "session.previewEnd", End: update.PreviewEnd})
		return n.err
	}
	if update.Snapshot == nil {
		return nil
	}
	snapshot := *update.Snapshot
	if n.err != nil {
		return n.err
	}
	target, err := n.restoreScope(snapshot)
	if err != nil {
		n.err = fmt.Errorf("render NDJSON snapshot: %w", err)
		return n.err
	}
	frame := eventRecord{
		Type: recordRunSnapshot, RunID: target.ID, SessionID: snapshot.Session.ID, Status: string(target.Status),
		Stopping: target.Stopping, Recovering: target.Recovering, workJSON: encodeWork(target.Work),
		Transcript: make([]blockFrame, 0, len(snapshot.Transcript)),
		Runs:       make([]runJSONFrame, 0, len(snapshot.Runs)),
	}
	for _, run := range snapshot.Runs {
		if run.ID == target.ID || run.Lineage.RootRunID() == target.ID {
			frame.Runs = append(frame.Runs, encodeRun(run))
		}
	}
	for _, block := range snapshot.Transcript {
		if n.scope.contains(block.RunID) {
			frame.Transcript = append(frame.Transcript, *encodeBlock(block))
		}
	}
	if latest, ok := snapshot.LatestRun(); ok && latest.ID == target.ID {
		if snapshot.Plan != nil {
			frame.PlanVersion, frame.Plan = snapshot.Plan.Version, encodePlan(snapshot.Plan.Steps)
		}
	}
	if target.Status == protocol.RunStatusWaiting {
		frame.Interrupts = encodeInterrupts(snapshot.Interrupts)
	}
	if target.Status == protocol.RunStatusFinished {
		frame.Outcome = new(target.Outcome.Clone())
	}
	n.err = writeJSONLine(n.out, frame)
	return n.err
}

func encodeWork(work *conversation.Work) workJSON {
	if work == nil {
		return workJSON{}
	}
	return workJSON{
		ActiveMS:      strconv.FormatInt(work.ActiveDuration.Milliseconds(), 10),
		ContextTokens: work.ContextTokens, Usage: &work.Usage,
	}
}

func encodeRunOptions(options authoring.RunOptions) *runOptionsJSON {
	options = options.Clone()
	return &runOptionsJSON{
		Provider: options.Provider, Model: options.Model, ReasoningEffort: options.ReasoningEffort,
		Params: encodeGenerationParams(options.Generation),
	}
}

func encodeGenerationParams(params protocol.GenerationParams) *generationParamsJSON {
	if params.Temperature == nil && params.MaxOutputTokens == nil && params.TopP == nil && len(params.Stop) == 0 {
		return nil
	}
	return &generationParamsJSON{
		Temperature: params.Temperature, MaxOutputTokens: params.MaxOutputTokens, TopP: params.TopP,
		Stop: slices.Clone(params.Stop),
	}
}

func encodeInterrupts(interrupts []conversation.Interrupt) []interruptJSON {
	out := make([]interruptJSON, 0, len(interrupts))
	for _, interrupt := range interrupts {
		out = append(out, encodeInterrupt(interrupt))
	}
	return out
}

func encodeInterrupt(interrupt conversation.Interrupt) interruptJSON {
	target := interrupt.Target()
	out := interruptJSON{RequestID: target.RequestID, RunID: target.RunID, ItemID: target.ItemID, Title: interrupt.Heading()}
	switch item := interrupt.(type) {
	case conversation.Approval:
		out.Kind, out.Reasons, out.Tool, out.Risk = protocol.RequestApproval, item.Reasons, encodeTool(item.Tool), item.Risk
	case conversation.Question:
		out.Kind, out.Fields = protocol.RequestQuestion, item.Fields
	case conversation.PlanReview:
		out.Kind, out.Plan = protocol.RequestPlanReview, encodePlan(item.Plan.Steps)
	}
	return out
}

func (n *ndjsonRenderer) Close() error { return n.err }

func encodeBlock(b conversation.Block) *blockFrame {
	out := &blockFrame{
		ID: b.ID, RunID: b.RunID, Status: string(b.Status), Kind: string(b.Kind),
		CreatedAt: b.CreatedAt, Text: b.Text, Record: b.Record,
	}
	for _, attachment := range b.Attachments {
		out.Attachments = append(out.Attachments, attachmentFrame{
			ID: attachment.ID, Kind: string(attachment.Kind), Name: attachment.Name,
			Path: attachment.Path, MimeType: attachment.MimeType, Size: attachment.Size,
		})
	}
	for _, image := range b.Images {
		out.Images = append(out.Images, imageFrame{
			ID: image.ID, Name: image.Name, MIMEType: image.MIMEType,
			Data: image.Data, Size: int64(len(image.Data)),
		})
	}
	if b.Tool != nil {
		out.Tool = encodeTool(b.Tool)
	}
	return out
}

func encodeTool(tool *conversation.ToolCall) *toolFrame {
	if tool == nil {
		return nil
	}
	return &toolFrame{
		Kind:          string(tool.Builtin().Category()),
		Name:          tool.Name,
		Summary:       tool.Summary,
		Status:        string(tool.Status),
		StartedAt:     tool.StartedAt,
		FinishedAt:    tool.FinishedAt,
		Command:       tool.Command,
		Path:          tool.Path,
		Query:         tool.Query,
		Output:        tool.Output,
		Arguments:     jsontext.Value(tool.ArgumentsJSON),
		ArgumentsText: tool.ArgumentsText,
		Result:        jsontext.Value(tool.ResultJSON),
		Problem:       tool.Problem.Clone(),
		Feedback:      tool.Feedback,
		ExitCode:      tool.ExitCode,
		DurationMS:    float64(tool.Duration.Milliseconds()),
	}
}

func encodePlan(items []protocol.PlanStep) []planFrame {
	out := make([]planFrame, 0, len(items))
	for _, it := range items {
		out = append(out, planFrame{ID: it.ID, Title: it.Description, Status: string(it.Status)})
	}
	return out
}
