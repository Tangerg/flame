package runs

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/instant"
)

// Consumed all-or-nothing: member Runs do not own separate resume claims.
type Pending struct {
	Version    string          `json:"-"`
	ExecutorID string          `json:"executorId"`
	Interrupts []OpenInterrupt `json:"interrupts"`
	// Run continuations are in tree postorder. The last member owns the park.
	Continuations []Continuation `json:"continuations"`
	CreatedAt     time.Time      `json:"createdAt"`
}

type Continuation struct {
	RunID        identity.RunID `json:"runId"`
	MemberID     string         `json:"memberId"`
	DrainedTools []DrainedTool  `json:"drainedTools,omitempty"`
}

type memberToolCallIdentity struct {
	memberID   string
	toolCallID string
}

type InterruptAnswer struct {
	ItemID     identity.ItemID
	MemberID   string
	RequestID  string
	Resolution run.InterruptResolution
	Approval   *ApprovalPrompt
}

type inputRequestKey struct {
	memberID  string
	requestID string
}

func inputRequestIdentity(memberID, requestID string) inputRequestKey {
	return inputRequestKey{memberID: memberID, requestID: requestID}
}

type OpenInterrupt struct {
	ItemID    identity.ItemID `json:"itemId"`
	MemberID  string          `json:"memberId"`
	RequestID string          `json:"requestId"`
	Approval  *ApprovalReview `json:"approval,omitzero"`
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

func (p Pending) Root() Continuation {
	if len(p.Continuations) == 0 {
		return Continuation{}
	}
	return p.Continuations[len(p.Continuations)-1]
}

func (p Pending) continuationForRun(runID identity.RunID) (Continuation, bool) {
	for _, continuation := range p.Continuations {
		if continuation.RunID == runID {
			return continuation, true
		}
	}
	return Continuation{}, false
}

func (p Pending) Clone() Pending {
	p.Interrupts = slices.Clone(p.Interrupts)
	for index := range p.Interrupts {
		if p.Interrupts[index].Approval != nil {
			p.Interrupts[index].Approval = new(*p.Interrupts[index].Approval)
		}
	}
	p.Continuations = slices.Clone(p.Continuations)
	for index := range p.Continuations {
		continuation := &p.Continuations[index]
		continuation.DrainedTools = slices.Clone(continuation.DrainedTools)
	}
	return p
}

func (p Pending) Validate() error {
	_, err := p.validatedMembers()
	return err
}

func (p Pending) ValidateForRoot(expectedRootRunID identity.RunID) error {
	if err := p.Validate(); err != nil {
		return err
	}
	return p.requireRoot(expectedRootRunID)
}

func (p Pending) requireRoot(expectedRootRunID identity.RunID) error {
	if p.Root().RunID != expectedRootRunID {
		return fmt.Errorf(
			"interrupts: pending root %q does not match requested identity %q",
			p.Root().RunID,
			expectedRootRunID,
		)
	}
	return nil
}

func (p Pending) validatedMembers() (map[string]Continuation, error) {
	if err := instant.Validate(p.CreatedAt); err != nil {
		return nil, fmt.Errorf("interrupts: pending creation time: %w", err)
	}
	if err := ValidateExecutor(p.ExecutorID); err != nil {
		return nil, fmt.Errorf("interrupts: pending: %w", err)
	}
	switch {
	case p.CreatedAt.IsZero() || p.CreatedAt.Location() != time.UTC:
		return nil, errors.New("interrupts: pending creation time is required in UTC")
	case len(p.Interrupts) == 0:
		return nil, errors.New("interrupts: pending set has no interrupts")
	case len(p.Continuations) == 0:
		return nil, errors.New("interrupts: pending set has no continuations")
	}

	members := make(map[string]Continuation, len(p.Continuations))
	runIDs := make(map[identity.RunID]struct{}, len(p.Continuations))
	toolCalls := make(map[memberToolCallIdentity]struct{})
	for index, member := range p.Continuations {
		if err := member.Validate(); err != nil {
			return nil, fmt.Errorf("interrupts: continuation[%d]: %w", index, err)
		}
		if _, duplicate := members[member.MemberID]; duplicate {
			return nil, fmt.Errorf("interrupts: duplicate continuation member %q", member.MemberID)
		}
		if _, duplicate := runIDs[member.RunID]; duplicate {
			return nil, fmt.Errorf("interrupts: duplicate continuation run %q", member.RunID)
		}
		members[member.MemberID] = member
		runIDs[member.RunID] = struct{}{}
		for _, drained := range member.DrainedTools {
			toolCalls[memberToolCallIdentity{member.MemberID, drained.CallID}] = struct{}{}
		}
	}

	items := make(map[identity.ItemID]struct{}, len(p.Interrupts))
	requests := make(map[inputRequestKey]struct{}, len(p.Interrupts))
	for index, open := range p.Interrupts {
		if err := open.ItemID.Validate(); err != nil {
			return nil, fmt.Errorf("interrupts: interrupt[%d] item: %w", index, err)
		}
		if _, found := members[open.MemberID]; !found {
			return nil, fmt.Errorf("interrupts: item %q names unknown member %q", open.ItemID, open.MemberID)
		}
		if err := validateRequest(open.RequestID); err != nil {
			return nil, fmt.Errorf("interrupts: item %q: %w", open.ItemID, err)
		}
		if _, duplicate := items[open.ItemID]; duplicate {
			return nil, fmt.Errorf("interrupts: duplicate interrupt item %q", open.ItemID)
		}
		request := inputRequestIdentity(open.MemberID, open.RequestID)
		if _, duplicate := requests[request]; duplicate {
			return nil, fmt.Errorf("interrupts: member %q repeats input request %q", open.MemberID, open.RequestID)
		}
		items[open.ItemID] = struct{}{}
		requests[request] = struct{}{}
		if approval := open.Approval; approval != nil {
			if err := approval.validate(); err != nil {
				return nil, fmt.Errorf("interrupts: approval item %q: %w", open.ItemID, err)
			}
			call := memberToolCallIdentity{open.MemberID, approval.ToolCallID}
			if _, taken := toolCalls[call]; taken {
				return nil, fmt.Errorf("interrupts: member %q Tool call %q is already claimed", open.MemberID, approval.ToolCallID)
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
	if err := ValidateInvocation(a.ToolCallID); err != nil {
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
	return ValidateMember(c.MemberID)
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
	return ValidateInvocation(d.CallID)
}

func continuationForMember(continuations []Continuation, memberID string) (Continuation, bool) {
	for _, continuation := range continuations {
		if continuation.MemberID == memberID {
			return continuation, true
		}
	}
	return Continuation{}, false
}
