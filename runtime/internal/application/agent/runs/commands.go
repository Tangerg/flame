package runs

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/hook"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/media"
)

var (
	ErrAdmissionBusy            = fmt.Errorf("%w: run admission busy", run.ErrSessionBusy)
	ErrIsolationUnavailable     = errors.New("runs: sandbox isolation unavailable")
	ErrNotFound                 = errors.New("runs: run not found")
	ErrWaiting                  = errors.New("runs: run is waiting for a response")
	ErrFinished                 = errors.New("runs: run has finished")
	ErrStopping                 = errors.New("runs: run is stopping")
	ErrStaleSegment             = errors.New("runs: run is executing a different segment")
	ErrSegmentRecovering        = errors.New("runs: running segment has no live owner yet")
	ErrProposalChanged          = errors.New("runs: proposal changed")
	ErrOpeningChanged           = errors.New("runs: start condition changed")
	ErrAnswerSetChanged         = errors.New("runs: answer set changed")
	ErrAnswersIncomplete        = errors.New("runs: responses do not cover all requests")
	ErrInterruptNotOpen         = errors.New("runs: interrupt not open")
	ErrInvalidInterruptResponse = errors.New("runs: invalid interrupt response")
	ErrExecutionClaimed         = errors.New("runs: parked execution already claimed")
	ErrExecutorNotLive          = errors.New("runs: executor not live")
	ErrExecutorParking          = errors.New("runs: executor is publishing a waiting boundary")
	ErrExecutorStateLost        = errors.New("runs: executor state lost")

	ErrInputRequired             = errors.New("runs: input required")
	ErrUnsupportedMedia          = errors.New("runs: unsupported media")
	ErrInvalidRunOptions         = errors.New("runs: invalid run options")
	ErrInvalidCancellationReason = errors.New("runs: invalid cancellation reason")
	ErrInvalidStart              = errors.New("runs: invalid start")
)

type InputBlockError struct {
	Index  int
	Field  transcript.ContentField
	Detail string
	Cause  error
}

func (i *InputBlockError) Error() string {
	return fmt.Sprintf("runs: input block %d: %s", i.Index, i.Detail)
}

func (i *InputBlockError) Unwrap() error { return i.Cause }

func invalidInputContent(index int, err error) error {
	invalid, ok := errors.AsType[*transcript.ContentError](err)
	if !ok {
		return &InputBlockError{Index: index, Field: transcript.ContentKindField, Detail: err.Error(), Cause: ErrUnsupportedMedia}
	}
	cause := ErrUnsupportedMedia
	if invalid.Field == transcript.ContentTextField {
		cause = ErrInputRequired
	}
	return &InputBlockError{Index: index, Field: invalid.Field, Detail: invalid.Detail, Cause: cause}
}

type OpeningBasis struct {
	SessionID       identity.SessionID
	HistoryID       string
	LatestRoot      identity.RunID
	WorkspaceID     string
	Project         identity.ProjectID
	ProjectRevision uint64
	Isolated        bool
	DefaultsVersion string
}

type StartCommand struct {
	SessionID         identity.SessionID
	NewSession        *session.Draft
	Basis             *OpeningBasis
	Actor             *operation.Actor
	ModelSelection    flamemodel.Selection
	Options           *chat.Options
	Capabilities      run.Capabilities
	MaxModelCalls     int64
	Input             []transcript.ContentBlock
	GoalIncarnationID goalref.IncarnationID
	GoalRevision      uint64
	Acceptance        *CommandIdentity
	restrictedTools   *tool.Restrictions
	backgroundLimit   int64
}

func (c StartCommand) chatOrigin() modelref.ChatOrigin {
	if c.Actor != nil || !c.GoalIncarnationID.IsZero() {
		return modelref.Automated
	}
	return modelref.DirectConversation
}

func (c StartCommand) clone() StartCommand {
	if c.Options != nil {
		options := c.Options.Clone()
		c.Options = &options
	}
	c.Capabilities = c.Capabilities.Clone()
	c.Input = transcript.CloneContent(c.Input)
	if c.Acceptance != nil {
		acceptance := *c.Acceptance
		c.Acceptance = &acceptance
	}
	if c.Basis != nil {
		c.Basis = new(*c.Basis)
	}
	if c.NewSession != nil {
		c.NewSession = new(*c.NewSession)
	}
	if c.Actor != nil {
		c.Actor = new(*c.Actor)
	}
	return c
}

// A reference is framed so the model can tell what the user pointed at from
// what the user wrote; quoting the label keeps it on the frame's one line.
func renderReference(block transcript.ContentBlock) string {
	return "[Reference attached by the user: " + strconv.Quote(block.Label) + "]\n" + block.Text + "\n[End reference]"
}

// Hooks, plugins and session naming see the original prompt. The model
// sees the same parts with literal context delimiters quoted.
type UserPrompt struct {
	Text    string
	Message chat.Message
}

func PrepareUserPrompt(input []transcript.ContentBlock) (UserPrompt, error) {
	parts := make([]chat.Part, 0, len(input))
	for index, block := range input {
		if err := block.ValidateUserInput(); err != nil {
			return UserPrompt{}, invalidInputContent(index, err)
		}
		switch block.Kind {
		case transcript.TextContent:
			parts = append(parts, chat.NewTextPart(block.Text))
			continue
		case transcript.AttachmentContent:
			if flamemodel.IsTextAttachment(block.MediaType) {
				if !utf8.Valid(block.Bytes) || bytes.IndexByte(block.Bytes, 0) >= 0 {
					return UserPrompt{}, &InputBlockError{Index: index, Field: transcript.ContentBytesField, Detail: "text attachment must be UTF-8 without NUL", Cause: ErrUnsupportedMedia}
				}
				text := "--- attached file: " + strconv.Quote(cmp.Or(block.DisplayLabel(), block.Name)) + " ---\n" + string(block.Bytes) + "\n--- end attached file ---"
				parts = append(parts, chat.NewTextPart(text))
				continue
			}
		case transcript.ReferenceContent:
			parts = append(parts, chat.NewTextPart(renderReference(block)))
			continue
		}
		file, err := media.NewBytes(block.MediaType, block.Bytes)
		if err != nil {
			return UserPrompt{}, &InputBlockError{Index: index, Field: transcript.ContentBytesField, Detail: err.Error(), Cause: ErrUnsupportedMedia}
		}
		file.Name = block.Name
		if block.Label != "" {
			parts = append(parts, chat.NewTextPart(block.Label))
		}
		parts = append(parts, chat.NewMediaPart(file))
	}
	if len(parts) == 0 {
		return UserPrompt{}, ErrInputRequired
	}
	message := chat.NewUserMessage(parts...)
	if err := message.Validate(); err != nil {
		return UserPrompt{}, fmt.Errorf("runs: materialized user message: %w", err)
	}
	text := message.Text()
	for index, part := range message.Parts {
		if part.Kind == chat.PartText {
			message.Parts[index].Text = conversation.QuoteContextTags(part.Text)
		}
	}
	return UserPrompt{Text: text, Message: message}, nil
}

type ResumeCommand struct {
	SessionID          identity.SessionID
	HistoryID          string
	SetVersion         string
	RunID              identity.RunID
	Responses          map[identity.ItemID]ResumeResponse
	Acceptance         *CommandIdentity
	Input              []transcript.ContentBlock
	CallerCapabilities run.Capabilities
}

func (r ResumeCommand) clone() ResumeCommand {
	if r.Acceptance != nil {
		r.Acceptance = new(*r.Acceptance)
	}
	r.Responses = maps.Clone(r.Responses)
	r.Input = transcript.CloneContent(r.Input)
	r.CallerCapabilities = r.CallerCapabilities.Clone()
	return r
}

type ResumeInput struct {
	itemID  identity.ItemID
	content []transcript.ContentBlock
}

func NewResumeInput(itemID identity.ItemID, content []transcript.ContentBlock) (ResumeInput, error) {
	if err := itemID.Validate(); err != nil {
		return ResumeInput{}, err
	}
	if _, err := PrepareUserPrompt(content); err != nil {
		return ResumeInput{}, err
	}
	return ResumeInput{itemID: itemID, content: transcript.CloneContent(content)}, nil
}

func (i ResumeInput) ItemID() identity.ItemID { return i.itemID }

func (i ResumeInput) Input() []transcript.ContentBlock {
	return transcript.CloneContent(i.content)
}

type ResumeResponse struct {
	ProposalDigest   string
	PreviewExpiresAt time.Time
	Resolution       run.InterruptResolution
}

type CancellationAddress struct {
	SessionID identity.SessionID
	HistoryID string
	Child     bool
}

func (a CancellationAddress) check(target CancellationTarget) error {
	switch {
	case target.Run.SessionID() != a.SessionID, target.Run.Lineage().IsChild() != a.Child:
		return ErrNotFound
	case target.HistoryID != a.HistoryID:
		return ErrCancellationTargetChanged
	}
	return nil
}

type CancelCommand struct {
	Identity CommandIdentity
	Address  CancellationAddress
	RunID    identity.RunID
	Reason   string
}

const MaxCancellationReasonCharacters = 1024

func normalizeCancellationReason(reason string) (string, error) {
	reason = strings.TrimSpace(reason)
	if !utf8.ValidString(reason) || utf8.RuneCountInString(reason) > MaxCancellationReasonCharacters {
		return "", fmt.Errorf(
			"%w: reason must be valid UTF-8 containing at most %d characters",
			ErrInvalidCancellationReason,
			MaxCancellationReasonCharacters,
		)
	}
	return reason, nil
}

type SteerCommand struct {
	Identity          CommandIdentity
	RunID             identity.RunID
	ExpectedSegmentID identity.SegmentID
	Input             []transcript.ContentBlock
}

type StartResult struct {
	RunID identity.RunID
	// Only the original starter can wait on its execution. A replay carries
	// the Run identity even when a new execution has since resumed that Run.
	Wait func(context.Context) (*run.Run, error)
}

func (r RootExecutionStart) Validate(messages []chat.Message) error {
	if r.Instructions == "" {
		return errors.New("runs: a run requires its instructions")
	}
	if len(messages) == 0 {
		return ErrInputRequired
	}
	for index, message := range messages {
		if err := message.Validate(); err != nil {
			return fmt.Errorf("runs: conversation message[%d]: %w", index, err)
		}
	}
	if messages[len(messages)-1].Role != chat.RoleUser {
		return errors.New("runs: a new run's conversation must end with its user message")
	}
	return r.validateTerms()
}

// validateTerms covers what the caller asks of a Run, which is known before its
// context is composed.
func (r RootExecutionStart) validateTerms() error {
	if err := r.ModelSelection.ValidateExact(); err != nil {
		return fmt.Errorf("runs: %w", err)
	}
	if err := (run.Capabilities{
		ChildRuns:      r.ChildRunAdmissionEnabled,
		InterruptTypes: r.InterruptTypes,
	}).Validate(); err != nil {
		return fmt.Errorf("runs: capabilities: %w", err)
	}
	return validateOptions(r.Options)
}

// SystemMessage precedes the conversation in every model call of the Run.
func (r RootExecutionStart) SystemMessage() chat.Message {
	return chat.NewSystemMessage(r.Instructions)
}

func validateOptions(options *chat.Options) error {
	if options == nil {
		return nil
	}
	if err := options.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidRunOptions, err)
	}
	if options.Model != "" {
		return fmt.Errorf("%w: Options.Model must stay empty; use provider and model", ErrInvalidRunOptions)
	}
	if options.ReasoningEffort != "" {
		return fmt.Errorf("%w: Options.ReasoningEffort must stay empty; use ModelSelection", ErrInvalidRunOptions)
	}
	return nil
}

// HookRefusalError is the refusal of a hook that can keep a Run from starting.
type HookRefusalError struct {
	Event  hook.Event
	Reason string
}

func (e *HookRefusalError) Error() string {
	return fmt.Sprintf("runs: a %s hook refused: %s", e.Event, e.Reason)
}

// PluginContextError names the plugin whose missing context keeps a Run from
// starting.
type PluginContextError struct {
	Plugin string
	Err    error
}

func (e *PluginContextError) Error() string {
	return fmt.Sprintf("runs: plugin %s supplied no context: %v", e.Plugin, e.Err)
}

func (e *PluginContextError) Unwrap() error { return e.Err }

type ActiveRoot struct {
	ID        identity.RunID
	SegmentID identity.SegmentID
}

func (r ActiveRoot) State() run.State {
	if r.SegmentID.IsZero() {
		return run.Waiting
	}
	return run.Running
}

type ActiveRunConflictError struct {
	Root ActiveRoot
}

func (a *ActiveRunConflictError) Error() string {
	return fmt.Sprintf("runs: session already has a %s run %q", a.Root.State(), a.Root.ID)
}

func (a *ActiveRunConflictError) Unwrap() error { return ErrAdmissionBusy }
