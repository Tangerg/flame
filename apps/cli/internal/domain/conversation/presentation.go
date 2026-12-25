package conversation

import (
	"bytes"
	"cmp"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/failure"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

var (
	ErrNotFound             = errors.New("not found")
	ErrRequestClosed        = errors.New("request closed")
	ErrRunWaiting           = errors.New("run is waiting")
	ErrSessionBusy          = errors.New("session is busy")
	ErrSessionHeld          = errors.New("an action in this session may have taken effect; check it first")
	ErrPluginChanged        = errors.New("plugin changed while the run was being prepared")
	ErrRevisionConflict     = errors.New("revision conflict")
	ErrCommandInProgress    = errors.New("command is still committing")
	ErrCommandConflict      = errors.New("command identity conflict")
	ErrCommandStoreMismatch = errors.New("command belongs to another runtime idempotency store")
	ErrSessionGap           = errors.New("session observation lost continuity")
	ErrDisconnected         = errors.New("can't reach the Runtime")
	ErrIncompatibleRuntime  = errors.New("runtime protocol is incompatible")
)

type BlockKind string

const (
	BlockUser      BlockKind = "user"
	BlockAssistant BlockKind = "assistant"
	BlockReasoning BlockKind = "reasoning"
	BlockQuestion  BlockKind = "question"
	BlockTool      BlockKind = "tool"
	BlockNotice    BlockKind = "notice"
)

type BlockStatus string

const (
	BlockStatusRunning    BlockStatus = "running"
	BlockStatusCompleted  BlockStatus = "completed"
	BlockStatusIncomplete BlockStatus = "incomplete"
)

type Block struct {
	EvidenceDigest  string
	ID              string
	RunID           string
	Status          BlockStatus
	Kind            BlockKind
	CreatedAt       time.Time
	Redacted        bool
	DroppedMessages int
	Attachments     []authoring.Attachment
	Images          []InlineImage
	UserPrompt      string
	// Title names what a notice records. An ordinary notice has none.
	Title string
	Text  string
	// Question waits for the user. Record replaces it afterwards.
	Question *Question
	Record   *QuestionRecord
	Tool     *ToolCall
}

func equalOptional[T comparable](left, right *T) bool {
	return (left == nil) == (right == nil) && (left == nil || *left == *right)
}

func equalOptionalValue[T interface{ Equal(T) bool }](left, right *T) bool {
	return (left == nil) == (right == nil) && (left == nil || (*left).Equal(*right))
}

const blockKeyLengthSeparator byte = ':'

func BlockKey(runID, blockID string) string {
	var encoded strings.Builder
	encoded.Grow(len(runID) + len(blockID) + 2*4)
	writeBlockKeyField(&encoded, runID)
	writeBlockKeyField(&encoded, blockID)
	return encoded.String()
}

func writeBlockKeyField(encoded *strings.Builder, value string) {
	encoded.WriteString(strconv.Itoa(len(value)))
	encoded.WriteByte(blockKeyLengthSeparator)
	encoded.WriteString(value)
}

func (b Block) Clone() Block {
	b.Attachments = slices.Clone(b.Attachments)
	b.Images = cloneInlineImages(b.Images)
	if b.Question != nil {
		question := cloneQuestion(*b.Question)
		b.Question = &question
	}
	if b.Record != nil {
		b.Record = new(b.Record.Clone())
	}
	if b.Tool != nil {
		tool := b.Tool.Clone()
		b.Tool = &tool
	}
	return b
}

func (b Block) Equal(other Block) bool {
	if b.ID != other.ID || b.RunID != other.RunID || b.Status != other.Status || b.Kind != other.Kind ||
		!b.CreatedAt.Equal(other.CreatedAt) || b.Redacted != other.Redacted || b.DroppedMessages != other.DroppedMessages ||
		b.Title != other.Title || b.Text != other.Text || b.UserPrompt != other.UserPrompt ||
		!slices.Equal(b.Attachments, other.Attachments) || !equalInlineImages(b.Images, other.Images) {
		return false
	}
	return equalOptionalValue(b.Question, other.Question) && equalOptionalValue(b.Record, other.Record) && equalOptionalValue(b.Tool, other.Tool)
}

type InlineImage struct {
	ID       string
	Name     string
	MIMEType string
	Data     []byte
}

func (i InlineImage) Clone() InlineImage {
	i.Data = bytes.Clone(i.Data)
	return i
}

func (i InlineImage) Equal(other InlineImage) bool {
	return i.ID == other.ID && i.Name == other.Name && i.MIMEType == other.MIMEType &&
		bytes.Equal(i.Data, other.Data)
}

func cloneInlineImages(images []InlineImage) []InlineImage {
	if images == nil {
		return nil
	}
	cloned := make([]InlineImage, len(images))
	for index, image := range images {
		cloned[index] = image.Clone()
	}
	return cloned
}

func equalInlineImages(left, right []InlineImage) bool {
	return slices.EqualFunc(left, right, func(left, right InlineImage) bool { return left.Equal(right) })
}

type ToolStatus string

const (
	ToolRunning  ToolStatus = "running"
	ToolOK       ToolStatus = "ok"
	ToolError    ToolStatus = "error"
	ToolCanceled ToolStatus = "canceled"
	// ToolUnknown may have taken effect.
	ToolUnknown ToolStatus = "unknown"
)

func (s ToolStatus) valid() bool {
	return s == ToolRunning || s == ToolOK || s.failed()
}

func (s ToolStatus) failed() bool {
	return s == ToolError || s == ToolCanceled || s == ToolUnknown
}

type ShellOutput struct {
	Text    string
	Next    string
	Exit    *protocol.ShellExit
	HasMore bool
}

type ToolCall struct {
	Origin        protocol.ToolOrigin        `json:"origin,omitzero"`
	Name          string                     `json:"name"`
	Summary       string                     `json:"summary"`
	Status        ToolStatus                 `json:"status"`
	StartedAt     time.Time                  `json:"startedAt"`
	FinishedAt    time.Time                  `json:"finishedAt"`
	Command       string                     `json:"command"`
	Path          string                     `json:"path"`
	Query         string                     `json:"query"`
	Output        string                     `json:"output"`
	FirstLine     int                        `json:"firstLine,omitzero"`
	ArgumentsJSON []byte                     `json:"argumentsJson"`
	ArgumentsText string                     `json:"argumentsText"`
	ResultJSON    []byte                     `json:"resultJson"`
	Problem       *protocol.FailureData      `json:"problem"`
	ExitCode      *int                       `json:"exitCode"`
	OutputPage    *builtin.CommandOutputPage `json:"outputPage"`
	Duration      time.Duration              `json:"duration"`
	// Feedback is what the user wrote when they denied the call.
	Feedback string `json:"feedback,omitzero"`
}

func (t ToolCall) Builtin() builtin.Name {
	if t.Origin == protocol.ToolBuiltin {
		return builtin.Name(t.Name)
	}
	return ""
}

func (t ToolCall) AsksUser() bool {
	name := t.Builtin()
	return name == builtin.AskUser || name == builtin.ExitPlanMode
}

// Reply is what the call returned, or why it ended without a result.
func (t ToolCall) Reply() string {
	if t.Problem != nil {
		return cmp.Or(strings.TrimSpace(t.Problem.Message), t.Problem.Code)
	}
	return t.Output
}

func (t ToolCall) Clone() ToolCall {
	t.ArgumentsJSON = bytes.Clone(t.ArgumentsJSON)
	t.ResultJSON = bytes.Clone(t.ResultJSON)
	t.Problem = t.Problem.Clone()
	if t.ExitCode != nil {
		t.ExitCode = new(*t.ExitCode)
	}
	if t.OutputPage != nil {
		t.OutputPage = new(*t.OutputPage)
	}
	return t
}

func (t ToolCall) Equal(other ToolCall) bool {
	if !t.sameInvocation(other) || t.Status != other.Status ||
		!t.StartedAt.Equal(other.StartedAt) || !t.FinishedAt.Equal(other.FinishedAt) ||
		t.Output != other.Output || t.FirstLine != other.FirstLine || !bytes.Equal(t.ResultJSON, other.ResultJSON) ||
		!reflect.DeepEqual(t.Problem, other.Problem) ||
		t.Duration != other.Duration {
		return false
	}
	return equalOptional(t.ExitCode, other.ExitCode) && equalOptional(t.OutputPage, other.OutputPage)
}

func (t ToolCall) sameInvocation(other ToolCall) bool {
	return t.Origin == other.Origin && t.Name == other.Name && t.Summary == other.Summary &&
		t.Command == other.Command && t.Path == other.Path && t.Query == other.Query &&
		t.ArgumentsText == other.ArgumentsText && bytes.Equal(t.ArgumentsJSON, other.ArgumentsJSON)
}

func (t ToolCall) Validate() error {
	if err := errors.Join(t.validateVocabulary(), t.validateTiming(), t.validatePayloads()); err != nil {
		return fmt.Errorf("tool call: %w", err)
	}
	return nil
}

func (t ToolCall) validateVocabulary() error {
	var problems []error
	switch t.Origin {
	case protocol.ToolBuiltin:
		if !t.Builtin().Valid() {
			problems = append(problems, fmt.Errorf("invalid built-in tool %q", t.Name))
		}
	case protocol.ToolMCP:
		if strings.TrimSpace(t.Name) == "" {
			problems = append(problems, errors.New("tool has no provider name"))
		}
	default:
		problems = append(problems, fmt.Errorf("invalid tool origin %q", t.Origin))
	}
	if !t.Status.valid() {
		problems = append(problems, fmt.Errorf("status %q is invalid", t.Status))
	}
	if t.Problem != nil && !t.Status.failed() {
		problems = append(problems, errors.New("successful or running tool carries a problem"))
	}
	return errors.Join(problems...)
}

func (t ToolCall) validateTiming() error {
	var problems []error
	if t.Duration < 0 {
		problems = append(problems, errors.New("tool duration is negative"))
	}
	if t.Status == ToolRunning && (t.ExitCode != nil || t.Duration != 0 || !t.FinishedAt.IsZero()) {
		problems = append(problems, errors.New("running tool has a finish record"))
	}
	if !t.FinishedAt.IsZero() && (t.StartedAt.IsZero() || t.FinishedAt.Before(t.StartedAt)) {
		problems = append(problems, errors.New("tool finish time has no earlier start time"))
	}
	return errors.Join(problems...)
}

func (t ToolCall) validatePayloads() error {
	var problems []error
	if len(t.ArgumentsJSON) > 0 {
		var arguments map[string]jsontext.Value
		if !jsontext.Value(t.ArgumentsJSON).IsValid() || json.Unmarshal(t.ArgumentsJSON, &arguments) != nil || arguments == nil {
			problems = append(problems, errors.New("arguments JSON is not an object"))
		}
	}
	if len(t.ResultJSON) > 0 && !jsontext.Value(t.ResultJSON).IsValid() {
		problems = append(problems, errors.New("result JSON is invalid"))
	}
	return errors.Join(problems...)
}

type Outcome protocol.Outcome

func (o Outcome) Clone() Outcome {
	o.Problem = o.Problem.Clone()
	return o
}

func (o Outcome) Equal(other Outcome) bool {
	return reflect.DeepEqual(o, other)
}

// Unanswered reports a turn that ended without its answer.
func (o Outcome) Unanswered() bool {
	return o.Kind != "" && o.Kind != runoutcome.Completed
}

// String says how a Run ended and why.
func (o Outcome) String() string {
	if explanation := o.Explanation(); explanation != "" {
		return Ending(o.Kind) + ": " + explanation
	}
	return Ending(o.Kind)
}

// Ending words the way a Run ended.
func Ending(kind runoutcome.Kind) string {
	if kind == runoutcome.TimedOut {
		return "timed out"
	}
	return string(kind)
}

// Diagnostic keeps the words of the provider and the Runtime.
func (o Outcome) Diagnostic() string {
	if o.Problem != nil {
		return failure.Diagnostic(o.Problem)
	}
	return o.Explanation()
}

func (o Outcome) Explanation() string {
	switch {
	case o.Problem != nil:
		return failure.Explain(o.Problem)
	case o.LossReason != "":
		return lossExplanation(o.LossReason)
	default:
		return strings.TrimSpace(o.Detail)
	}
}

func lossExplanation(reason protocol.LossReason) string {
	switch reason {
	case protocol.LossRestart:
		return "the Runtime stopped while the run was active"
	case protocol.LossIsolatedWorkspace:
		return "its isolated workspace does not survive a restart"
	case protocol.LossWorkspaceUnavailable:
		return "its workspace is unavailable"
	case protocol.LossOtherBuild:
		return "its waiting state was written by another Runtime build"
	case protocol.LossWaitingStateUnavailable:
		return "its waiting state could not be restored"
	case protocol.LossConfigurationChanged:
		return "its configuration changed while it was waiting"
	case protocol.LossUnresolvedEffects:
		return "the result of an action is unknown"
	case protocol.LossUnresolvedModelCall:
		return "a model call ended without a provable result"
	default:
		return string(reason)
	}
}

func ApprovalSubject(subject protocol.MatchSubject) string {
	if subject.Kind == protocol.ApprovalSubjectAll {
		return "all"
	}
	value := subject.Value
	switch subject.Field {
	case protocol.MatchTools:
		value = strings.Join(subject.Names, ", ")
	case protocol.MatchArguments:
		value = subject.Digest
	}
	return string(subject.Kind) + ":" + string(subject.Field) + ":" + value
}

// ToolLabel names a tool. An external one comes after its server.
func ToolLabel(tool protocol.ToolID) string {
	if tool.Origin == protocol.ToolMCP {
		return MCPServerName(tool.ServerID) + " · " + tool.Name
	}
	return tool.Name
}

// MCPServerName is what the user calls a server. The ID ends with it.
func MCPServerName(serverID string) string {
	return serverID[strings.LastIndexByte(serverID, ':')+1:]
}

func RuleToolLabel(tool protocol.ToolID) string {
	if tool.Origin == protocol.ToolMCP {
		return "mcp/" + tool.ServerID + "/" + tool.Name
	}
	return string(tool.Origin) + "/" + tool.Name
}
