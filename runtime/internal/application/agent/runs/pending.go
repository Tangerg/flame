package runs

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/sdk/go/identity"
	scoperun "github.com/Tangerg/scope/agent/run"
)

// Consumed all-or-nothing: member Runs do not own separate resume claims.
type Pending struct {
	record PendingRecord
	owners map[scoperun.ProcessID]identity.RunID
}

type PendingRecord struct {
	Version    string          `json:"-"`
	ExecutorID string          `json:"executorId"`
	Interrupts []OpenInterrupt `json:"interrupts"`
	// Run continuations are in tree postorder. The last member owns the park.
	Continuations []Continuation `json:"continuations"`
}

type Continuation struct {
	RunID        identity.RunID     `json:"runId"`
	MemberID     scoperun.ProcessID `json:"memberId"`
	DrainedTools []DrainedTool      `json:"drainedTools,omitempty"`
}

type memberToolCallIdentity struct {
	memberID   scoperun.ProcessID
	toolCallID string
}

type InterruptAnswer struct {
	MemberID   scoperun.ProcessID
	WaitID     scoperun.WaitID
	Resolution run.InterruptResolution
	Approval   *ApprovalPrompt
}

type OpenInterrupt struct {
	ItemID   identity.ItemID    `json:"itemId"`
	MemberID scoperun.ProcessID `json:"memberId"`
	WaitID   scoperun.WaitID    `json:"waitId"`
	Approval *ApprovalReview    `json:"approval,omitzero"`
}

type ApprovalReview struct {
	// Edited arguments do not change the identity of the original Tool call.
	ToolCallID  string               `json:"toolCallId"`
	InputSchema string               `json:"inputSchema"`
	Cause       approval.PromptCause `json:"cause"`
}

func (o OpenInterrupt) Type() run.InterruptType {
	if o.Approval != nil {
		return run.InterruptApproval
	}
	return run.InterruptQuestion
}

type DrainedTool struct {
	ItemID       identity.ItemID `json:"itemId"`
	CallID       string          `json:"callId"`
	SourceCallID string          `json:"sourceCallId,omitempty"`
}

// NewPending takes ownership of the record and keeps the member index
// used to check which Run can answer each request.
func NewPending(record PendingRecord) (Pending, error) {
	owners, err := record.validatedMembers()
	if err != nil {
		return Pending{}, err
	}
	return Pending{record: record, owners: owners}, nil
}

func (p Pending) Version() string { return p.record.Version }
func (p Pending) Len() int        { return len(p.record.Interrupts) }

// RecordView borrows the immutable set for storage.
func (p Pending) RecordView() PendingRecord { return p.record }

func (p Pending) Root() Continuation {
	members := p.record.Continuations
	return members[len(members)-1]
}

func (p PendingRecord) validatedMembers() (map[scoperun.ProcessID]identity.RunID, error) {
	if err := validateExecutor(p.ExecutorID); err != nil {
		return nil, fmt.Errorf("pending: %w", err)
	}
	switch {
	case len(p.Interrupts) == 0:
		return nil, errors.New("pending set has no interrupts")
	case len(p.Continuations) == 0:
		return nil, errors.New("pending set has no continuations")
	}

	members := make(map[scoperun.ProcessID]identity.RunID, len(p.Continuations))
	runIDs := make(map[identity.RunID]struct{}, len(p.Continuations))
	items := make(map[identity.ItemID]struct{}, len(p.Interrupts))
	toolCalls := make(map[memberToolCallIdentity]struct{})
	for index, member := range p.Continuations {
		if err := member.Validate(); err != nil {
			return nil, fmt.Errorf("pending continuation[%d]: %w", index, err)
		}
		if _, duplicate := members[member.MemberID]; duplicate {
			return nil, fmt.Errorf("pending set repeats member %q", member.MemberID)
		}
		if _, duplicate := runIDs[member.RunID]; duplicate {
			return nil, fmt.Errorf("pending set repeats run %q", member.RunID)
		}
		members[member.MemberID] = member.RunID
		runIDs[member.RunID] = struct{}{}
		for _, drained := range member.DrainedTools {
			if _, duplicate := items[drained.ItemID]; duplicate {
				return nil, fmt.Errorf("pending set repeats item %q", drained.ItemID)
			}
			items[drained.ItemID] = struct{}{}
			toolCalls[memberToolCallIdentity{member.MemberID, drained.CallID}] = struct{}{}
		}
	}

	waits := make(map[scoperun.WaitID]struct{}, len(p.Interrupts))
	for index, open := range p.Interrupts {
		if err := open.ItemID.Validate(); err != nil {
			return nil, fmt.Errorf("pending interrupt[%d] item: %w", index, err)
		}
		if _, found := members[open.MemberID]; !found {
			return nil, fmt.Errorf("interrupt item %q names unknown member %q", open.ItemID, open.MemberID)
		}
		if !open.WaitID.Valid() {
			return nil, fmt.Errorf("interrupt item %q has no wait", open.ItemID)
		}
		if _, duplicate := items[open.ItemID]; duplicate {
			return nil, fmt.Errorf("pending set repeats item %q", open.ItemID)
		}
		if _, duplicate := waits[open.WaitID]; duplicate {
			return nil, fmt.Errorf("pending set repeats wait %q", open.WaitID)
		}
		items[open.ItemID] = struct{}{}
		waits[open.WaitID] = struct{}{}
		if review := open.Approval; review != nil {
			if err := review.validate(); err != nil {
				return nil, fmt.Errorf("approval item %q: %w", open.ItemID, err)
			}
			call := memberToolCallIdentity{open.MemberID, review.ToolCallID}
			if _, taken := toolCalls[call]; taken {
				return nil, fmt.Errorf("member %q tool call %q is already claimed", open.MemberID, review.ToolCallID)
			}
			toolCalls[call] = struct{}{}
		}
	}
	return members, nil
}

func (a ApprovalReview) validate() error {
	if !a.Cause.Valid() {
		return fmt.Errorf("unknown cause %q", a.Cause)
	}
	if err := validateInvocation(a.ToolCallID); err != nil {
		return err
	}
	if a.InputSchema == "" {
		return errors.New("approval input schema is required")
	}
	return nil
}

func (c Continuation) Validate() error {
	if err := c.validateRun(); err != nil {
		return err
	}
	return validateDrainedTools(c.DrainedTools)
}

func (c Continuation) validateRun() error {
	if err := c.RunID.Validate(); err != nil {
		return err
	}
	if !c.MemberID.Valid() {
		return errors.New("continuation member has no process ID")
	}
	return nil
}

func validateDrainedTools(tools []DrainedTool) error {
	items := make(map[identity.ItemID]struct{}, len(tools))
	calls := make(map[string]struct{}, len(tools))
	for index, tool := range tools {
		if err := tool.validate(); err != nil {
			return fmt.Errorf("drained tool[%d]: %w", index, err)
		}
		if _, duplicate := items[tool.ItemID]; duplicate {
			return fmt.Errorf("drained tool item %q is duplicated", tool.ItemID)
		}
		if _, duplicate := calls[tool.CallID]; duplicate {
			return fmt.Errorf("drained tool call %q is duplicated", tool.CallID)
		}
		items[tool.ItemID] = struct{}{}
		calls[tool.CallID] = struct{}{}
	}
	return nil
}

func (d DrainedTool) validate() error {
	if err := d.ItemID.Validate(); err != nil {
		return err
	}
	return validateInvocation(d.CallID)
}
